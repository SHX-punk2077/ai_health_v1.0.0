package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"ai_health/internal/ai/llm"
	"ai_health/internal/config"
	"ai_health/internal/dto/request"
	"ai_health/internal/model/entity"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/repository"
	"ai_health/internal/service"
)

// Step 4 问答链路集成测试：真实 MySQL（AIH_TEST_MYSQL_DSN 指向的一次性库）+ 假检索/假模型。
// 覆盖主流程、引用校验、无资料、安全兜底、错误映射、用户隔离与历史拼接。

const testAnswerText = "高血压患者应限制食盐摄入并规律运动。"

type fakeRetriever struct {
	result *service.RetrievalResult
	err    error
	calls  int
	lastQ  string
	lastK  int
}

func (f *fakeRetriever) Retrieve(_ context.Context, query string, topK int) (*service.RetrievalResult, error) {
	f.calls++
	f.lastQ = query
	f.lastK = topK
	if f.err != nil {
		return nil, f.err
	}
	return f.result, nil
}

type fakeLLM struct {
	fn    func(*llm.Request) (*llm.Response, error)
	calls int
	reqs  []*llm.Request
}

func (f *fakeLLM) Name() string { return "fake-llm" }

func (f *fakeLLM) Generate(_ context.Context, req *llm.Request) (*llm.Response, error) {
	f.calls++
	f.reqs = append(f.reqs, req)
	if f.fn == nil {
		return nil, &llm.Error{Kind: llm.KindBadResponse, Message: "未配置假模型"}
	}
	return f.fn(req)
}

func aiTestConfig() *config.Config {
	return &config.Config{AI: config.AIConfig{
		Enabled:         ptr(true),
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
	}}
}

func resetAITables(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := db.Exec("SET FOREIGN_KEY_CHECKS=0").Error; err != nil {
		t.Fatalf("关闭外键检查失败: %v", err)
	}
	for _, table := range []string{"ai_message", "ai_conversation"} {
		if err := db.Exec("TRUNCATE TABLE " + table).Error; err != nil {
			t.Fatalf("清空 %s 失败: %v", table, err)
		}
	}
	if err := db.Exec("SET FOREIGN_KEY_CHECKS=1").Error; err != nil {
		t.Fatalf("恢复外键检查失败: %v", err)
	}
}

func seedAIUser(t *testing.T, db *gorm.DB, username string) uint64 {
	t.Helper()
	if err := db.Unscoped().Where("username = ?", username).Delete(&entity.SysUser{}).Error; err != nil {
		t.Fatalf("清理用户失败: %v", err)
	}
	u := entity.SysUser{Username: username, Status: 1}
	if err := db.Create(&u).Error; err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	return u.ID
}

type aiEnv struct {
	svc       *service.AIService
	repo      *repository.AIRepo
	knowledge *repository.KnowledgeRepo
	retriever *fakeRetriever
	model     *fakeLLM
	cfg       *config.Config
	db        *gorm.DB
}

func newAIEnv(t *testing.T, opts ...func(*config.Config)) *aiEnv {
	t.Helper()
	db := openKBTestDB(t)
	resetKnowledgeTables(t, db)
	resetAITables(t, db)
	cfg := aiTestConfig()
	for _, opt := range opts {
		opt(cfg)
	}
	repo := repository.NewAIRepo(db)
	knowledge := repository.NewKnowledgeRepo(db)
	retriever := &fakeRetriever{result: &service.RetrievalResult{Mode: "rrf"}}
	model := &fakeLLM{}
	model.fn = func(*llm.Request) (*llm.Response, error) { return modelAnswerJSON(), nil }
	return &aiEnv{
		svc:       service.NewAIService(repo, knowledge, retriever, model, cfg),
		repo:      repo,
		knowledge: knowledge,
		retriever: retriever,
		model:     model,
		cfg:       cfg,
		db:        db,
	}
}

func itemOf(doc entity.KnowledgeDocument, ch entity.KnowledgeChunk, rank int) service.RetrievalItem {
	return service.RetrievalItem{
		ChunkID:         ch.ID,
		DocumentID:      doc.ID,
		DocumentVersion: ch.DocumentVersion,
		ChunkIndex:      ch.ChunkIndex,
		ContentHash:     ch.ContentHash,
		Content:         ch.Content,
		FaissRank:       ptr(rank),
		RRFScore:        0.5,
	}
}

