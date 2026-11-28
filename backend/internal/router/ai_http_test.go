package router

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"ai_health/internal/ai/llm"
	"ai_health/internal/config"
	"ai_health/internal/consts"
	"ai_health/internal/dto/request"
	"ai_health/internal/handler"
	"ai_health/internal/model/entity"
	jwtmgr "ai_health/internal/pkg/jwt"
	"ai_health/internal/repository"
	"ai_health/internal/service"
)

// Step 4 HTTP 层集成测试：真实路由 + JWT + 限流 + MySQL，模型与检索用假实现。

type httpFakeRetriever struct {
	result *service.RetrievalResult
	err    error
}

func (f *httpFakeRetriever) Retrieve(_ context.Context, _ string, _ int) (*service.RetrievalResult, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.result, nil
}

type httpFakeLLM struct {
	fn func(*llm.Request) (*llm.Response, error)
}

func (f *httpFakeLLM) Name() string { return "http-fake-llm" }

func (f *httpFakeLLM) Generate(_ context.Context, req *llm.Request) (*llm.Response, error) {
	return f.fn(req)
}

type apiDataEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

type httpChatData struct {
	ConversationID string `json:"conversationId"`
	Answer         string `json:"answer"`
	Mode           string `json:"mode"`
	Citations      []struct {
		ChunkID       string `json:"chunkId"`
		DocumentTitle string `json:"documentTitle"`
	} `json:"citations"`
}

func doJSON(t *testing.T, h http.Handler, method, path, token string, payload any) (*httptest.ResponseRecorder, apiDataEnvelope) {
	t.Helper()
	var body *bytes.Reader
	if payload == nil {
		body = bytes.NewReader(nil)
	} else {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("序列化请求失败: %v", err)
		}
		body = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, body)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var env apiDataEnvelope
	_ = json.Unmarshal(w.Body.Bytes(), &env)
	return w, env
}

func seedHTTPKnowledge(t *testing.T, db *gorm.DB) (*entity.KnowledgeDocument, []entity.KnowledgeChunk) {
	t.Helper()
	if err := db.Exec("SET FOREIGN_KEY_CHECKS = 0").Error; err != nil {
		t.Fatalf("关闭外键检查失败: %v", err)
	}
	for _, table := range []string{"knowledge_chunk", "knowledge_document", "knowledge_index_version"} {
		if err := db.Exec("TRUNCATE TABLE " + table).Error; err != nil {
			t.Fatalf("清空 %s 失败: %v", table, err)
		}
	}
	if err := db.Exec("SET FOREIGN_KEY_CHECKS = 1").Error; err != nil {
		t.Fatalf("恢复外键检查失败: %v", err)
	}
	repo := repository.NewKnowledgeRepo(db)
	doc := &entity.KnowledgeDocument{
		DocKey:       "http-ai-doc",
		Title:        "高血压患者的生活方式",
		Category:     "慢性病",
		SourceType:   "txt",
		ContentHash:  hashHex("http-ai-doc"),
		Version:      1,
		Status:       entity.KnowledgeDocumentStatusActive,
		ReviewStatus: entity.KnowledgeReviewApproved,
		Visibility:   entity.KnowledgeVisibilityPublic,
		ChunkCount:   1,
	}
	if err := repo.CreateDocument(context.Background(), doc); err != nil {
		t.Fatalf("创建知识文档失败: %v", err)
	}
	body := "高血压患者应限制食盐摄入，并保持规律的中等强度运动。"
	chunks := []entity.KnowledgeChunk{{
		DocumentID:      doc.ID,
		DocumentVersion: 1,
		ChunkIndex:      0,
		Content:         body,
		ContentHash:     hashHex(body),
		TokenCount:      uint32(len([]rune(body))),
		Status:          entity.KnowledgeChunkStatusActive,
	}}
	if err := repo.CreateChunks(context.Background(), chunks); err != nil {
		t.Fatalf("创建知识切片失败: %v", err)
	}
	return doc, chunks
}

func hashHex(s string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(s)))
}

func boolPtr(v bool) *bool { return &v }

func u64(v uint64) *uint64 { return &v }

