package router

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"ai_health/internal/config"
	"ai_health/internal/handler"
	"ai_health/internal/pkg/cache"
	"ai_health/internal/pkg/errcode"
	jwtmgr "ai_health/internal/pkg/jwt"
	"ai_health/internal/service"
)

// fakeRetrievalService 只实现 handler 需要的窄接口，避免 router 测试依赖 MySQL。
type fakeRetrievalService struct {
	result   *service.RetrievalResult
	err      error
	calls    int
	gotQuery string
	gotTopK  int
}

func (f *fakeRetrievalService) Retrieve(_ context.Context, query string, topK int) (*service.RetrievalResult, error) {
	f.calls++
	f.gotQuery = query
	f.gotTopK = topK
	return f.result, f.err
}

// newRetrievalTestRouter 构造挂了检索 handler 的测试引擎。
func newRetrievalTestRouter(t *testing.T, svc *fakeRetrievalService) http.Handler {
	t.Helper()
	cfg := &config.Config{}
	cfg.Server.Mode = "test"
	cfg.JWT.Secret = "0123456789abcdef0123456789abcdef"
	cfg.JWT.Issuer = "test"
	cfg.JWT.AccessTTL = time.Minute
	cfg.JWT.RefreshTTL = time.Hour
	cfg.Internal.Token = testInternalToken

	tokens := jwtmgr.New(cfg.JWT.Secret, cfg.JWT.Issuer, cfg.JWT.AccessTTL, cfg.JWT.RefreshTTL)
	h := handler.New(
		handler.NewAuthHandler(nil),
		handler.NewUserHandler(nil),
		handler.NewRoleHandler(nil),
		handler.NewMenuHandler(nil),
		handler.NewHealthHandler(nil),
		handler.NewSportHandler(nil),
		handler.NewAIHandler(nil),
		handler.NewKnowledgeInternalHandler(nil, nil),
	)
	h.KnowledgeRetrieval = handler.NewKnowledgeRetrievalHandler(svc)
	return New(cfg, h, tokens, cache.New(nil), nil)
}

type retrievalEnvelope struct {
	Code    int                      `json:"code"`
	Message string                   `json:"message"`
	Data    *service.RetrievalResult `json:"data"`
}

func decodeRetrievalEnvelope(t *testing.T, body []byte) retrievalEnvelope {
	t.Helper()
	var env retrievalEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("响应不是 JSON: %s", string(body))
	}
	return env
}

func TestKnowledgeRetrievalUnauthorized(t *testing.T) {
	svc := &fakeRetrievalService{}
	h := newRetrievalTestRouter(t, svc)

	cases := []struct {
		name  string
		token string
	}{
		{name: "缺少令牌", token: ""},
		{name: "错误令牌", token: "wrong-token"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := doInternalRequest(t, h, http.MethodPost, "/internal/v1/knowledge/retrieval/search", tc.token, `{"query":"高血压","topK":2}`)
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("应 401，实际 HTTP %d body=%s", w.Code, w.Body.String())
			}
			if b := decodeInternalBody(t, w); b.Code != 20001 {
				t.Fatalf("应返回 20001，实际 %+v", b)
			}
			if svc.calls != 0 {
				t.Fatalf("未认证不应调用 service")
			}
		})
	}
}