func retrievalOf(items ...service.RetrievalItem) *service.RetrievalResult {
	return &service.RetrievalResult{
		Mode:           "rrf",
		IndexVersionID: "1",
		CandidateCount: len(items),
		Returned:       len(items),
		Items:          items,
	}
}

func modelAnswerJSON(chunkIDs ...uint64) *llm.Response {
	type citation struct {
		ChunkID uint64 `json:"chunk_id"`
		Reason  string `json:"reason"`
	}
	payload := struct {
		Answer               string     `json:"answer"`
		Citations            []citation `json:"citations"`
		InsufficientEvidence bool       `json:"insufficient_evidence"`
	}{Answer: testAnswerText, Citations: make([]citation, 0, len(chunkIDs))}
	for _, id := range chunkIDs {
		payload.Citations = append(payload.Citations, citation{ChunkID: id, Reason: "与问题直接相关"})
	}
	raw, _ := json.Marshal(payload)
	return &llm.Response{Content: string(raw), Model: "mock-health-qa"}
}

func TestAIChatSuccessPersistsAndCites(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-user-ok")
	doc, chunks := seedIndexDoc(t, env.knowledge, "ai-ok", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, nil, 2)
	env.retriever.result = retrievalOf(itemOf(*doc, chunks[0], 1), itemOf(*doc, chunks[1], 2))
	env.model.fn = func(*llm.Request) (*llm.Response, error) { return modelAnswerJSON(chunks[0].ID), nil }

	question := "高血压患者日常要注意什么？"
	answer, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: question})
	if err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if answer.Mode != "model" || answer.Model != "mock-health-qa" {
		t.Fatalf("模式/模型错误: %+v", answer)
	}
	if !strings.Contains(answer.Answer, testAnswerText) {
		t.Fatalf("回答未包含模型文本: %q", answer.Answer)
	}
	if len(answer.Citations) != 1 || answer.Citations[0].ChunkID != chunks[0].ID {
		t.Fatalf("引用校验结果错误: %+v", answer.Citations)
	}
	if answer.Citations[0].DocumentTitle != doc.Title {
		t.Fatalf("引用标题必须来自数据库: %+v", answer.Citations[0])
	}
	if answer.Retrieval.ContextChunks != 2 || answer.Retrieval.Strategy != "rrf" {
		t.Fatalf("检索元信息错误: %+v", answer.Retrieval)
	}
	msgs, total, err := env.repo.ListMessages(context.Background(), answer.ConversationID, nil, 0, 10)
	if err != nil || total != 2 || len(msgs) != 2 {
		t.Fatalf("消息未正确落库: total=%d err=%v", total, err)
	}
	if msgs[0].MessageRole != entity.RoleUser || msgs[0].Content != question {
		t.Fatalf("用户消息错误: %+v", msgs[0])
	}
	if msgs[1].MessageRole != entity.RoleAssistant || !strings.Contains(msgs[1].Content, testAnswerText) {
		t.Fatalf("助手消息错误: %+v", msgs[1])
	}
	if env.retriever.lastK != env.cfg.AI.RetrievalTopK {
		t.Fatalf("检索 topK 未按配置传递: %d", env.retriever.lastK)
	}
}

func TestAIChatFiltersInvalidAndDuplicateCitations(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-user-cite")
	doc, chunks := seedIndexDoc(t, env.knowledge, "ai-cite", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, nil, 2)
	env.retriever.result = retrievalOf(itemOf(*doc, chunks[0], 1), itemOf(*doc, chunks[1], 2))
	env.model.fn = func(*llm.Request) (*llm.Response, error) {
		return modelAnswerJSON(chunks[0].ID, chunks[0].ID, 987654321, 0), nil
	}

	answer, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "高血压怎么运动？"})
	if err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if len(answer.Citations) != 1 || answer.Citations[0].ChunkID != chunks[0].ID {
		t.Fatalf("无效/重复引用未被过滤: %+v", answer.Citations)
	}
}

