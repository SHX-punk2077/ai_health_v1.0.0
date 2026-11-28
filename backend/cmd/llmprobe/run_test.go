package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"ai_health/internal/ai/callcounter"
	"ai_health/internal/ai/llm"
)

const fakeOKBody = `{"model":"deepseek-flash","choices":[{"message":{"content":"可用"},"finish_reason":"stop"}],"usage":{"prompt_tokens":12,"completion_tokens":2,"total_tokens":14}}`

type capturedRequest struct {
	Path   string
	Proto  string
	Header http.Header
	Body   []byte
}

type fakeLLM struct {
	srv      *httptest.Server
	mu       sync.Mutex
	reqs     []capturedRequest
	status   int
	body     string
	delay    time.Duration
	redirect string
}

func newFakeLLM(t *testing.T) *fakeLLM {
	t.Helper()
	f := &fakeLLM{}
	f.srv = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.srv.Close)
	return f
}

func newFakeLLMTLS(t *testing.T) *fakeLLM {
	t.Helper()
	f := &fakeLLM{}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(f.handle))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	f.srv = srv
	t.Cleanup(srv.Close)
	return f
}

func (f *fakeLLM) handle(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	f.mu.Lock()
	f.reqs = append(f.reqs, capturedRequest{Path: r.URL.Path, Proto: r.Proto, Header: r.Header.Clone(), Body: body})
	delay, redirect, status, respBody := f.delay, f.redirect, f.status, f.body
	f.mu.Unlock()

	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		}
	}
	if redirect != "" {
		http.Redirect(w, r, redirect, http.StatusFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if status != 0 {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"error":{"message":"upstream failed"}}`)
		return
	}
	if respBody == "" {
		respBody = fakeOKBody
	}
	_, _ = io.WriteString(w, respBody)
}

func (f *fakeLLM) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.reqs)
}

func (f *fakeLLM) last(t *testing.T) capturedRequest {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.reqs) == 0 {
		t.Fatal("fake server 没有收到任何请求")
	}
	return f.reqs[len(f.reqs)-1]
}

func baseProbeOptions(t *testing.T, baseURL string) (probeOptions, *bytes.Buffer) {
	t.Helper()
	buf := &bytes.Buffer{}
	opt := probeOptions{
		Confirm: true,
		LookupEnv: func(key string) (string, bool) {
			if key == requiredKeyEnv {
				return "test-key-value", true
			}
			return "", false
		},
		Out:            buf,
		CounterPath:    filepath.Join(t.TempDir(), "calls.jsonl"),
		Provider:       officialProvider,
		Model:          officialModel,
		BaseURL:        baseURL,
		RunLimit:       1,
		TotalLimit:     defaultTotalLimit,
		RunBudgetUSD:   defaultRunBudgetUSD,
		TotalBudgetUSD: defaultTotalBudgetUSD,
		Timeout:        2 * time.Second,
		MaxTokens:      defaultMaxTokens,
		Temperature:    defaultTemperature,
		InputCeiling:   defaultInputCeiling,
	}
	return opt, buf
}

func readReports(t *testing.T, buf *bytes.Buffer) ([]map[string]any, map[string]any) {
	t.Helper()
	var calls []map[string]any
	var summary map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("输出行不是合法 JSON：%q: %v", line, err)
		}
		switch m["kind"] {
		case "call":
			calls = append(calls, m)
		case "summary":
			summary = m
		}
	}
	return calls, summary
}

func TestProbeRequiresConfirmation(t *testing.T) {
	f := newFakeLLM(t)
	opt, buf := baseProbeOptions(t, f.srv.URL)
	opt.Confirm = false
	if code := runProbe(context.Background(), opt); code != exitPreflight {
		t.Fatalf("exit=%d, want %d", code, exitPreflight)
	}
	if f.count() != 0 {
		t.Fatalf("未确认却发出了 %d 次请求", f.count())
	}
	if !strings.Contains(buf.String(), "confirm-real-request") {
		t.Fatalf("缺少确认提示：%s", buf.String())
	}
}

func TestProbeRejectsNonOfficialTarget(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*probeOptions)
	}{
		{"provider", func(o *probeOptions) { o.Provider = "mock" }},
		{"model", func(o *probeOptions) { o.Model = "deepseek-chat" }},
		{"base_v1", func(o *probeOptions) { o.BaseURL = officialBaseURL + "/v1" }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeLLM(t)
			opt, _ := baseProbeOptions(t, f.srv.URL)
			opt.StrictOfficial = true
			c.mutate(&opt)
			if code := runProbe(context.Background(), opt); code != exitPreflight {
				t.Fatalf("exit=%d, want %d", code, exitPreflight)
			}
			if f.count() != 0 {
				t.Fatalf("配置不合格却发出了 %d 次请求", f.count())
			}
		})
	}
}

func TestProbeMissingAPIKeyFailsClosed(t *testing.T) {
	f := newFakeLLM(t)
	opt, buf := baseProbeOptions(t, f.srv.URL)
	opt.LookupEnv = func(string) (string, bool) { return "", false }
	if code := runProbe(context.Background(), opt); code != exitPreflight {
		t.Fatalf("exit=%d, want %d", code, exitPreflight)
	}
	if f.count() != 0 {
		t.Fatalf("缺 Key 却发出了 %d 次请求", f.count())
	}
	if !strings.Contains(buf.String(), requiredKeyEnv) {
		t.Fatalf("提示里应出现变量名 %s：%s", requiredKeyEnv, buf.String())
	}
}

func TestProbeAPIKeyPrecedence(t *testing.T) {
	t.Run("primary_wins", func(t *testing.T) {
		f := newFakeLLM(t)
		opt, buf := baseProbeOptions(t, f.srv.URL)
		opt.LookupEnv = func(key string) (string, bool) {
			switch key {
			case requiredKeyEnv:
				return "primary-key-value", true
			case legacyKeyEnv:
				return "legacy-key-value", true
			}
			return "", false
		}
		if code := runProbe(context.Background(), opt); code != exitOK {
			t.Fatalf("exit=%d, want %d: %s", code, exitOK, buf.String())
		}
		if got := f.last(t).Header.Get("Authorization"); got != "Bearer primary-key-value" {
			t.Fatalf("Authorization=%q", got)
		}
		if strings.Contains(buf.String(), "primary-key-value") || strings.Contains(buf.String(), "legacy-key-value") {
			t.Fatalf("输出泄漏了 Key：%s", buf.String())
		}
	})

	t.Run("legacy_fallback_warns", func(t *testing.T) {
		f := newFakeLLM(t)
		opt, buf := baseProbeOptions(t, f.srv.URL)
		opt.LookupEnv = func(key string) (string, bool) {
			if key == legacyKeyEnv {
				return "legacy-key-value", true
			}
			return "", false
		}
		if code := runProbe(context.Background(), opt); code != exitOK {
			t.Fatalf("exit=%d, want %d: %s", code, exitOK, buf.String())
		}
		if got := f.last(t).Header.Get("Authorization"); got != "Bearer legacy-key-value" {
			t.Fatalf("Authorization=%q", got)
		}
		if !strings.Contains(buf.String(), legacyKeyEnv) {
			t.Fatalf("应提示兼容变量弃用：%s", buf.String())
		}
	})
}

func TestProbeReserveFailureSkipsRequest(t *testing.T) {
	f := newFakeLLM(t)
	opt, buf := baseProbeOptions(t, f.srv.URL)
	opt.CounterOpener = func(string, int) (counterAPI, error) {
		return nil, errors.New("counter unavailable")
	}
	if code := runProbe(context.Background(), opt); code != exitCounter {
		t.Fatalf("exit=%d, want %d", code, exitCounter)
	}
	if f.count() != 0 {
		t.Fatalf("Reserve 失败却发出了 %d 次请求", f.count())
	}
	if !strings.Contains(buf.String(), "counter error") {
		t.Fatalf("缺少计数器错误提示：%s", buf.String())
	}
}

func TestProbeQuotaExhaustedSkipsRequest(t *testing.T) {
	f := newFakeLLM(t)
	opt, _ := baseProbeOptions(t, f.srv.URL)
	path := filepath.Join(t.TempDir(), "calls.jsonl")
	c, err := callcounter.Open(path, 1)
	if err != nil {
		t.Fatalf("seed counter: %v", err)
	}
	if _, err := c.Reserve(officialModel, officialProvider); err != nil {
		t.Fatalf("seed reserve: %v", err)
	}
	opt.CounterPath = path
	opt.TotalLimit = 1
	if code := runProbe(context.Background(), opt); code != exitQuota {
		t.Fatalf("exit=%d, want %d", code, exitQuota)
	}
	if f.count() != 0 {
		t.Fatalf("额度已满却发出了 %d 次请求", f.count())
	}
}

func TestProbeSingleGenerateSingleRequest(t *testing.T) {
	f := newFakeLLM(t)
	opt, buf := baseProbeOptions(t, f.srv.URL)
	if code := runProbe(context.Background(), opt); code != exitOK {
		t.Fatalf("exit=%d, want %d: %s", code, exitOK, buf.String())
	}
	if f.count() != 1 {
		t.Fatalf("一次 Generate 产生了 %d 次 HTTP 请求", f.count())
	}
	calls, summary := readReports(t, buf)
	if len(calls) != 1 {
		t.Fatalf("call 记录=%d: %s", len(calls), buf.String())
	}
	if calls[0]["status"] != callcounter.StatusSuccess {
		t.Fatalf("status=%v", calls[0]["status"])
	}
	if summary == nil || summary["usedAfter"] != float64(1) || summary["calls"] != float64(1) {
		t.Fatalf("summary=%v: %s", summary, buf.String())
	}
}

// TestProbeSendsThinkingDisabled 检查探针实际发出的 HTTP 请求体：
// thinking 必须是 {"type":"disabled"} 对象，且其他既有字段保持原样。
func TestProbeSendsThinkingDisabled(t *testing.T) {
	f := newFakeLLM(t)
	opt, buf := baseProbeOptions(t, f.srv.URL)
	if code := runProbe(context.Background(), opt); code != exitOK {
		t.Fatalf("exit=%d, want %d: %s", code, exitOK, buf.String())
	}
	if f.count() != 1 {
		t.Fatalf("请求次数=%d", f.count())
	}

	req := f.last(t)
	var body map[string]any
	if err := json.Unmarshal(req.Body, &body); err != nil {
		t.Fatalf("请求体不是合法 JSON：%v: %s", err, req.Body)
	}

	thinking, ok := body["thinking"].(map[string]any)
	if !ok {
		t.Fatalf("thinking 必须是对象，实际 %T: %v", body["thinking"], body["thinking"])
	}
	if len(thinking) != 1 || thinking["type"] != "disabled" {
		t.Fatalf("thinking=%v, want {type:disabled}", thinking)
	}

	if body["model"] != officialModel {
		t.Fatalf("model=%v, want %q", body["model"], officialModel)
	}
	if body["stream"] != false {
		t.Fatalf("stream=%v, want false", body["stream"])
	}
	// defaultTemperature 是 float32，序列化为 JSON 后按 float64 解析，
	// 直接用 == 比较会因 float32→float64 精度差异失败，这里用极小容差。
	if got, ok := body["temperature"].(float64); !ok || math.Abs(got-float64(defaultTemperature)) > 1e-6 {
		t.Fatalf("temperature=%v, want %v", body["temperature"], defaultTemperature)
	}
	if body["max_tokens"] != float64(defaultMaxTokens) {
		t.Fatalf("max_tokens=%v, want %d", body["max_tokens"], defaultMaxTokens)
	}
	msgs, ok := body["messages"].([]any)
	if !ok || len(msgs) != 1 {
		t.Fatalf("messages=%v", body["messages"])
	}
	first, ok := msgs[0].(map[string]any)
	if !ok || first["role"] != "user" {
		t.Fatalf("messages[0]=%v", msgs[0])
	}
	if first["content"] != defaultPrompts()[0].Text {
		t.Fatalf("messages[0].content 不是当前 prompt")
	}
}

func TestProbeNoRetryOnHTTPError(t *testing.T) {
	f := newFakeLLM(t)
	f.status = http.StatusInternalServerError
	opt, buf := baseProbeOptions(t, f.srv.URL)
	if code := runProbe(context.Background(), opt); code != exitCallFailed {
		t.Fatalf("exit=%d, want %d: %s", code, exitCallFailed, buf.String())
	}
	if f.count() != 1 {
		t.Fatalf("5xx 被重试，请求数=%d", f.count())
	}
	calls, summary := readReports(t, buf)
	if len(calls) != 1 || calls[0]["status"] != callcounter.StatusFailed || calls[0]["httpStatus"] != float64(500) {
		t.Fatalf("call=%v", calls)
	}
	if calls[0]["errorKind"] != string(llm.KindUpstream) {
		t.Fatalf("errorKind=%v", calls[0]["errorKind"])
	}
	if summary == nil || summary["stopped"] != true {
		t.Fatalf("summary=%v", summary)
	}
}

func TestProbeNoRetryOnAuthError(t *testing.T) {
	f := newFakeLLM(t)
	f.status = http.StatusUnauthorized
	opt, buf := baseProbeOptions(t, f.srv.URL)
	if code := runProbe(context.Background(), opt); code != exitCallFailed {
		t.Fatalf("exit=%d, want %d: %s", code, exitCallFailed, buf.String())
	}
	if f.count() != 1 {
		t.Fatalf("401 被重试，请求数=%d", f.count())
	}
	calls, _ := readReports(t, buf)
	if len(calls) != 1 || calls[0]["errorKind"] != string(llm.KindAuth) || calls[0]["httpStatus"] != float64(401) {
		t.Fatalf("call=%v", calls)
	}
}

func TestProbeNoRetryOnRateLimit(t *testing.T) {
	f := newFakeLLM(t)
	f.status = http.StatusTooManyRequests
	opt, buf := baseProbeOptions(t, f.srv.URL)
	if code := runProbe(context.Background(), opt); code != exitCallFailed {
		t.Fatalf("exit=%d, want %d: %s", code, exitCallFailed, buf.String())
	}
	if f.count() != 1 {
		t.Fatalf("429 被重试，请求数=%d", f.count())
	}
	calls, _ := readReports(t, buf)
	if len(calls) != 1 || calls[0]["errorKind"] != string(llm.KindRateLimited) {
		t.Fatalf("call=%v", calls)
	}
}

func TestProbeNoRetryOnTimeout(t *testing.T) {
	f := newFakeLLM(t)
	f.delay = 1500 * time.Millisecond
	opt, buf := baseProbeOptions(t, f.srv.URL)
	opt.Timeout = 60 * time.Millisecond
	if code := runProbe(context.Background(), opt); code != exitCallFailed {
		t.Fatalf("exit=%d, want %d: %s", code, exitCallFailed, buf.String())
	}
	if f.count() != 1 {
		t.Fatalf("超时被重试，请求数=%d", f.count())
	}
	calls, _ := readReports(t, buf)
	if len(calls) != 1 || calls[0]["status"] != callcounter.StatusUnknown || calls[0]["errorKind"] != string(llm.KindTimeout) {
		t.Fatalf("call=%v: %s", calls, buf.String())
	}
}

func TestProbeRedirectNotFollowed(t *testing.T) {
	f := newFakeLLM(t)
	f.redirect = "/redirected"
	opt, buf := baseProbeOptions(t, f.srv.URL)
	if code := runProbe(context.Background(), opt); code != exitCallFailed {
		t.Fatalf("exit=%d, want %d: %s", code, exitCallFailed, buf.String())
	}
	if f.count() != 1 {
		t.Fatalf("3xx 被跟随，请求数=%d", f.count())
	}
	if got := f.last(t).Path; got != "/chat/completions" {
		t.Fatalf("path=%q", got)
	}
	calls, _ := readReports(t, buf)
	if len(calls) != 1 || calls[0]["httpStatus"] != float64(http.StatusFound) {
		t.Fatalf("call=%v", calls)
	}
}

func TestProbeDisablesHTTP2(t *testing.T) {
	f := newFakeLLMTLS(t)
	opt, buf := baseProbeOptions(t, f.srv.URL)
	opt.TLSConfig = &tls.Config{InsecureSkipVerify: true} // 仅测试用：信任 httptest 自签证书
	if code := runProbe(context.Background(), opt); code != exitOK {
		t.Fatalf("exit=%d, want %d: %s", code, exitOK, buf.String())
	}
	if f.count() != 1 {
		t.Fatalf("请求数=%d", f.count())
	}
	if got := f.last(t).Proto; got != "HTTP/1.1" {
		t.Fatalf("协商到的协议是 %q，说明 HTTP/2 未被禁用", got)
	}
}

func TestProbeIgnoresEnvironmentProxy(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:9")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:9")
	t.Setenv("ALL_PROXY", "http://127.0.0.1:9")

	tr, ok := newProbeHTTPClient(time.Second, nil).Transport.(*http.Transport)
	if !ok {
		t.Fatal("transport 不是 *http.Transport")
	}
	if tr.Proxy != nil {
		t.Fatal("transport.Proxy 必须为 nil（不读环境代理）")
	}
	if tr.ForceAttemptHTTP2 {
		t.Fatal("ForceAttemptHTTP2 必须为 false")
	}
	if tr.TLSNextProto == nil || len(tr.TLSNextProto) != 0 {
		t.Fatalf("TLSNextProto 必须是非 nil 空 map，当前 len=%d", len(tr.TLSNextProto))
	}
	if !tr.DisableKeepAlives {
		t.Fatal("DisableKeepAlives 必须为 true")
	}
	client := newProbeHTTPClient(time.Second, nil)
	if client.CheckRedirect == nil {
		t.Fatal("CheckRedirect 必须设置")
	}
	if err := client.CheckRedirect(nil, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("CheckRedirect=%v, want ErrUseLastResponse", err)
	}

	f := newFakeLLM(t)
	opt, buf := baseProbeOptions(t, f.srv.URL)
	if code := runProbe(context.Background(), opt); code != exitOK {
		t.Fatalf("exit=%d, want %d: %s", code, exitOK, buf.String())
	}
	if f.count() != 1 {
		t.Fatalf("请求数=%d", f.count())
	}
}

func TestProbeNoIdempotencyHeader(t *testing.T) {
	f := newFakeLLM(t)
	opt, buf := baseProbeOptions(t, f.srv.URL)
	if code := runProbe(context.Background(), opt); code != exitOK {
		t.Fatalf("exit=%d, want %d: %s", code, exitOK, buf.String())
	}
	for name := range f.last(t).Header {
		if strings.Contains(strings.ToLower(name), "idempotency") {
			t.Fatalf("请求携带了幂等头 %q", name)
		}
	}
}

type fakeCounter struct {
	used        int
	reserved    int
	completed   int
	completeErr error
	lastResult  callcounter.Result
	lastResv    *callcounter.Reservation
}

func (f *fakeCounter) Used() (int, error) { return f.used, nil }

func (f *fakeCounter) Reserve(model, provider string) (*callcounter.Reservation, error) {
	f.reserved++
	return &callcounter.Reservation{CallID: "fake-call-1", Seq: uint64(f.reserved), Model: model, Provider: provider, Used: f.used + 1, Limit: defaultTotalLimit}, nil
}

func (f *fakeCounter) Complete(r *callcounter.Reservation, res callcounter.Result) error {
	f.completed++
	f.lastResv = r
	f.lastResult = res
	return f.completeErr
}

func TestProbeCompleteFailureStops(t *testing.T) {
	f := newFakeLLM(t)
	opt, buf := baseProbeOptions(t, f.srv.URL)
	fc := &fakeCounter{completeErr: errors.New("disk full")}
	opt.CounterOpener = func(string, int) (counterAPI, error) { return fc, nil }
	if code := runProbe(context.Background(), opt); code != exitCompleteFailed {
		t.Fatalf("exit=%d, want %d: %s", code, exitCompleteFailed, buf.String())
	}
	if f.count() != 1 {
		t.Fatalf("Complete 失败后仍继续请求，请求数=%d", f.count())
	}
	if fc.reserved != 1 || fc.completed != 1 {
		t.Fatalf("reserved=%d completed=%d", fc.reserved, fc.completed)
	}
}

type exitClient struct{}

func (exitClient) Name() string { return "exit-client" }

func (exitClient) Generate(context.Context, *llm.Request) (*llm.Response, error) {
	os.Exit(3)
	return nil, nil
}

func TestProbeReserveThenExitHelper(t *testing.T) {
	path := os.Getenv("LLMPROBE_HELPER_COUNTER")
	if path == "" {
		t.Skip("仅作为子进程 helper 运行")
	}
	opt := probeOptions{
		Confirm:        true,
		LookupEnv:      func(string) (string, bool) { return "helper-key", true },
		Out:            io.Discard,
		CounterPath:    path,
		Provider:       officialProvider,
		Model:          officialModel,
		BaseURL:        "http://127.0.0.1:1",
		RunLimit:       1,
		TotalLimit:     defaultTotalLimit,
		RunBudgetUSD:   1,
		TotalBudgetUSD: 1,
		Timeout:        time.Second,
		MaxTokens:      defaultMaxTokens,
		Temperature:    defaultTemperature,
		InputCeiling:   defaultInputCeiling,
		ClientFactory: func(string, string, string, string, time.Duration, *tls.Config) llm.Client {
			return exitClient{}
		},
	}
	runProbe(context.Background(), opt)
	t.Fatal("helper 应在 Generate 中退出")
}

func TestProbeReserveSurvivesProcessExit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "calls.jsonl")
	cmd := exec.Command(os.Args[0], "-test.run=^TestProbeReserveThenExitHelper$")
	cmd.Env = append(os.Environ(), "LLMPROBE_HELPER_COUNTER="+path)
	out, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 3 {
		t.Fatalf("helper 退出码不是 3：err=%v out=%s", err, out)
	}
	c, err := callcounter.Open(path, defaultTotalLimit)
	if err != nil {
		t.Fatalf("重新打开计数器：%v", err)
	}
	used, err := c.Used()
	if err != nil {
		t.Fatalf("Used: %v", err)
	}
	if used != 1 {
		t.Fatalf("used=%d, want 1（Reserve 后进程退出应继续占额度）", used)
	}
	entries, err := c.Entries()
	if err != nil {
		t.Fatalf("Entries: %v", err)
	}
	if len(entries) != 1 || entries[0].Kind != callcounter.KindReserved {
		t.Fatalf("entries=%v", entries)
	}
}

func TestProbeCorruptCounterFailsClosed(t *testing.T) {
	t.Run("invalid_jsonl", func(t *testing.T) {
		f := newFakeLLM(t)
		opt, _ := baseProbeOptions(t, f.srv.URL)
		path := filepath.Join(t.TempDir(), "calls.jsonl")
		if err := os.WriteFile(path, []byte("{not json}\n"), 0o600); err != nil {
			t.Fatalf("write: %v", err)
		}
		opt.CounterPath = path
		if code := runProbe(context.Background(), opt); code != exitCounter {
			t.Fatalf("exit=%d, want %d", code, exitCounter)
		}
		if f.count() != 0 {
			t.Fatalf("损坏计数器仍发出 %d 次请求", f.count())
		}
	})

	t.Run("watermark_missing", func(t *testing.T) {
		f := newFakeLLM(t)
		opt, _ := baseProbeOptions(t, f.srv.URL)
		path := filepath.Join(t.TempDir(), "calls.jsonl")
		c, err := callcounter.Open(path, defaultTotalLimit)
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
		if _, err := c.Reserve(officialModel, officialProvider); err != nil {
			t.Fatalf("seed reserve: %v", err)
		}
		if err := os.Remove(path + ".watermark"); err != nil {
			t.Fatalf("remove watermark: %v", err)
		}
		opt.CounterPath = path
		if code := runProbe(context.Background(), opt); code != exitCounter {
			t.Fatalf("exit=%d, want %d", code, exitCounter)
		}
		if f.count() != 0 {
			t.Fatalf("水位缺失仍发出 %d 次请求", f.count())
		}
	})
}

func TestProbeKeyNotLogged(t *testing.T) {
	f := newFakeLLM(t)
	opt, buf := baseProbeOptions(t, f.srv.URL)
	const secret = "super-secret-key-value"
	opt.LookupEnv = func(string) (string, bool) { return secret, true }
	if code := runProbe(context.Background(), opt); code != exitOK {
		t.Fatalf("exit=%d, want %d: %s", code, exitOK, buf.String())
	}
	if strings.Contains(buf.String(), secret) {
		t.Fatalf("输出泄漏了 Key：%s", buf.String())
	}
	if got := f.last(t).Header.Get("Authorization"); got != "Bearer "+secret {
		t.Fatalf("Authorization 未按预期发送：%q", got)
	}
}

func TestProbeNoDatabaseOrRedisImports(t *testing.T) {
	cmd := exec.Command("go", "list", "-deps", "./cmd/llmprobe")
	cmd.Dir = "../.."
	out, err := cmd.Output()
	if err != nil {
		t.Skipf("go list 不可用（需要 Go 工具链与可写缓存）：%v", err)
	}
	forbidden := []string{
		"gorm.io",
		"go-redis",
		"github.com/redis",
		"internal/bootstrap",
		"internal/repository",
		"internal/service",
		"internal/handler",
		"internal/router",
		"internal/rag",
	}
	for _, line := range strings.Split(string(out), "\n") {
		dep := strings.TrimSpace(line)
		for _, bad := range forbidden {
			if strings.Contains(dep, bad) {
				t.Fatalf("探针依赖了禁止的包 %q（匹配 %q）", dep, bad)
			}
		}
	}
}

func TestProbeInputCeilingBeforeSend(t *testing.T) {
	f := newFakeLLM(t)
	opt, buf := baseProbeOptions(t, f.srv.URL)
	opt.Prompts = []probePrompt{{ID: "too_big", Text: strings.Repeat("血", defaultInputCeiling+1)}}
	if code := runProbe(context.Background(), opt); code != exitPreflight {
		t.Fatalf("exit=%d, want %d: %s", code, exitPreflight, buf.String())
	}
	if f.count() != 0 {
		t.Fatalf("输入超限却发出了 %d 次请求", f.count())
	}
	if !strings.Contains(buf.String(), "300") {
		t.Fatalf("提示里应包含上限：%s", buf.String())
	}
}

func TestProbeInputUpperBoundExactlyAtCeilingPasses(t *testing.T) {
	f := newFakeLLM(t)
	opt, buf := baseProbeOptions(t, f.srv.URL)
	// 68 个汉字 = 204 字节；64 + 204 + 32 = 300，恰好等于上限，必须放行。
	text := strings.Repeat("血", 68)
	opt.Prompts = []probePrompt{{ID: "exact_300", Text: text}}
	if got := inputTokenUpperBound(probeMessages(opt.Prompts[0])); got != 300 {
		t.Fatalf("上界=%d, want 300", got)
	}
	if code := runProbe(context.Background(), opt); code != exitOK {
		t.Fatalf("exit=%d, want %d: %s", code, exitOK, buf.String())
	}
	if f.count() != 1 {
		t.Fatalf("请求数=%d, want 1", f.count())
	}
	var body struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(f.last(t).Body, &body); err != nil {
		t.Fatalf("解析请求体：%v", err)
	}
	if len(body.Messages) != 1 || body.Messages[0].Role != "user" || body.Messages[0].Content != text {
		t.Fatalf("发送内容被改动：%+v", body.Messages)
	}
}

func TestProbeInputUpperBoundOverCeilingFailsClosed(t *testing.T) {
	f := newFakeLLM(t)
	opt, buf := baseProbeOptions(t, f.srv.URL)
	// 205 字节 → 64 + 205 + 32 = 301，超出上限 1。
	opt.Prompts = []probePrompt{{ID: "over_301", Text: strings.Repeat("血", 68) + "a"}}
	if got := inputTokenUpperBound(probeMessages(opt.Prompts[0])); got != 301 {
		t.Fatalf("上界=%d, want 301", got)
	}
	if code := runProbe(context.Background(), opt); code != exitPreflight {
		t.Fatalf("exit=%d, want %d: %s", code, exitPreflight, buf.String())
	}
	if f.count() != 0 {
		t.Fatalf("超限却发出了 %d 次请求", f.count())
	}
	out := buf.String()
	if !strings.Contains(out, "输入上界") || !strings.Contains(out, "301") || !strings.Contains(out, "300") {
		t.Fatalf("提示应包含上界与上限：%s", out)
	}
	if _, err := os.Stat(opt.CounterPath); !os.IsNotExist(err) {
		t.Fatalf("超限时不应打开/创建计数器文件：err=%v", err)
	}

	// 用 fakeCounter 直接证明 Reserve 未被调用、已用额度不变。
	fc := &fakeCounter{used: 7}
	opt2, _ := baseProbeOptions(t, f.srv.URL)
	opt2.CounterOpener = func(string, int) (counterAPI, error) { return fc, nil }
	opt2.Prompts = opt.Prompts
	if code := runProbe(context.Background(), opt2); code != exitPreflight {
		t.Fatalf("fakeCounter exit=%d, want %d", code, exitPreflight)
	}
	if fc.reserved != 0 {
		t.Fatalf("超限时 Reserve 被调用 %d 次", fc.reserved)
	}
	if fc.used != 7 {
		t.Fatalf("已用额度被改变：%d", fc.used)
	}
	if got := defaultTotalLimit - fc.used; got != 193 {
		t.Fatalf("剩余额度=%d, want 193", got)
	}
}

func TestInputTokenUpperBoundCountsUTF8BytesNotRunes(t *testing.T) {
	cases := []struct {
		name      string
		text      string
		wantBytes int
		wantBound int64
	}{
		{"chinese", "高血压", 9, 105},
		{"u081f", "\u081f", 3, 99},
		{"emoji", "😀", 4, 100},
		{"mixed_ascii_cjk_emoji", "a血😀", 8, 104},
		{"empty", "", 0, 96},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := len([]byte(tc.text)); got != tc.wantBytes {
				t.Fatalf("字节数=%d, want %d", got, tc.wantBytes)
			}
			got := inputTokenUpperBound([]llm.Message{{Role: llm.RoleUser, Content: tc.text}})
			if got != tc.wantBound {
				t.Fatalf("上界=%d, want %d", got, tc.wantBound)
			}
			if runes := int64(utf8.RuneCountInString(tc.text)); runes > got {
				t.Fatalf("字符数 %d 不应超过上界 %d", runes, got)
			}
		})
	}

	// 300 个 U+081F = 900 字节；旧字符数算法恰好 300 会放行，新上界 996 必须拒绝。
	many := strings.Repeat("\u081f", 300)
	if got := inputTokenUpperBound([]llm.Message{{Role: llm.RoleUser, Content: many}}); got != 996 {
		t.Fatalf("300 个 U+081F 上界=%d, want 996", got)
	}
	if utf8.RuneCountInString(many) != 300 {
		t.Fatalf("构造错误：字符数=%d", utf8.RuneCountInString(many))
	}
}

func TestInputTokenUpperBoundCountsEveryMessage(t *testing.T) {
	system := "你是严谨的医学知识助手。"
	user := "高血压患者每天吃盐多少合适？"
	messages := []llm.Message{
		{Role: llm.RoleSystem, Content: system},
		{Role: llm.RoleUser, Content: user},
	}
	want := int64(64 + len(system) + 32 + len(user) + 32)
	if got := inputTokenUpperBound(messages); got != want {
		t.Fatalf("多消息上界=%d, want %d", got, want)
	}
	if got := inputTokenUpperBound(messages); got == inputTokenUpperBound(messages[1:]) {
		t.Fatalf("上界只统计了最后一条消息")
	}
}

func TestProbeInputUpperBoundIncludesSystemMessage(t *testing.T) {
	f := newFakeLLM(t)
	opt, buf := baseProbeOptions(t, f.srv.URL)
	// 用户消息单独是 300；再加 1 字节 system 后上界 333，必须拒绝。
	opt.Prompts = []probePrompt{{ID: "sys_over", System: "a", Text: strings.Repeat("血", 68)}}
	if code := runProbe(context.Background(), opt); code != exitPreflight {
		t.Fatalf("exit=%d, want %d: %s", code, exitPreflight, buf.String())
	}
	if f.count() != 0 {
		t.Fatalf("system 消息未纳入上界，发出了 %d 次请求", f.count())
	}
	if !strings.Contains(buf.String(), "333") {
		t.Fatalf("提示应包含累计上界 333：%s", buf.String())
	}
}

func TestProbeRejectsInvalidUTF8BeforeSend(t *testing.T) {
	f := newFakeLLM(t)
	opt, buf := baseProbeOptions(t, f.srv.URL)
	opt.Prompts = []probePrompt{{ID: "bad_utf8", Text: string([]byte{0xff, 0xfe})}}
	if code := runProbe(context.Background(), opt); code != exitPreflight {
		t.Fatalf("exit=%d, want %d: %s", code, exitPreflight, buf.String())
	}
	if f.count() != 0 {
		t.Fatalf("非法 UTF-8 却发出了 %d 次请求", f.count())
	}
	if !strings.Contains(buf.String(), "UTF-8") {
		t.Fatalf("提示应说明 UTF-8 非法：%s", buf.String())
	}
	if _, err := os.Stat(opt.CounterPath); !os.IsNotExist(err) {
		t.Fatalf("非法 UTF-8 时不应打开/创建计数器：err=%v", err)
	}
}

func TestProbeBudgetInsufficientBeforeSend(t *testing.T) {
	t.Run("run_budget", func(t *testing.T) {
		f := newFakeLLM(t)
		opt, buf := baseProbeOptions(t, f.srv.URL)
		opt.RunBudgetUSD = 0.001
		if code := runProbe(context.Background(), opt); code != exitBudget {
			t.Fatalf("exit=%d, want %d: %s", code, exitBudget, buf.String())
		}
		if f.count() != 0 {
			t.Fatalf("预算不足却发出了 %d 次请求", f.count())
		}
	})

	t.Run("total_budget", func(t *testing.T) {
		f := newFakeLLM(t)
		opt, buf := baseProbeOptions(t, f.srv.URL)
		path := filepath.Join(t.TempDir(), "calls.jsonl")
		c, err := callcounter.Open(path, defaultTotalLimit)
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
		if _, err := c.Reserve(officialModel, officialProvider); err != nil {
			t.Fatalf("seed reserve: %v", err)
		}
		opt.CounterPath = path
		opt.RunBudgetUSD = 1
		opt.TotalBudgetUSD = 0.0016
		if code := runProbe(context.Background(), opt); code != exitBudget {
			t.Fatalf("exit=%d, want %d: %s", code, exitBudget, buf.String())
		}
		if f.count() != 0 {
			t.Fatalf("累计预算不足却发出了 %d 次请求", f.count())
		}
	})
}

// errorClient 是注入 Generate 错误的测试客户端，先消耗一段真实时间再返回错误，
// 用于验证「调用失败路径也按实际执行时间记录延迟」。
type errorClient struct {
	delay time.Duration
	err   error
}

func (errorClient) Name() string { return "error-client" }

func (c errorClient) Generate(ctx context.Context, _ *llm.Request) (*llm.Response, error) {
	select {
	case <-time.After(c.delay):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if c.err != nil {
		return nil, c.err
	}
	return nil, errors.New("synthetic generate error")
}

// TestProbeStdoutLatencyMatchesCounter 验证 stdout 报告和计数器 result 使用同一个
// 延迟值：成功、HTTP 4xx/5xx、超时、Generate 错误都必须一致，且不能是 0。
// 修复前的实现 stdout latencyMs 恒为 0；若 stdout 与 counter 各自独立测量时间，
// 该测试也会因两个值的差异而不稳定。
func TestProbeStdoutLatencyMatchesCounter(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		delay   time.Duration
		timeout time.Duration
		genErr  bool
	}{
		{name: "success", delay: 20 * time.Millisecond},
		{name: "http_401", status: http.StatusUnauthorized, delay: 20 * time.Millisecond},
		{name: "http_429", status: http.StatusTooManyRequests, delay: 20 * time.Millisecond},
		{name: "http_500", status: http.StatusInternalServerError, delay: 20 * time.Millisecond},
		{name: "timeout", delay: 500 * time.Millisecond, timeout: 100 * time.Millisecond},
		{name: "generate_error", genErr: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeLLM(t)
			opt, buf := baseProbeOptions(t, f.srv.URL)
			f.delay = c.delay
			if c.status != 0 {
				f.status = c.status
			}
			if c.timeout > 0 {
				opt.Timeout = c.timeout
			}
			fc := &fakeCounter{}
			opt.CounterOpener = func(string, int) (counterAPI, error) { return fc, nil }
			if c.genErr {
				opt.ClientFactory = func(string, string, string, string, time.Duration, *tls.Config) llm.Client {
					return errorClient{delay: 20 * time.Millisecond}
				}
			}

			code := runProbe(context.Background(), opt)
			wantCode := exitOK
			if c.genErr || c.status != 0 || c.timeout > 0 {
				wantCode = exitCallFailed
			}
			if code != wantCode {
				t.Fatalf("exit=%d, want %d: %s", code, wantCode, buf.String())
			}
			if fc.completed != 1 {
				t.Fatalf("completed=%d, want 1", fc.completed)
			}

			calls, _ := readReports(t, buf)
			if len(calls) != 1 {
				t.Fatalf("call 报告条数=%d, want 1: %s", len(calls), buf.String())
			}
			raw, ok := calls[0]["latencyMs"]
			if !ok {
				t.Fatalf("stdout 报告缺少 latencyMs 字段: %v", calls[0])
			}
			stdoutLatency, ok := raw.(float64)
			if !ok {
				t.Fatalf("latencyMs 不是数字: %T %v", raw, raw)
			}
			if stdoutLatency <= 0 {
				t.Fatalf("stdout latencyMs=%v, want > 0", stdoutLatency)
			}
			if fc.lastResult.LatencyMS <= 0 {
				t.Fatalf("counter result latencyMs=%d, want > 0", fc.lastResult.LatencyMS)
			}
			if int64(stdoutLatency) != fc.lastResult.LatencyMS {
				t.Fatalf("stdout latencyMs=%v 与 counter latencyMs=%d 不一致", stdoutLatency, fc.lastResult.LatencyMS)
			}
			if fc.lastResv == nil || calls[0]["callId"] != fc.lastResv.CallID {
				t.Fatalf("stdout callId=%v 与 reservation callId=%v 不一致", calls[0]["callId"], fc.lastResv)
			}
		})
	}
}