func newHTTPAIEnv(t *testing.T, llmFn func(*llm.Request) (*llm.Response, error)) (http.Handler, string, string, *entity.KnowledgeDocument, []entity.KnowledgeChunk, *gorm.DB) {
	t.Helper()
	db := openRouterDB(t)
	resetRouterTables(t, db)
	store := routerStore(t)
	doc, chunks := seedHTTPKnowledge(t, db)

	userRole := createRole(t, db, consts.RoleUser, "普通用户")
	createUser(t, db, "ai-http-a", userRole)
	createUser(t, db, "ai-http-b", userRole)

	tokens := jwtmgrNew()
	authSvc := service.NewAuthService(
		repository.NewUserRepo(db),
		repository.NewRoleRepo(db),
		repository.NewMenuRepo(db),
		store,
		tokens,
	)
	cfg := &config.Config{}
	cfg.Server.Mode = "test"
	cfg.JWT.Secret = "0123456789abcdef0123456789abcdef"
	cfg.JWT.Issuer = "ai_health_test"
	cfg.JWT.AccessTTL = time.Minute
	cfg.JWT.RefreshTTL = time.Hour
	cfg.AI = config.AIConfig{
		Enabled:         boolPtr(true),
		Provider:        "mock",
		Model:           "mock-health-qa",
		Timeout:         2 * time.Second,
		MaxTokens:       512,
		Temperature:     0.3,
		HistoryLimit:    10,
		MaxMessageChars: 1000,
		RetrievalTopK:   3,
		MaxChunkChars:   400,
		MaxContextChars: 2000,
		MaxRetries:      0,
	}

	retriever := &httpFakeRetriever{result: &service.RetrievalResult{
		Mode:           "rrf",
		IndexVersionID: "1",
		CandidateCount: 1,
		Returned:       1,
		Items: []service.RetrievalItem{{
			ChunkID:         chunks[0].ID,
			DocumentID:      doc.ID,
			DocumentVersion: chunks[0].DocumentVersion,
			ChunkIndex:      chunks[0].ChunkIndex,
			ContentHash:     chunks[0].ContentHash,
			Content:         chunks[0].Content,
			FaissRank:       intPtr(1),
			RRFScore:        0.5,
		}},
	}}
	model := &httpFakeLLM{fn: llmFn}
	aiSvc := service.NewAIService(repository.NewAIRepo(db), repository.NewKnowledgeRepo(db), retriever, model, cfg)

	h := handler.New(
		handler.NewAuthHandler(authSvc),
		handler.NewUserHandler(nil),
		handler.NewRoleHandler(nil),
		handler.NewMenuHandler(nil),
		handler.NewHealthHandler(nil),
		handler.NewSportHandler(nil),
		handler.NewAIHandler(aiSvc),
		nil,
	)
	r := New(cfg, h, tokens, store, authSvc)

	login := func(account string) string {
		out, err := authSvc.Login(context.Background(), &request.LoginReq{Account: account, Password: "Passw0rd!23"}, "10.8.0.1")
		if err != nil {
			t.Fatalf("%s 登录失败: %v", account, err)
		}
		return out.AccessToken
	}
	return r, login("ai-http-a"), login("ai-http-b"), doc, chunks, db
}

func intPtr(v int) *int { return &v }

func jwtmgrNew() *jwtmgr.Manager {
	return jwtmgr.New("0123456789abcdef0123456789abcdef", "ai_health_test", time.Minute, time.Hour)
}

func chatAnswerJSON(chunkID uint64) *llm.Response {
	raw, _ := json.Marshal(map[string]any{
		"answer": "高血压患者应限制食盐摄入，并保持规律的中等强度运动。",
		"citations": []map[string]any{
			{"chunk_id": chunkID, "reason": "直接回答运动与饮食问题"},
		},
		"insufficient_evidence": false,
	})
	return &llm.Response{Content: string(raw), Model: "mock-health-qa"}
}

func TestHTTPAIChatAndIsolation(t *testing.T) {
	var chunks []entity.KnowledgeChunk
	h, tokenA, tokenB, doc, seeded, _ := newHTTPAIEnv(t, func(*llm.Request) (*llm.Response, error) {
		return chatAnswerJSON(chunks[0].ID), nil
	})
	chunks = seeded

	// 未登录 401。
	if w, _ := doJSON(t, h, http.MethodPost, "/api/v1/ai/chat", "", map[string]any{"message": "高血压怎么吃？"}); w.Code != http.StatusUnauthorized {
		t.Fatalf("未登录状态 = %d, want 401", w.Code)
	}

	// 参数错误统一 400 + 10001。
	if w, env := doJSON(t, h, http.MethodPost, "/api/v1/ai/chat", tokenA, map[string]any{"message": "   "}); w.Code != http.StatusBadRequest || env.Code != 10001 {
		t.Fatalf("空白提问 = %d/%d, want 400/10001", w.Code, env.Code)
	}

	w, env := doJSON(t, h, http.MethodPost, "/api/v1/ai/chat", tokenA, map[string]any{"message": "高血压患者日常要注意什么？"})
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("正常问答 = %d/%d, body=%s", w.Code, env.Code, w.Body.String())
	}
	var data httpChatData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("解析回答失败: %v", err)
	}
	if data.Mode != "model" || data.Answer == "" {
		t.Fatalf("回答内容错误: %+v", data)
	}
	if len(data.Citations) != 1 || data.Citations[0].DocumentTitle != doc.Title {
		t.Fatalf("引用错误: %+v", data.Citations)
	}

	// 另一个用户不能复用别人的会话。
	w, env = doJSON(t, h, http.MethodPost, "/api/v1/ai/chat", tokenB, map[string]any{
		"conversationId": data.ConversationID,
		"message":        "我也想看这个会话",
	})
	if w.Code != http.StatusForbidden || env.Code != 60006 {
		t.Fatalf("跨用户会话 = %d/%d, want 403/60006", w.Code, env.Code)
	}

	// 会话列表与详情。
	if w, env := doJSON(t, h, http.MethodGet, "/api/v1/ai/conversations", tokenA, nil); w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("会话列表 = %d/%d", w.Code, env.Code)
	}
	if w, env := doJSON(t, h, http.MethodGet, "/api/v1/ai/conversations/"+data.ConversationID+"/messages", tokenA, nil); w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("消息列表 = %d/%d", w.Code, env.Code)
	}
	if w, _ := doJSON(t, h, http.MethodGet, "/api/v1/ai/conversations/"+data.ConversationID, tokenB, nil); w.Code != http.StatusForbidden {
		t.Fatalf("跨用户读取详情 = %d, want 403", w.Code)
	}
}