func TestAIChatNoCitationAddsDisclaimer(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-user-nocite")
	doc, chunks := seedIndexDoc(t, env.knowledge, "ai-nocite", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, nil, 1)
	env.retriever.result = retrievalOf(itemOf(*doc, chunks[0], 1))
	env.model.fn = func(*llm.Request) (*llm.Response, error) { return modelAnswerJSON(), nil }

	answer, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "高血压是什么？"})
	if err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if len(answer.Citations) != 0 {
		t.Fatalf("不应有引用: %+v", answer.Citations)
	}
	if !strings.HasPrefix(answer.Answer, "以下回答未直接引用知识库资料，仅供参考。") {
		t.Fatalf("缺少无引用声明: %q", answer.Answer)
	}
	if answer.EvidenceStatus != "no_citation" {
		t.Fatalf("证据状态应为 no_citation，实际 %q", answer.EvidenceStatus)
	}
}

func TestAIChatNoEvidenceWithoutLLMCall(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-user-empty")
	env.retriever.result = &service.RetrievalResult{Mode: "rrf"}

	answer, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "怎么降血压？"})
	if err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if answer.Mode != "no_evidence" || !answer.InsufficientEvidence {
		t.Fatalf("应为无资料模式: %+v", answer)
	}
	if env.model.calls != 0 {
		t.Fatalf("无资料时不得调用模型，实际 %d 次", env.model.calls)
	}
	if answer.Model != "" || answer.Usage != nil {
		t.Fatalf("无资料时不应有模型信息: %+v", answer)
	}
}

func TestAIChatDropsChunksOfUnapprovedDocument(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-user-pending")
	doc, chunks := seedIndexDoc(t, env.knowledge, "ai-pending", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewPending, nil, 1)
	env.retriever.result = retrievalOf(itemOf(*doc, chunks[0], 1))

	answer, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "未审核资料能回答吗？"})
	if err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if answer.Mode != "no_evidence" {
		t.Fatalf("未审核文档切片必须被剔除: %+v", answer)
	}
	if env.model.calls != 0 {
		t.Fatalf("剔除后不应调用模型")
	}
}

func TestAIChatSafetyFallbackOnRetrievalError(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-user-emergency")
	env.retriever.err = errcode.ErrRAGUnavailable

	answer, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "突然胸痛怎么办？"})
	if err != nil {
		t.Fatalf("急症问题不应直接失败: %v", err)
	}
	if answer.Mode != "safety_fallback" {
		t.Fatalf("应为安全兜底: %+v", answer)
	}
	if answer.Safety == nil || answer.Safety.Level != "emergency" {
		t.Fatalf("缺少急症提示: %+v", answer.Safety)
	}
	if !strings.Contains(answer.Answer, "120") {
		t.Fatalf("兜底回答应包含急救提示: %q", answer.Answer)
	}
	if env.model.calls != 0 {
		t.Fatalf("安全兜底不应调用模型")
	}
}

func TestAIChatMapsRetrievalError(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-user-retr-err")
	env.retriever.err = errcode.ErrRAGTimeout

	_, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "高血压怎么吃？"})
	if err == nil {
		t.Fatalf("检索失败应返回错误")
	}
	if code := errCode(err); code != errcode.ErrRAGTimeout.Code {
		t.Fatalf("应透传检索错误码 %d，实际 %d", errcode.ErrRAGTimeout.Code, code)
	}
}

func TestAIChatMapsLLMError(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-user-llm-err")
	doc, chunks := seedIndexDoc(t, env.knowledge, "ai-llm-err", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, nil, 1)
	env.retriever.result = retrievalOf(itemOf(*doc, chunks[0], 1))

	cases := []struct {
		kind llm.Kind
		code int
	}{
		{llm.KindTimeout, errcode.ErrAITimeout.Code},
		{llm.KindAuth, errcode.ErrAINotConfigured.Code},
		{llm.KindRateLimited, errcode.ErrAIRateLimited.Code},
		{llm.KindBadResponse, errcode.ErrAIResponseInvalid.Code},
	}
	for _, tc := range cases {
		env.model.fn = func(*llm.Request) (*llm.Response, error) {
			return nil, &llm.Error{Kind: tc.kind, Message: "boom"}
		}
		_, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "高血压是什么？"})
		if code := errCode(err); code != tc.code {
			t.Fatalf("kind=%s 期望错误码 %d，实际 %d", tc.kind, tc.code, code)
		}
	}
}

