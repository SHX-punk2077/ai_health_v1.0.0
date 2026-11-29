package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// captureServer 记录收到的请求并返回固定响应，用于验证客户端行为。
type captureServer struct {
	*httptest.Server
	gotAuth   string
	gotPath   string
	gotBody   map[string]any
	callCount int
}

func newCaptureServer(t *testing.T, status int, body string) *captureServer {
	t.Helper()
	cs := &captureServer{}
	cs.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cs.callCount++
		cs.gotAuth = r.Header.Get("Authorization")
		cs.gotPath = r.URL.Path
		raw := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(raw)
		var parsed map[string]any
		_ = json.Unmarshal(raw, &parsed)
		cs.gotBody = parsed
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(cs.Close)
	return cs
}

func newTestClient(t *testing.T, baseURL string) *OpenAICompatible {
	t.Helper()
	return NewOpenAICompatible(OpenAIOptions{
		BaseURL:  baseURL,
		APIKey:   "sk-test-key-0123456789",
		Model:    "test-model",
		Provider: "testprovider",
		Timeout:  2 * time.Second,
	})
}

func TestGenerateSuccess(t *testing.T) {
	body := `{"model":"test-model-0613","choices":[{"message":{"content":"answer-ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":11,"completion_tokens":7,"total_tokens":18}}`
	cs := newCaptureServer(t, http.StatusOK, body)
	c := newTestClient(t, cs.URL)

	resp, err := c.Generate(context.Background(), &Request{
		Messages:    []Message{{Role: RoleUser, Content: "你好"}},
		Temperature: 0.3,
		MaxTokens:   512,
		JSONMode:    true,
	})
	if err != nil {
		t.Fatalf("生成失败: %v", err)
	}
	if resp.Content != "answer-ok" {
		t.Fatalf("content 错误: %q", resp.Content)
	}
	if resp.Model != "test-model-0613" || resp.FinishReason != "stop" {
		t.Fatalf("元数据错误: %+v", resp)
	}
	if resp.Usage.TotalTokens == nil || *resp.Usage.TotalTokens != 18 {
		t.Fatalf("usage 错误: %+v", resp.Usage)
	}
	if cs.gotPath != "/chat/completions" {
		t.Fatalf("请求路径错误: %s", cs.gotPath)
	}
	if cs.gotAuth != "Bearer sk-test-key-0123456789" {
		t.Fatalf("认证头错误: %q", cs.gotAuth)
	}
	if cs.gotBody["model"] != "test-model" {
		t.Fatalf("model 未下发: %+v", cs.gotBody)
	}
	if _, ok := cs.gotBody["response_format"]; !ok {
		t.Fatalf("JSONMode 应带 response_format: %+v", cs.gotBody)
	}
	if cs.gotBody["max_tokens"] == nil {
		t.Fatalf("max_tokens 未下发: %+v", cs.gotBody)
	}
}

func TestGenerateWithoutJSONMode(t *testing.T) {
	body := `{"choices":[{"message":{"content":"纯文本回答"}}]}`
	cs := newCaptureServer(t, http.StatusOK, body)
	c := newTestClient(t, cs.URL)

	resp, err := c.Generate(context.Background(), &Request{Messages: []Message{{Role: RoleUser, Content: "hi"}}})
	if err != nil {
		t.Fatalf("生成失败: %v", err)
	}
	if _, ok := cs.gotBody["response_format"]; ok {
		t.Fatalf("非 JSON 模式不应带 response_format: %+v", cs.gotBody)
	}
	if resp.Usage.TotalTokens != nil || resp.Usage.PromptTokens != nil {
		t.Fatalf("上游没给 usage 时必须为 nil: %+v", resp.Usage)
	}
	if resp.Model != "test-model" {
		t.Fatalf("响应无 model 时应回退请求 model: %q", resp.Model)
	}
}

func TestGenerateNotConfigured(t *testing.T) {
	cases := []struct {
		name string
		opt  OpenAIOptions
	}{
		{name: "缺密钥", opt: OpenAIOptions{BaseURL: "http://127.0.0.1:1", Model: "m"}},
		{name: "缺 base_url", opt: OpenAIOptions{APIKey: "k", Model: "m"}},
		{name: "缺 model", opt: OpenAIOptions{BaseURL: "http://127.0.0.1:1", APIKey: "k"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := NewOpenAICompatible(tc.opt)
			_, err := c.Generate(context.Background(), &Request{Messages: []Message{{Role: RoleUser, Content: "hi"}}})
			if KindOf(err) != KindNotConfigured {
				t.Fatalf("应为 not_configured，实际 %v", err)
			}
		})
	}
}

func TestGenerateBadRequestShape(t *testing.T) {
	c := newTestClient(t, "http://127.0.0.1:1")
	if _, err := c.Generate(context.Background(), nil); KindOf(err) != KindBadResponse {
		t.Fatalf("nil 请求应为 bad_response，实际 %v", err)
	}
	if _, err := c.Generate(context.Background(), &Request{}); KindOf(err) != KindBadResponse {
		t.Fatalf("空 messages 应为 bad_response，实际 %v", err)
	}
}