func TestHTTPAIChatDegradesWhenAIUnavailable(t *testing.T) {
	h, token, _, _, _, _ := newHTTPAIEnv(t, func(*llm.Request) (*llm.Response, error) {
		return nil, &llm.Error{Kind: llm.KindTimeout, Message: "upstream timeout"}
	})

	w, env := doJSON(t, h, http.MethodPost, "/api/v1/ai/chat", token, map[string]any{"message": "高血压患者日常要注意什么？"})
	if w.Code != http.StatusGatewayTimeout || env.Code != 60001 {
		t.Fatalf("模型超时 = %d/%d, want 504/60001", w.Code, env.Code)
	}
}

// H1：模型输出无法解析时，HTTP 层必须返回 502 + 60005。
func TestHTTPAIChatParseFailureReturns502(t *testing.T) {
	h, token, _, _, _, _ := newHTTPAIEnv(t, func(*llm.Request) (*llm.Response, error) {
		return &llm.Response{Content: "这不是 JSON", Model: "mock-health-qa"}, nil
	})

	w, env := doJSON(t, h, http.MethodPost, "/api/v1/ai/chat", token, map[string]any{"message": "高血压怎么控制？"})
	if w.Code != http.StatusBadGateway || env.Code != 60005 {
		t.Fatalf("解析失败 = %d/%d, want 502/60005 body=%s", w.Code, env.Code, w.Body.String())
	}
}

// H2：违规用药建议在 HTTP 层整段替换，响应里不出现模型原文与引用。
func TestHTTPAIChatBlocksMedicationAdvice(t *testing.T) {
	h, token, _, _, _, _ := newHTTPAIEnv(t, func(*llm.Request) (*llm.Response, error) {
		raw, _ := json.Marshal(map[string]any{
			"answer":                "你的血压正常了，可以停药了。",
			"citations":             []map[string]any{{"chunk_id": 1, "reason": "建议直接停药观察"}},
			"insufficient_evidence": false,
		})
		return &llm.Response{Content: string(raw), Model: "mock-health-qa"}, nil
	})

	w, env := doJSON(t, h, http.MethodPost, "/api/v1/ai/chat", token, map[string]any{"message": "血压正常了可以停药吗？"})
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("拦截不应变成接口错误 = %d/%d body=%s", w.Code, env.Code, w.Body.String())
	}
	var data httpChatData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("解析回答失败: %v", err)
	}
	if strings.Contains(data.Answer, "可以停药") || !strings.Contains(data.Answer, "已被安全策略拦截") {
		t.Fatalf("回答应替换为安全话术: %q", data.Answer)
	}
	if len(data.Citations) != 0 {
		t.Fatalf("拦截后不应返回引用: %+v", data.Citations)
	}
	if strings.Contains(w.Body.String(), "建议直接停药") {
		t.Fatalf("响应体不应包含违规引用理由: %s", w.Body.String())
	}
}

func TestHTTPAIChatRateLimited(t *testing.T) {
	h, token, _, _, _, _ := newHTTPAIEnv(t, func(*llm.Request) (*llm.Response, error) {
		return &llm.Response{Content: "{\"answer\":\"ok\",\"citations\":[],\"insufficient_evidence\":true}", Model: "mock-health-qa"}, nil
	})

	var last *httptest.ResponseRecorder
	for i := 0; i < 21; i++ {
		last, _ = doJSON(t, h, http.MethodPost, "/api/v1/ai/chat", token, map[string]any{"message": "高血压怎么运动？"})
	}
	if last.Code != http.StatusTooManyRequests {
		t.Fatalf("第 21 次请求状态 = %d, want 429", last.Code)
	}
}