func TestAIChatRepairsNonJSONAnswer(t *testing.T) {
	env := newAIEnv(t, func(cfg *config.Config) { cfg.AI.MaxRetries = 1 })
	uid := seedAIUser(t, env.db, "ai-user-repair")
	doc, chunks := seedIndexDoc(t, env.knowledge, "ai-repair", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, nil, 1)
	env.retriever.result = retrievalOf(itemOf(*doc, chunks[0], 1))
	first := true
	env.model.fn = func(*llm.Request) (*llm.Response, error) {
		if first {
			first = false
			return &llm.Response{Content: "这不是 JSON", Model: "mock-health-qa"}, nil
		}
		return modelAnswerJSON(chunks[0].ID), nil
	}

	answer, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "高血压怎么控制？"})
	if err != nil {
		t.Fatalf("修复重试后应成功: %v", err)
	}
	if answer.Mode != "model" || env.model.calls != 2 {
		t.Fatalf("应重试一次，实际调用 %d 次", env.model.calls)
	}
	last := env.model.reqs[len(env.model.reqs)-1]
	found := false
	for _, m := range last.Messages {
		if m.Role == llm.RoleUser && strings.Contains(m.Content, "上一次的输出不是合法的 JSON 对象") {
			found = true
		}
	}
	if !found {
		t.Fatalf("第二次请求应包含修复提示: %+v", last.Messages)
	}
}

func TestAIChatIsolationBetweenUsers(t *testing.T) {
	env := newAIEnv(t)
	owner := seedAIUser(t, env.db, "ai-user-owner")
	other := seedAIUser(t, env.db, "ai-user-other")
	doc, chunks := seedIndexDoc(t, env.knowledge, "ai-iso", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, nil, 1)
	env.retriever.result = retrievalOf(itemOf(*doc, chunks[0], 1))

	first, err := env.svc.Chat(context.Background(), owner, &request.ChatReq{Message: "高血压是什么？"})
	if err != nil {
		t.Fatalf("首个用户问答失败: %v", err)
	}
	convID := first.ConversationID
	_, err = env.svc.Chat(context.Background(), other, &request.ChatReq{ConversationID: &convID, Message: "我想看别人的会话"})
	if code := errCode(err); code != errcode.ErrAIConversationDenied.Code {
		t.Fatalf("跨用户访问应被拒绝: %d", code)
	}
	if _, err := env.svc.ConversationDetail(context.Background(), other, convID); errCode(err) != errcode.ErrAIConversationDenied.Code {
		t.Fatalf("跨用户读取详情应被拒绝")
	}
}

func TestAIChatHistoryIsNotDuplicated(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-user-history")
	doc, chunks := seedIndexDoc(t, env.knowledge, "ai-history", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, nil, 1)
	env.retriever.result = retrievalOf(itemOf(*doc, chunks[0], 1))
	env.model.fn = func(*llm.Request) (*llm.Response, error) { return modelAnswerJSON(chunks[0].ID), nil }

	first, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "第一问：高血压是什么？"})
	if err != nil {
		t.Fatalf("第一轮失败: %v", err)
	}
	convID := first.ConversationID
	if _, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{ConversationID: &convID, Message: "第二问：怎么运动？"}); err != nil {
		t.Fatalf("第二轮失败: %v", err)
	}
	if len(env.model.reqs) != 2 {
		t.Fatalf("应有两次模型调用，实际 %d", len(env.model.reqs))
	}
	second := env.model.reqs[1]
	count := 0
	for _, m := range second.Messages {
		if m.Role == llm.RoleUser && strings.Contains(m.Content, "第二问") {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("当前问题不应重复进入上下文，出现 %d 次", count)
	}
	hasFirstAnswer := false
	for _, m := range second.Messages {
		if m.Role == llm.RoleAssistant && strings.Contains(m.Content, testAnswerText) {
			hasFirstAnswer = true
		}
	}
	if !hasFirstAnswer {
		t.Fatalf("第二轮应带上第一轮回答作为历史")
	}
}