func TestGenerateStatusClassification(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		body     string
		wantKind Kind
		wantCode int
	}{
		{name: "401", status: http.StatusUnauthorized, body: `{"error":{"message":"invalid api key sk-abcdefghijk","code":"invalid_api_key"}}`, wantKind: KindAuth, wantCode: 401},
		{name: "403", status: http.StatusForbidden, body: `{"error":{"message":"forbidden"}}`, wantKind: KindAuth, wantCode: 403},
		{name: "429", status: http.StatusTooManyRequests, body: `{"error":{"message":"rate limit"}}`, wantKind: KindRateLimited, wantCode: 429},
		{name: "500", status: http.StatusInternalServerError, body: `{"error":{"message":"boom"}}`, wantKind: KindUpstream, wantCode: 500},
		{name: "503", status: http.StatusServiceUnavailable, body: `not json`, wantKind: KindUpstream, wantCode: 503},
		{name: "400", status: http.StatusBadRequest, body: `{"error":{"message":"response_format unsupported"}}`, wantKind: KindBadResponse, wantCode: 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cs := newCaptureServer(t, tc.status, tc.body)
			c := newTestClient(t, cs.URL)

			_, err := c.Generate(context.Background(), &Request{Messages: []Message{{Role: RoleUser, Content: "hi"}}})
			if KindOf(err) != tc.wantKind {
				t.Fatalf("kind=%v, want %v (err=%v)", KindOf(err), tc.wantKind, err)
			}
			var le *Error
			if !errors.As(err, &le) || le.StatusCode != tc.wantCode {
				t.Fatalf("status 错误: %+v", le)
			}
			if strings.Contains(err.Error(), "sk-abcdefghijk") {
				t.Fatalf("错误信息泄露密钥: %s", err.Error())
			}
			// 仅限流与 5xx 可重试；400 交给上层做 JSON 模式降级。
			wantRetry := tc.wantKind == KindRateLimited || tc.wantKind == KindUpstream
			if IsRetryable(err) != wantRetry {
				t.Fatalf("IsRetryable=%v, want %v (err=%v)", !wantRetry, wantRetry, err)
			}
			if tc.status == http.StatusBadRequest && le.StatusCode != http.StatusBadRequest {
				t.Fatalf("400 的 StatusCode 必须保留，供上层降级 JSON 模式: %+v", le)
			}
		})
	}
}

func TestGenerateInvalidPayload(t *testing.T) {
	cases := []struct {
		name string
		body string
		want Kind
	}{
		{name: "非 JSON", body: `<html>oops</html>`, want: KindBadResponse},
		{name: "无 choices", body: `{"choices":[]}`, want: KindEmptyResponse},
		{name: "空 content", body: `{"choices":[{"message":{"content":"   "}}]}`, want: KindEmptyResponse},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cs := newCaptureServer(t, http.StatusOK, tc.body)
			c := newTestClient(t, cs.URL)
			_, err := c.Generate(context.Background(), &Request{Messages: []Message{{Role: RoleUser, Content: "hi"}}})
			if KindOf(err) != tc.want {
				t.Fatalf("kind=%v, want %v", KindOf(err), tc.want)
			}
		})
	}
}

func TestGenerateTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"late"}}]}`))
	}))
	defer srv.Close()

	c := NewOpenAICompatible(OpenAIOptions{BaseURL: srv.URL, APIKey: "k", Model: "m"})
	_, err := c.Generate(context.Background(), &Request{
		Messages: []Message{{Role: RoleUser, Content: "hi"}},
		Timeout:  20 * time.Millisecond,
	})
	if KindOf(err) != KindTimeout {
		t.Fatalf("应为 timeout，实际 %v", err)
	}
}

func TestGenerateCanceled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
	}))
	defer srv.Close()

	c := NewOpenAICompatible(OpenAIOptions{BaseURL: srv.URL, APIKey: "k", Model: "m"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := c.Generate(ctx, &Request{Messages: []Message{{Role: RoleUser, Content: "hi"}}})
	if KindOf(err) != KindCanceled {
		t.Fatalf("应为 canceled，实际 %v", err)
	}
}

func TestGenerateConnectionFailure(t *testing.T) {
	c := NewOpenAICompatible(OpenAIOptions{BaseURL: "http://127.0.0.1:1", APIKey: "k", Model: "m", Timeout: 500 * time.Millisecond})
	_, err := c.Generate(context.Background(), &Request{Messages: []Message{{Role: RoleUser, Content: "hi"}}})
	if KindOf(err) != KindUpstream {
		t.Fatalf("应为 upstream，实际 %v", err)
	}
	if !IsRetryable(err) {
		t.Fatalf("连接失败应可重试")
	}
}

func TestClientName(t *testing.T) {
	cases := []struct {
		name string
		opt  OpenAIOptions
		want string
	}{
		{name: "model 优先", opt: OpenAIOptions{Model: "deepseek-chat", Provider: "deepseek"}, want: "deepseek-chat"},
		{name: "回退 provider", opt: OpenAIOptions{Provider: "deepseek"}, want: "deepseek"},
		{name: "全空", opt: OpenAIOptions{}, want: "openai_compatible"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := NewOpenAICompatible(tc.opt).Name(); got != tc.want {
				t.Fatalf("Name()=%q, want %q", got, tc.want)
			}
		})
	}
}

func TestClassifyStatusDetailTruncation(t *testing.T) {
	long := strings.Repeat("很长的错误说明", 60)
	err := classifyStatus(http.StatusInternalServerError, []byte(`{"error":{"message":"`+long+`"}}`))
	var le *Error
	if !errors.As(err, &le) {
		t.Fatalf("类型错误: %v", err)
	}
	if n := len([]rune(le.Message)); n > 201 {
		t.Fatalf("错误详情未截断: %d", n)
	}
}

func TestKindOfNonPackageError(t *testing.T) {
	if KindOf(errors.New("plain")) != KindUpstream {
		t.Fatalf("未知错误应归为 upstream")
	}
	if IsRetryable(errors.New("plain")) != true {
		t.Fatalf("未知错误按 upstream 处理，应可重试")
	}
	var nilErr *Error
	_ = nilErr
	if KindOf(nil) != KindUpstream {
		t.Fatalf("nil 也应归为 upstream，避免误判成功")
	}
}

// TestNewClientDefaultClientBlocksRedirects 确认未注入 HTTPClient 时创建的 Client 会阻断 3xx，
// 同时确认调用方注入的 HTTPClient 被原样保留（不得被本包改写策略）。
func TestNewClientDefaultClientBlocksRedirects(t *testing.T) {
	c := NewOpenAICompatible(OpenAIOptions{BaseURL: "http://127.0.0.1:1", APIKey: "k", Model: "m"})
	if c.httpClient.CheckRedirect == nil {
		t.Fatal("默认 http.Client 必须设置 CheckRedirect，否则 3xx 会被自动跟随并重发 POST body")
	}
	req, err := http.NewRequest(http.MethodPost, "http://127.0.0.1:1/chat/completions", strings.NewReader("{}"))
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	if got := c.httpClient.CheckRedirect(req, nil); !errors.Is(got, http.ErrUseLastResponse) {
		t.Fatalf("CheckRedirect=%v, want http.ErrUseLastResponse", got)
	}

	custom := &http.Client{}
	if got := NewOpenAICompatible(OpenAIOptions{HTTPClient: custom}); got.httpClient != custom {
		t.Fatal("调用方注入的 HTTPClient 必须原样使用")
	}
}

// TestGenerateRedirectNotFollowed 验证 301/302/303/307/308 都不被跟随：
// 一次 Generate 只能产生一条 wire 请求，307/308 更不得重发等值 POST body。
// 对应 S3-F-001-R1 结论：默认 Client 会跟随 3xx，307/308 经 GetBody 重放 body，
// 可能让上游处理两次而 CallCounter 只记一次。
func TestGenerateRedirectNotFollowed(t *testing.T) {
	cases := []struct {
		name   string
		status int
	}{
		{name: "301", status: http.StatusMovedPermanently},
		{name: "302", status: http.StatusFound},
		{name: "303", status: http.StatusSeeOther},
		{name: "307", status: http.StatusTemporaryRedirect},
		{name: "308", status: http.StatusPermanentRedirect},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var firstHits, secondHits int32
			var secondMethod string
			var secondBody []byte
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/final" {
					atomic.AddInt32(&secondHits, 1)
					secondMethod = r.Method
					secondBody, _ = io.ReadAll(r.Body)
					w.WriteHeader(http.StatusOK)
					return
				}
				atomic.AddInt32(&firstHits, 1)
				w.Header().Set("Location", "/final")
				w.WriteHeader(tc.status)
			}))
			t.Cleanup(srv.Close)

			c := newTestClient(t, srv.URL)
			_, err := c.Generate(context.Background(), &Request{Messages: []Message{{Role: RoleUser, Content: "hi"}}})

			if got := atomic.LoadInt32(&firstHits); got != 1 {
				t.Fatalf("首个请求次数=%d, want 1", got)
			}
			if got := atomic.LoadInt32(&secondHits); got != 0 {
				t.Fatalf("重定向被跟随：第二跳次数=%d（method=%q body=%q），一次 Generate 不得产生第二条 wire 请求",
					got, secondMethod, string(secondBody))
			}
			if KindOf(err) != KindBadResponse {
				t.Fatalf("kind=%v, want %v (err=%v)", KindOf(err), KindBadResponse, err)
			}
			var le *Error
			if !errors.As(err, &le) || le.StatusCode != tc.status {
				t.Fatalf("3xx 必须保留状态码并按 bad_response 分类: %+v", le)
			}
			if IsRetryable(err) {
				t.Fatalf("3xx 不得被判为可重试（否则应用层会重复发起 Generate）: %v", err)
			}
		})
	}
}
