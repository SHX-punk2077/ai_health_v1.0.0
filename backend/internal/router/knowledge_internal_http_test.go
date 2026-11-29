package router

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ai_health/internal/config"
	"ai_health/internal/handler"
	"ai_health/internal/pkg/cache"
	jwtmgr "ai_health/internal/pkg/jwt"
)

const testInternalToken = "test-internal-token-0123456789abcdef"

// newInternalTestRouter 构造带受控内部知识路由的引擎。
// handler 的 Service 故意传 nil：这些用例只覆盖认证、参数绑定与大小限制，
// 真正落库路径由 service 层集成测试覆盖。
func newInternalTestRouter(t *testing.T, token string) http.Handler {
	t.Helper()
	cfg := &config.Config{}
	cfg.Server.Mode = "test"
	cfg.JWT.Secret = "0123456789abcdef0123456789abcdef"
	cfg.JWT.Issuer = "test"
	cfg.JWT.AccessTTL = time.Minute
	cfg.JWT.RefreshTTL = time.Hour
	cfg.Internal.Token = token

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
	return New(cfg, h, tokens, cache.New(nil), nil)
}

type internalBody struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func doInternalRequest(t *testing.T, h http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("X-Internal-Token", token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func decodeInternalBody(t *testing.T, w *httptest.ResponseRecorder) internalBody {
	t.Helper()
	var b internalBody
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Fatalf("响应不是 JSON: %s", w.Body.String())
	}
	return b
}

func TestInternalKnowledgeRoutesRegistered(t *testing.T) {
	h := newInternalTestRouter(t, testInternalToken)

	cases := []struct{ method, path string }{
		{http.MethodPost, "/internal/v1/knowledge/documents/import"},
		{http.MethodGet, "/internal/v1/knowledge/documents/status"},
	}
	for _, tc := range cases {
		w := doInternalRequest(t, h, tc.method, tc.path, "", "")
		// 路由存在时会被 InternalAuth 拦成 401；不存在时 NoRoute 返回 404 + 10002。
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s 应已注册并被认证拦截，实际 HTTP %d body=%s", tc.method, tc.path, w.Code, w.Body.String())
		}
		if b := decodeInternalBody(t, w); b.Code != 20001 {
			t.Fatalf("%s %s 未认证应返回 20001，实际 %+v", tc.method, tc.path, b)
		}
	}

	// 普通用户命名空间不应出现内部知识路由。
	w := doInternalRequest(t, h, http.MethodPost, "/api/v1/internal/v1/knowledge/documents/import", testInternalToken, "{}")
	if w.Code != http.StatusNotFound {
		t.Fatalf("内部知识接口不得挂到 /api/v1 下，实际 HTTP %d", w.Code)
	}
}

func TestInternalKnowledgeAuthRejects(t *testing.T) {
	h := newInternalTestRouter(t, testInternalToken)

	// 缺少令牌。
	w := doInternalRequest(t, h, http.MethodPost, "/internal/v1/knowledge/documents/import", "", "{}")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("缺少令牌应 401，实际 %d", w.Code)
	}
	if b := decodeInternalBody(t, w); b.Code != 20001 {
		t.Fatalf("缺少令牌应 20001，实际 %+v", b)
	}

	// 错误令牌。
	w = doInternalRequest(t, h, http.MethodPost, "/internal/v1/knowledge/documents/import", "wrong-token", "{}")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("错误令牌应 401，实际 %d", w.Code)
	}
	if b := decodeInternalBody(t, w); b.Code != 20001 {
		t.Fatalf("错误令牌应 20001，实际 %+v", b)
	}

	// 服务端未配置令牌必须 fail-closed，即使请求头为空也不能放行。
	h = newInternalTestRouter(t, "")
	w = doInternalRequest(t, h, http.MethodPost, "/internal/v1/knowledge/documents/import", "", "{}")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("未配置令牌应 fail-closed 401，实际 %d", w.Code)
	}
}

func TestInternalKnowledgeInvalidPayload(t *testing.T) {
	h := newInternalTestRouter(t, testInternalToken)

	// 非法 JSON 在进入 Service 之前就被拒绝。
	w := doInternalRequest(t, h, http.MethodPost, "/internal/v1/knowledge/documents/import", testInternalToken, "{not-json")
	if w.Code != http.StatusOK {
		t.Fatalf("业务参数错误 HTTP 应为 200，实际 %d", w.Code)
	}
	if b := decodeInternalBody(t, w); b.Code != 10001 {
		t.Fatalf("非法 JSON 应返回 10001，实际 %+v", b)
	}

	// 缺少 doc_key。
	w = doInternalRequest(t, h, http.MethodGet, "/internal/v1/knowledge/documents/status", testInternalToken, "")
	if w.Code != http.StatusOK {
		t.Fatalf("缺少 doc_key HTTP 应为 200，实际 %d", w.Code)
	}
	if b := decodeInternalBody(t, w); b.Code != 10001 {
		t.Fatalf("缺少 doc_key 应返回 10001，实际 %+v", b)
	}
}

func TestInternalKnowledgeBodyLimit(t *testing.T) {
	h := newInternalTestRouter(t, testInternalToken)

	req := httptest.NewRequest(http.MethodPost, "/internal/v1/knowledge/documents/import", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Token", testInternalToken)
	req.ContentLength = (32 << 20) + 1
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("超限请求 HTTP 应为 200，实际 %d", w.Code)
	}
	if b := decodeInternalBody(t, w); b.Code != 10001 {
		t.Fatalf("超过 32MB 应返回 10001，实际 %+v", b)
	}
}
func TestInternalKnowledgeIndexRoutesRegistered(t *testing.T) {
	h := newInternalTestRouter(t, testInternalToken)

	cases := []struct{ method, path string }{
		{http.MethodGet, "/internal/v1/knowledge/index/chunks"},
		{http.MethodPost, "/internal/v1/knowledge/index/chunks/validate"},
		{http.MethodPost, "/internal/v1/knowledge/index/versions"},
		{http.MethodGet, "/internal/v1/knowledge/index/versions/active"},
		{http.MethodPost, "/internal/v1/knowledge/index/versions/1/build-result"},
		{http.MethodPost, "/internal/v1/knowledge/index/versions/1/activate"},
		{http.MethodPost, "/internal/v1/knowledge/index/versions/1/fail"},
	}
	for _, tc := range cases {
		w := doInternalRequest(t, h, tc.method, tc.path, "", "")
		// 注册成功时先被 InternalAuth 拦成 401；未注册会落到 NoRoute 的 404 + 10002。
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s 应已注册并被认证拦截，实际 HTTP %d body=%s", tc.method, tc.path, w.Code, w.Body.String())
		}
		if b := decodeInternalBody(t, w); b.Code != 20001 {
			t.Fatalf("%s %s 未认证应返回 20001，实际 %+v", tc.method, tc.path, b)
		}
	}
}