func TestAIChatValidationAndFeatureFlag(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-user-valid")
	if _, err := env.svc.Chat(context.Background(), uid, nil); errCode(err) != errcode.ErrInvalidParam.Code {
		t.Fatalf("空请求应返回参数错误")
	}
	if _, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "   "}); errCode(err) != errcode.ErrInvalidParam.Code {
		t.Fatalf("空白提问应返回参数错误")
	}
	if _, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: strings.Repeat("心", env.cfg.AI.MaxMessageChars+1)}); errCode(err) != errcode.ErrInvalidParam.Code {
		t.Fatalf("超长提问应返回参数错误")
	}
	if _, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "高血压", Stream: true}); errCode(err) != errcode.ErrInvalidParam.Code {
		t.Fatalf("流式模式应被拒绝")
	}
	if _, err := env.svc.Chat(context.Background(), 0, &request.ChatReq{Message: "高血压"}); errCode(err) != errcode.ErrUnauthorized.Code {
		t.Fatalf("未登录应返回 401")
	}

	disabled := newAIEnv(t, func(cfg *config.Config) { cfg.AI.Enabled = ptr(false) })
	uid2 := seedAIUser(t, disabled.db, "ai-user-disabled")
	if _, err := disabled.svc.Chat(context.Background(), uid2, &request.ChatReq{Message: "高血压"}); errCode(err) != errcode.ErrAINotConfigured.Code {
		t.Fatalf("AI 关闭时应返回未配置错误")
	}
}

func TestAIChatMedicationNotice(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-user-med")
	doc, chunks := seedIndexDoc(t, env.knowledge, "ai-med", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, nil, 1)
	env.retriever.result = retrievalOf(itemOf(*doc, chunks[0], 1))
	env.model.fn = func(*llm.Request) (*llm.Response, error) { return modelAnswerJSON(chunks[0].ID), nil }

	answer, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "降压药可以自己停药吗？"})
	if err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if answer.Safety == nil || answer.Safety.Level != "caution" {
		t.Fatalf("用药问题应附提示: %+v", answer.Safety)
	}
	if !strings.HasPrefix(answer.Answer, "用药调整") {
		t.Fatalf("回答应以用药提示开头: %q", answer.Answer)
	}
}

type citeSpec struct {
	ChunkID uint64
	Reason  string
}

// answerWithCitations 构造一条自定义模型回答（可带引用理由），用于安全与错误映射用例。
func answerWithCitations(answer string, specs ...citeSpec) *llm.Response {
	type citation struct {
		ChunkID uint64 `json:"chunk_id"`
		Reason  string `json:"reason"`
	}
	payload := struct {
		Answer               string     `json:"answer"`
		Citations            []citation `json:"citations"`
		InsufficientEvidence bool       `json:"insufficient_evidence"`
	}{Answer: answer}
	for _, s := range specs {
		payload.Citations = append(payload.Citations, citation{ChunkID: s.ChunkID, Reason: s.Reason})
	}
	raw, _ := json.Marshal(payload)
	return &llm.Response{Content: string(raw), Model: "mock-health-qa"}
}

// injectAssistantInsertFailure 在 GORM Create 前注入错误，模拟助手消息写库失败。
func injectAssistantInsertFailure(db *gorm.DB) *bool {
	fail := true
	err := db.Callback().Create().Before("gorm:create").Register("test:fail_assistant_message", func(tx *gorm.DB) {
		if m, ok := tx.Statement.Dest.(*entity.AIMessage); ok && fail && m.MessageRole == entity.RoleAssistant {
			tx.AddError(errors.New("injected assistant insert failure"))
		}
	})
	if err != nil {
		panic(err)
	}
	return &fail
}

func assertNoConversations(t *testing.T, env *aiEnv, uid uint64) {
	t.Helper()
	convs, total, err := env.repo.ListConversations(context.Background(), uid, 0, 50)
	if err != nil {
		t.Fatalf("读取会话列表失败: %v", err)
	}
	if total != 0 || len(convs) != 0 {
		t.Fatalf("失败请求不应留下会话: total=%d", total)
	}
}