func TestKnowledgeRetrievalSearchSuccess(t *testing.T) {
	rerankRank, rerankScore := 1, 5.26
	svc := &fakeRetrievalService{result: &service.RetrievalResult{
		Mode:           "rerank",
		Degraded:       false,
		IndexVersionID: "4",
		CandidateCount: 3,
		Returned:       1,
		HybridMS:       1.5,
		RerankMS:       12.5,
		TotalMS:        15.0,
		Items: []service.RetrievalItem{{
			ChunkID:         11,
			DocumentID:      2,
			DocumentVersion: 3,
			ChunkIndex:      1,
			ContentHash:     "hash",
			Content:         "高血压患者应规律运动",
			RRFScore:        0.032,
			RerankRank:      &rerankRank,
			RerankScore:     &rerankScore,
		}},
	}}
	h := newRetrievalTestRouter(t, svc)

	w := doInternalRequest(t, h, http.MethodPost, "/internal/v1/knowledge/retrieval/search", testInternalToken, `{"query":" 高血压如何运动 ","topK":2}`)
	if w.Code != http.StatusOK {
		t.Fatalf("应 200，实际 HTTP %d body=%s", w.Code, w.Body.String())
	}
	env := decodeRetrievalEnvelope(t, w.Body.Bytes())
	if env.Code != 0 || env.Data == nil {
		t.Fatalf("响应体错误: %+v", env)
	}
	data := env.Data
	if data.Mode != "rerank" || data.Degraded || data.IndexVersionID != "4" {
		t.Fatalf("data 字段错误: %+v", data)
	}
	if data.CandidateCount != 3 || data.Returned != 1 || len(data.Items) != 1 {
		t.Fatalf("data 统计字段错误: %+v", data)
	}
	if data.Items[0].ChunkID != 11 || data.Items[0].RerankScore == nil || *data.Items[0].RerankScore != 5.26 {
		t.Fatalf("item 字段错误: %+v", data.Items[0])
	}
	if svc.gotQuery != " 高血压如何运动 " || svc.gotTopK != 2 {
		t.Fatalf("service 入参错误: query=%q topK=%d", svc.gotQuery, svc.gotTopK)
	}
}

func TestKnowledgeRetrievalSearchInvalidJSON(t *testing.T) {
	svc := &fakeRetrievalService{}
	h := newRetrievalTestRouter(t, svc)

	w := doInternalRequest(t, h, http.MethodPost, "/internal/v1/knowledge/retrieval/search", testInternalToken, "{not-json")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 HTTP 400，实际 %d body=%s", w.Code, w.Body.String())
	}
	env := decodeRetrievalEnvelope(t, w.Body.Bytes())
	if env.Code != errcode.ErrInvalidParam.Code {
		t.Fatalf("应返回 10001，实际 %+v", env)
	}
	if svc.calls != 0 {
		t.Fatalf("绑定失败不应调用 service")
	}
}

func TestKnowledgeRetrievalSearchMissingQuery(t *testing.T) {
	svc := &fakeRetrievalService{}
	h := newRetrievalTestRouter(t, svc)

	w := doInternalRequest(t, h, http.MethodPost, "/internal/v1/knowledge/retrieval/search", testInternalToken, `{"topK":2}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("缺少 query 应 HTTP 400，实际 %d body=%s", w.Code, w.Body.String())
	}
	if env := decodeRetrievalEnvelope(t, w.Body.Bytes()); env.Code != errcode.ErrInvalidParam.Code {
		t.Fatalf("应返回 10001，实际 %+v", env)
	}
}

func TestKnowledgeRetrievalSearchServiceErrors(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   int
	}{
		{name: "RAG 超时", err: errcode.ErrRAGTimeout.WithDetail("混合检索超时"), wantStatus: http.StatusGatewayTimeout, wantCode: errcode.ErrRAGTimeout.Code},
		{name: "RAG 不可用", err: errcode.ErrRAGUnavailable.WithDetail("混合检索不可用"), wantStatus: http.StatusServiceUnavailable, wantCode: errcode.ErrRAGUnavailable.Code},
		{name: "参数错误", err: errcode.ErrInvalidParam.WithDetail("topK 越界"), wantStatus: http.StatusBadRequest, wantCode: errcode.ErrInvalidParam.Code},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeRetrievalService{err: tc.err}
			h := newRetrievalTestRouter(t, svc)

			w := doInternalRequest(t, h, http.MethodPost, "/internal/v1/knowledge/retrieval/search", testInternalToken, `{"query":"q","topK":2}`)
			if w.Code != tc.wantStatus {
				t.Fatalf("HTTP=%d, want %d body=%s", w.Code, tc.wantStatus, w.Body.String())
			}
			if env := decodeRetrievalEnvelope(t, w.Body.Bytes()); env.Code != tc.wantCode {
				t.Fatalf("code=%d, want %d", env.Code, tc.wantCode)
			}
		})
	}
}

func TestKnowledgeRetrievalRouteNotUnderAPIv1(t *testing.T) {
	h := newRetrievalTestRouter(t, &fakeRetrievalService{})
	w := doInternalRequest(t, h, http.MethodPost, "/api/v1/internal/v1/knowledge/retrieval/search", testInternalToken, `{"query":"q"}`)
	if w.Code != http.StatusNotFound {
		t.Fatalf("检索接口不得挂到 /api/v1 下，实际 HTTP %d", w.Code)
	}
}