// H1：解析失败重试耗尽后必须映射为 502 + 60005，而不是 503 + 60002。
func TestAIChatParseFailureMapsTo60005(t *testing.T) {
	env := newAIEnv(t, func(cfg *config.Config) { cfg.AI.MaxRetries = 1 })
	uid := seedAIUser(t, env.db, "ai-user-parse")
	doc, chunks := seedIndexDoc(t, env.knowledge, "ai-parse", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, nil, 1)
	env.retriever.result = retrievalOf(itemOf(*doc, chunks[0], 1))
	env.model.fn = func(*llm.Request) (*llm.Response, error) {
		return &llm.Response{Content: "这不是 JSON", Model: "mock-health-qa"}, nil
	}

	_, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "高血压怎么控制？"})
	var bizErr *errcode.Error
	if !errors.As(err, &bizErr) {
		t.Fatalf("应返回业务错误，实际 %v", err)
	}
	if bizErr.Code != errcode.ErrAIResponseInvalid.Code || bizErr.HTTPStatus != 502 {
		t.Fatalf("解析失败应映射 502/%d，实际 %d/%d", errcode.ErrAIResponseInvalid.Code, bizErr.HTTPStatus, bizErr.Code)
	}
	if env.model.calls != 2 {
		t.Fatalf("MaxRetries=1 时应调用 2 次（含修复重试），实际 %d 次", env.model.calls)
	}
	// 失败请求不落库（H3 的另一面）。
	assertNoConversations(t, env, uid)
}

// H2：正文命中违规用药建议时整段替换，模型原文与引用都不返回。
func TestAIChatBlocksViolatingAnswer(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-user-block-answer")
	doc, chunks := seedIndexDoc(t, env.knowledge, "ai-block", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, nil, 1)
	env.retriever.result = retrievalOf(itemOf(*doc, chunks[0], 1))
	const violating = "你的血压已经正常了，可以停药了。"
	env.model.fn = func(*llm.Request) (*llm.Response, error) {
		return answerWithCitations(violating, citeSpec{ChunkID: chunks[0].ID, Reason: "与问题直接相关"}), nil
	}

	answer, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "血压正常了可以停药吗？"})
	if err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if strings.Contains(answer.Answer, "可以停药") || strings.Contains(answer.Answer, violating) {
		t.Fatalf("违规原文不应出现在回答中: %q", answer.Answer)
	}
	if !strings.Contains(answer.Answer, "已被安全策略拦截") {
		t.Fatalf("应替换为固定安全话术: %q", answer.Answer)
	}
	if len(answer.Citations) != 0 {
		t.Fatalf("拦截后不应返回模型引用: %+v", answer.Citations)
	}
	if answer.Safety == nil || answer.Safety.Level != "caution" || !strings.Contains(strings.Join(answer.Safety.Reasons, ","), "回答涉及用药调整") {
		t.Fatalf("应标记违规用药: %+v", answer.Safety)
	}
	// 落库的助手消息必须是安全话术，而不是模型原文。
	msgs, total, err := env.repo.ListMessages(context.Background(), answer.ConversationID, nil, 0, 10)
	if err != nil || total != 2 || len(msgs) != 2 {
		t.Fatalf("消息落库数量错误: total=%d err=%v", total, err)
	}
	if strings.Contains(msgs[1].Content, "可以停药") {
		t.Fatalf("落库内容不应包含违规原文: %q", msgs[1].Content)
	}
}

// H2：正文安全、只有引用理由违规，也必须拦截（引用理由同样透出给用户）。
func TestAIChatBlocksViolatingCitationReason(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-user-block-reason")
	doc, chunks := seedIndexDoc(t, env.knowledge, "ai-block-reason", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, nil, 1)
	env.retriever.result = retrievalOf(itemOf(*doc, chunks[0], 1))
	env.model.fn = func(*llm.Request) (*llm.Response, error) {
		return answerWithCitations(testAnswerText, citeSpec{ChunkID: chunks[0].ID, Reason: "建议直接停药观察"}), nil
	}

	answer, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "高血压怎么控制？"})
	if err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if strings.Contains(answer.Answer, testAnswerText) {
		t.Fatalf("引用理由违规时正文也不应返回模型原文: %q", answer.Answer)
	}
	if len(answer.Citations) != 0 {
		t.Fatalf("违规触发时不得返回模型引用: %+v", answer.Citations)
	}
	if answer.Safety == nil || answer.Safety.Level != "caution" {
		t.Fatalf("应标记安全提示: %+v", answer.Safety)
	}
}

// H2：否定表达（「不要自行停药」）是正确提醒，不能被误判为违规。
func TestAIChatKeepsNegatedMedicationAdvice(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-user-negate")
	doc, chunks := seedIndexDoc(t, env.knowledge, "ai-negate", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, nil, 1)
	env.retriever.result = retrievalOf(itemOf(*doc, chunks[0], 1))
	const safe = "不要自行停药，也不要自行加量，请咨询医生后调整。"
	env.model.fn = func(*llm.Request) (*llm.Response, error) {
		return answerWithCitations(safe, citeSpec{ChunkID: chunks[0].ID, Reason: "提醒遵医嘱"}), nil
	}

	answer, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "降压药可以自己停吗？"})
	if err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if !strings.Contains(answer.Answer, safe) {
		t.Fatalf("安全提醒不应被拦截: %q", answer.Answer)
	}
	if len(answer.Citations) != 1 {
		t.Fatalf("安全回答应保留引用: %+v", answer.Citations)
	}
}

// H3：检索失败（非急症）不写任何消息，也不留下空会话。
func TestAIChatRetrievalFailureWritesNothing(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-user-retr-nothing")
	env.retriever.err = errcode.ErrRAGUnavailable

	_, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "高血压怎么吃？"})
	if errCode(err) != errcode.ErrRAGUnavailable.Code {
		t.Fatalf("应透传检索错误，实际 %v", err)
	}
	assertNoConversations(t, env, uid)
}

// H3：模型失败不写任何消息，也不留下空会话。
func TestAIChatLLMFailureWritesNothing(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-user-llm-nothing")
	doc, chunks := seedIndexDoc(t, env.knowledge, "ai-llm-nothing", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, nil, 1)
	env.retriever.result = retrievalOf(itemOf(*doc, chunks[0], 1))
	env.model.fn = func(*llm.Request) (*llm.Response, error) {
		return nil, &llm.Error{Kind: llm.KindTimeout, Message: "upstream timeout"}
	}

	_, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "高血压怎么运动？"})
	if errCode(err) != errcode.ErrAITimeout.Code {
		t.Fatalf("应映射超时错误，实际 %v", err)
	}
	assertNoConversations(t, env, uid)
}

// H3：首轮助手消息写失败时，会话与用户消息都必须回滚；恢复后可正常完成。
func TestAIChatFirstTurnSaveFailureRollsBackAll(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-user-turn-fail")
	doc, chunks := seedIndexDoc(t, env.knowledge, "ai-turn-fail", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, nil, 1)
	env.retriever.result = retrievalOf(itemOf(*doc, chunks[0], 1))
	env.model.fn = func(*llm.Request) (*llm.Response, error) { return modelAnswerJSON(chunks[0].ID), nil }

	fail := injectAssistantInsertFailure(env.db)
	if _, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "第一个问题：高血压怎么吃？"}); errCode(err) != errcode.ErrInternal.Code {
		t.Fatalf("应返回内部错误，实际 %v", err)
	}
	assertNoConversations(t, env, uid)

	*fail = false
	answer, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "第一个问题：高血压怎么吃？"})
	if err != nil {
		t.Fatalf("恢复后问答失败: %v", err)
	}
	msgs, total, err := env.repo.ListMessages(context.Background(), answer.ConversationID, nil, 0, 10)
	if err != nil || total != 2 || len(msgs) != 2 {
		t.Fatalf("恢复后应写入两条消息: total=%d err=%v", total, err)
	}
	if msgs[0].SequenceNo != 1 || msgs[1].SequenceNo != 2 {
		t.Fatalf("成功轮次序号应为 1/2: %+v", msgs)
	}
	// 首次失败的问题不应作为历史被带进第二次请求（只出现为当前问题一次）。
	last := env.model.reqs[len(env.model.reqs)-1]
	count := 0
	for _, m := range last.Messages {
		if strings.Contains(m.Content, "第一个问题") {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("失败请求的孤儿消息不应进入上下文，出现 %d 次", count)
	}
}

// H3：已有会话内失败，不追加用户消息；再次提问时看不到失败问题。
func TestAIChatExistingConversationSaveFailureKeepsNoOrphan(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-user-turn-fail2")
	doc, chunks := seedIndexDoc(t, env.knowledge, "ai-turn-fail2", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, nil, 1)
	env.retriever.result = retrievalOf(itemOf(*doc, chunks[0], 1))
	env.model.fn = func(*llm.Request) (*llm.Response, error) { return modelAnswerJSON(chunks[0].ID), nil }

	conv, err := env.svc.CreateConversation(context.Background(), uid, &request.ConversationCreateReq{Title: "历史会话"})
	if err != nil {
		t.Fatalf("创建会话失败: %v", err)
	}
	fail := injectAssistantInsertFailure(env.db)
	if _, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{
		ConversationID: &conv.ID,
		Message:        "会失败的问题",
	}); errCode(err) != errcode.ErrInternal.Code {
		t.Fatalf("应返回内部错误，实际 %v", err)
	}
	if _, total, _ := env.repo.ListMessages(context.Background(), conv.ID, nil, 0, 10); total != 0 {
		t.Fatalf("失败轮次不应写入消息，实际 %d 条", total)
	}

	*fail = false
	answer, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{ConversationID: &conv.ID, Message: "正常的问题"})
	if err != nil {
		t.Fatalf("恢复后问答失败: %v", err)
	}
	msgs, total, _ := env.repo.ListMessages(context.Background(), conv.ID, nil, 0, 10)
	if total != 2 || len(msgs) != 2 || msgs[0].SequenceNo != 1 {
		t.Fatalf("恢复后应写入本轮两条消息: total=%d msgs=%+v", total, msgs)
	}
	if answer.ConversationID != conv.ID {
		t.Fatalf("会话 ID 错误: %d", answer.ConversationID)
	}
	last := env.model.reqs[len(env.model.reqs)-1]
	for _, m := range last.Messages {
		if strings.Contains(m.Content, "会失败的问题") {
			t.Fatalf("失败请求的孤儿消息不应进入上下文: %+v", last.Messages)
		}
	}
}

func TestAIConversationLifecycle(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-user-conv")
	ctx := context.Background()

	conv, err := env.svc.CreateConversation(ctx, uid, &request.ConversationCreateReq{Title: "我的健康问答"})
	if err != nil {
		t.Fatalf("创建会话失败: %v", err)
	}
	list, total, err := env.svc.ListConversations(ctx, uid, &request.PageQuery{})
	if err != nil || total != 1 || len(list) != 1 || list[0].Title != "我的健康问答" {
		t.Fatalf("会话列表错误: total=%d err=%v", total, err)
	}
	detail, err := env.svc.ConversationDetail(ctx, uid, conv.ID)
	if err != nil || len(detail.Messages) != 0 {
		t.Fatalf("会话详情错误: %v", err)
	}
	if _, _, err := env.svc.Messages(ctx, uid, conv.ID, nil, &request.PageQuery{}); err != nil {
		t.Fatalf("读取消息失败: %v", err)
	}
	if err := env.svc.DeleteConversation(ctx, uid, conv.ID); err != nil {
		t.Fatalf("删除会话失败: %v", err)
	}
	if _, err := env.svc.ConversationDetail(ctx, uid, conv.ID); errCode(err) != errcode.ErrAIConversationDenied.Code {
		t.Fatalf("删除后应不可见")
	}
	if err := env.svc.DeleteConversation(ctx, uid, conv.ID); errCode(err) != errcode.ErrAIConversationDenied.Code {
		t.Fatalf("重复删除应返回 %d", errcode.ErrAIConversationDenied.Code)
	}
}
