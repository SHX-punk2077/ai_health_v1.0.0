package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"ai_health/internal/ai/callcounter"
	"ai_health/internal/ai/llm"
	"ai_health/internal/config"
	"ai_health/internal/pkg/errcode"
)

// genFakeClient 是 generate 层测试的最小 llm.Client，只记录请求、不访问网络/DB。
type genFakeClient struct {
	fn    func(*llm.Request) (*llm.Response, error)
	calls int
	reqs  []*llm.Request
}

func (f *genFakeClient) Name() string { return "fake-generate" }

func (f *genFakeClient) Generate(_ context.Context, req *llm.Request) (*llm.Response, error) {
	f.calls++
	f.reqs = append(f.reqs, req)
	return f.fn(req)
}

func newGenerateTestService(client llm.Client) *AIService {
	return &AIService{
		client: client,
		cfg: &config.Config{AI: config.AIConfig{
			Model:       "deepseek-flash",
			Temperature: 0.3,
			MaxTokens:   512,
			Timeout:     2 * time.Second,
			MaxRetries:  0,
		}},
	}
}

// TestAIServiceGenerateDisabledThinking 覆盖 ST-3：
// 生产 generate 经构造器发出的请求必须显式 Thinking disabled，且正常解析。
func TestAIServiceGenerateDisabledThinking(t *testing.T) {
	fake := &genFakeClient{fn: func(*llm.Request) (*llm.Response, error) {
		return &llm.Response{Content: `{"answer":"ok","citations":[]}`}, nil
	}}
	svc := newGenerateTestService(fake)

	resp, parsed, err := svc.generate(trustedCtx(), []llm.Message{{Role: llm.RoleUser, Content: "你好"}})
	if err != nil {
		t.Fatalf("generate 失败: %v", err)
	}
	if resp == nil || parsed == nil || parsed.Answer != "ok" {
		t.Fatalf("解析结果异常: resp=%+v parsed=%+v", resp, parsed)
	}
	if fake.calls != 1 {
		t.Fatalf("Generate 次数=%d, want 1", fake.calls)
	}
	if len(fake.reqs) != 1 {
		t.Fatalf("捕获请求数=%d, want 1", len(fake.reqs))
	}
	req := fake.reqs[0]
	if req.Thinking == nil || req.Thinking.Type != llm.ThinkingDisabled {
		t.Fatalf("生产请求 Thinking 必须是 disabled，实际 %+v", req.Thinking)
	}
	if req.Model != "deepseek-flash" || req.JSONMode != true {
		t.Fatalf("请求字段异常: model=%q jsonMode=%v", req.Model, req.JSONMode)
	}
}

// TestAIServiceGenerateDegradeKeepsDisabled 覆盖 ST-4：
// 400 触发 JSONMode 降级后，第二次请求仍必须 Thinking disabled，且 JSONMode=false。
func TestAIServiceGenerateDegradeKeepsDisabled(t *testing.T) {
	attempt := 0
	fake := &genFakeClient{fn: func(req *llm.Request) (*llm.Response, error) {
		attempt++
		if attempt == 1 {
			return nil, &llm.Error{Kind: llm.KindBadResponse, StatusCode: 400}
		}
		return &llm.Response{Content: `{"answer":"degraded-ok","citations":[]}`}, nil
	}}
	svc := newGenerateTestService(fake)

	_, parsed, err := svc.generate(trustedCtx(), []llm.Message{{Role: llm.RoleUser, Content: "你好"}})
	if err != nil {
		t.Fatalf("降级路径 generate 失败: %v", err)
	}
	if parsed == nil || parsed.Answer != "degraded-ok" {
		t.Fatalf("降级后解析异常: %+v", parsed)
	}
	if fake.calls != 2 {
		t.Fatalf("Generate 次数=%d, want 2（首次 400 + 降级一次）", fake.calls)
	}
	if len(fake.reqs) != 2 {
		t.Fatalf("捕获请求数=%d, want 2", len(fake.reqs))
	}
	for i, req := range fake.reqs {
		if req.Thinking == nil || req.Thinking.Type != llm.ThinkingDisabled {
			t.Fatalf("第 %d 次请求 Thinking 必须是 disabled，实际 %+v", i+1, req.Thinking)
		}
	}
	if !fake.reqs[0].JSONMode {
		t.Fatal("首次请求 JSONMode 应为 true")
	}
	if fake.reqs[1].JSONMode {
		t.Fatal("降级后第二次请求 JSONMode 应为 false")
	}
}

// ---------- S3-F-001：generate → GuardedClient 生产接入测试 ----------

// genFakeCounter 是 generate 层的内存账本，记录 Reserve/Complete 与关联元数据。
type genFakeCounter struct {
	reserveErr    error
	reserveErrAt  int
	completeErr   error
	metas         []callcounter.Meta
	results       []callcounter.Result
	reserveCalls  int
	completeCalls int
	seq           int
}

func (c *genFakeCounter) ReserveWithMeta(model, provider string, meta callcounter.Meta) (*callcounter.Reservation, error) {
	c.reserveCalls++
	if c.reserveErr != nil && (c.reserveErrAt == 0 || c.reserveCalls == c.reserveErrAt) {
		return nil, c.reserveErr
	}
	c.seq++
	c.metas = append(c.metas, meta)
	return &callcounter.Reservation{
		CallID:            "call-" + string(rune('0'+c.seq)),
		Seq:               uint64(c.seq),
		Model:             model,
		Provider:          provider,
		BusinessRequestID: meta.BusinessRequestID,
		AttemptKind:       meta.AttemptKind,
	}, nil
}

func (c *genFakeCounter) Complete(_ *callcounter.Reservation, res callcounter.Result) error {
	c.completeCalls++
	if c.completeErr != nil {
		return c.completeErr
	}
	c.results = append(c.results, res)
	return nil
}

func newGuardedGenerateService(t *testing.T, fake *genFakeClient, counter *genFakeCounter, maxRetries int) *AIService {
	t.Helper()
	guarded, err := llm.NewGuardedClient(fake, counter, "deepseek")
	if err != nil {
		t.Fatalf("NewGuardedClient: %v", err)
	}
	svc := newGenerateTestService(guarded)
	svc.cfg.AI.MaxRetries = maxRetries
	return svc
}

func generateMessages() []llm.Message {
	return []llm.Message{{Role: llm.RoleUser, Content: "你好"}}
}

func okGenerateResponse(answer string) *llm.Response {
	return &llm.Response{Content: `{"answer":"` + answer + `","citations":[]}`, Model: "deepseek-flash"}
}

// ST-11 正常生成经过 GuardedClient：恰好一次 Reserve/Complete，attemptKind=initial。
func TestGenerateST11ThroughGuardedClient(t *testing.T) {
	fake := &genFakeClient{fn: func(*llm.Request) (*llm.Response, error) {
		return okGenerateResponse("ok"), nil
	}}
	counter := &genFakeCounter{}
	svc := newGuardedGenerateService(t, fake, counter, 0)

	ctx := llm.WithUserID(llm.WithBusinessRequestID(context.Background(), "br-st11"), testGenerateUID)
	_, parsed, err := svc.generate(ctx, generateMessages())
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if parsed == nil || parsed.Answer != "ok" {
		t.Fatalf("解析异常: %+v", parsed)
	}
	if fake.calls != 1 {
		t.Fatalf("Provider 调用=%d, want 1", fake.calls)
	}
	if counter.reserveCalls != 1 || counter.completeCalls != 1 {
		t.Fatalf("Reserve/Complete=%d/%d, want 1/1", counter.reserveCalls, counter.completeCalls)
	}
	if counter.metas[0].BusinessRequestID != "br-st11" || counter.metas[0].AttemptKind != "initial" {
		t.Fatalf("关联元数据异常: %+v", counter.metas[0])
	}
	if counter.results[0].Status != callcounter.StatusSuccess {
		t.Fatalf("记账状态=%q, want success", counter.results[0].Status)
	}
}

// ST-12 JSON fallback 的第二次调用也必须经过 GuardedClient（两次独立预登记）。
func TestGenerateST12JSONFallbackGuarded(t *testing.T) {
	attempt := 0
	fake := &genFakeClient{fn: func(*llm.Request) (*llm.Response, error) {
		attempt++
		if attempt == 1 {
			return nil, &llm.Error{Kind: llm.KindBadResponse, StatusCode: 400}
		}
		return okGenerateResponse("degraded-ok"), nil
	}}
	counter := &genFakeCounter{}
	svc := newGuardedGenerateService(t, fake, counter, 0)

	_, parsed, err := svc.generate(trustedCtx(), generateMessages())
	if err != nil {
		t.Fatalf("降级 generate: %v", err)
	}
	if parsed == nil || parsed.Answer != "degraded-ok" {
		t.Fatalf("降级解析异常: %+v", parsed)
	}
	if fake.calls != 2 || counter.reserveCalls != 2 || counter.completeCalls != 2 {
		t.Fatalf("调用/预登记/记账=%d/%d/%d, want 2/2/2", fake.calls, counter.reserveCalls, counter.completeCalls)
	}
	if got := attemptKinds(counter); got != "initial,json_fallback" {
		t.Fatalf("attemptKind 序列=%q, want initial,json_fallback", got)
	}
	if !fake.reqs[0].JSONMode || fake.reqs[1].JSONMode {
		t.Fatal("JSON fallback 请求标志异常")
	}
}

// ST-13 Repair 的额外调用也必须经过 GuardedClient。
func TestGenerateST13RepairGuarded(t *testing.T) {
	attempt := 0
	fake := &genFakeClient{fn: func(*llm.Request) (*llm.Response, error) {
		attempt++
		if attempt == 1 {
			return &llm.Response{Content: "这不是 JSON"}, nil
		}
		return okGenerateResponse("repaired-ok"), nil
	}}
	counter := &genFakeCounter{}
	svc := newGuardedGenerateService(t, fake, counter, 1)

	_, parsed, err := svc.generate(trustedCtx(), generateMessages())
	if err != nil {
		t.Fatalf("repair generate: %v", err)
	}
	if parsed == nil || parsed.Answer != "repaired-ok" {
		t.Fatalf("repair 解析异常: %+v", parsed)
	}
	if fake.calls != 2 || counter.reserveCalls != 2 {
		t.Fatalf("调用/预登记=%d/%d, want 2/2", fake.calls, counter.reserveCalls)
	}
	if got := attemptKinds(counter); got != "initial,repair" {
		t.Fatalf("attemptKind 序列=%q, want initial,repair", got)
	}
}

// ST-14 Reserve 被拒 → 不触发任何模型调用。
func TestGenerateST14ReserveDeniedNoProviderCall(t *testing.T) {
	fake := &genFakeClient{fn: func(*llm.Request) (*llm.Response, error) {
		return okGenerateResponse("should-not-happen"), nil
	}}
	counter := &genFakeCounter{reserveErr: callcounter.ErrQuotaExceeded}
	svc := newGuardedGenerateService(t, fake, counter, 1)

	_, _, err := svc.generate(trustedCtx(), generateMessages())
	if err == nil {
		t.Fatal("Reserve 被拒必须返回错误")
	}
	if fake.calls != 0 {
		t.Fatalf("Provider 调用=%d, want 0", fake.calls)
	}
	if got := llm.KindOf(err); got != llm.KindQuota {
		t.Fatalf("错误分类=%q, want quota", got)
	}
	if !errors.Is(err, callcounter.ErrQuotaExceeded) {
		t.Fatal("必须保留额度不足的原始原因")
	}
}

func TestGenerateQuotaDuringJSONFallbackStopsFurtherCalls(t *testing.T) {
	fake := &genFakeClient{fn: func(*llm.Request) (*llm.Response, error) {
		return nil, &llm.Error{Kind: llm.KindBadResponse, StatusCode: 400}
	}}
	counter := &genFakeCounter{reserveErrAt: 2, reserveErr: &callcounter.QuotaError{Dim: callcounter.DimSystemDaily, Used: 200, Limit: 200}}
	svc := newGuardedGenerateService(t, fake, counter, 2)
	_, _, err := svc.generate(trustedCtx(), generateMessages())
	if llm.KindOf(err) != llm.KindQuota || llm.IsRetryable(err) {
		t.Fatalf("quota kind/retryable = %q/%v", llm.KindOf(err), llm.IsRetryable(err))
	}
	if fake.calls != 1 || counter.reserveCalls != 2 {
		t.Fatalf("Provider/reserve calls=%d/%d, want 1/2", fake.calls, counter.reserveCalls)
	}
}

func TestGenerateQuotaDuringRepairStopsFurtherCalls(t *testing.T) {
	attempt := 0
	fake := &genFakeClient{fn: func(*llm.Request) (*llm.Response, error) {
		attempt++
		if attempt == 1 {
			return &llm.Response{Content: "not json"}, nil
		}
		return okGenerateResponse("unexpected"), nil
	}}
	counter := &genFakeCounter{reserveErrAt: 2, reserveErr: &callcounter.QuotaError{Dim: callcounter.DimLifetime, Used: 200, Limit: 200}}
	svc := newGuardedGenerateService(t, fake, counter, 2)
	_, _, err := svc.generate(trustedCtx(), generateMessages())
	if llm.KindOf(err) != llm.KindQuota || llm.IsRetryable(err) {
		t.Fatalf("quota kind/retryable = %q/%v", llm.KindOf(err), llm.IsRetryable(err))
	}
	if fake.calls != 1 || counter.reserveCalls != 2 {
		t.Fatalf("Provider/reserve calls=%d/%d, want 1/2", fake.calls, counter.reserveCalls)
	}
}

// ST-15 Complete 失败 → 请求失败，且即使还有重试预算也不再调用模型。
func TestGenerateST15CompleteFailureStopsCalls(t *testing.T) {
	fake := &genFakeClient{fn: func(*llm.Request) (*llm.Response, error) {
		return okGenerateResponse("ok"), nil
	}}
	counter := &genFakeCounter{completeErr: errors.New("记账磁盘失败")}
	svc := newGuardedGenerateService(t, fake, counter, 1)

	_, _, err := svc.generate(trustedCtx(), generateMessages())
	if err == nil {
		t.Fatal("Complete 失败必须使请求失败")
	}
	if got := llm.KindOf(err); got != llm.KindAccounting {
		t.Fatalf("错误分类=%q, want accounting", got)
	}
	if fake.calls != 1 {
		t.Fatalf("Provider 调用=%d, want 1（不得重试）", fake.calls)
	}
}

// ST-15b Provider 返回可重试错误时 Complete 失败 → 不允许进入下一次重试。
func TestGenerateST15bCompleteFailureBlocksRetry(t *testing.T) {
	fake := &genFakeClient{fn: func(*llm.Request) (*llm.Response, error) {
		return nil, &llm.Error{Kind: llm.KindUpstream, StatusCode: 500}
	}}
	counter := &genFakeCounter{completeErr: errors.New("记账不可用")}
	svc := newGuardedGenerateService(t, fake, counter, 2)

	_, _, err := svc.generate(trustedCtx(), generateMessages())
	if err == nil {
		t.Fatal("Complete 失败必须返回错误")
	}
	if got := llm.KindOf(err); got != llm.KindAccounting {
		t.Fatalf("错误分类=%q, want accounting（记账失败优先于上游可重试错误）", got)
	}
	if fake.calls != 1 {
		t.Fatalf("Provider 调用=%d, want 1（Complete 失败后不得继续重试）", fake.calls)
	}
}

// ST-16 Mock Provider 经 GuardedClient 仍可完全离线运行。
func TestGenerateST16MockProviderOffline(t *testing.T) {
	counter := &genFakeCounter{}
	guarded, err := llm.NewGuardedClient(llm.NewMock(), counter, "mock")
	if err != nil {
		t.Fatal(err)
	}
	svc := newGenerateTestService(guarded)
	msgs := []llm.Message{{Role: llm.RoleUser, Content: "[知识片段 K1] chunk_id=1 document_id=1\n内容：测试知识"}}

	_, parsed, err := svc.generate(trustedCtx(), msgs)
	if err != nil {
		t.Fatalf("mock generate: %v", err)
	}
	if parsed == nil || parsed.Answer == "" {
		t.Fatalf("mock 解析异常: %+v", parsed)
	}
	if len(parsed.Citations) != 1 || uint64(parsed.Citations[0].ChunkID) != 1 {
		t.Fatalf("mock 引用异常: %+v", parsed.Citations)
	}
	if counter.completeCalls != 1 || counter.results[0].Status != callcounter.StatusSuccess {
		t.Fatalf("mock 记账异常: calls=%d results=%+v", counter.completeCalls, counter.results)
	}
}

const testGenerateUID uint64 = 7

// trustedCtx 模拟 AIService.Chat 注入可信 UID（生产值来自 JWT 身份）。
func trustedCtx() context.Context { return llm.WithUserID(context.Background(), testGenerateUID) }

func attemptKinds(c *genFakeCounter) string {
	out := ""
	for i, m := range c.metas {
		if i > 0 {
			out += ","
		}
		out += m.AttemptKind
	}
	return out
}

// ---------- S3-F-002-F001-1-R1：P5 运行时 Generate 上限与可信 UID ----------

// P5：max_retries 超出 0~2 时必须在发起任何调用前拒绝（不得静默夹取）。
func TestGenerateRejectsInvalidMaxRetries(t *testing.T) {
	for _, maxRetries := range []int{-1, 3, 4, 100} {
		fake := &genFakeClient{fn: func(*llm.Request) (*llm.Response, error) {
			return okGenerateResponse("ok"), nil
		}}
		counter := &genFakeCounter{}
		svc := newGuardedGenerateService(t, fake, counter, maxRetries)

		_, _, err := svc.generate(trustedCtx(), generateMessages())
		if err == nil {
			t.Fatalf("maxRetries=%d 必须被拒绝", maxRetries)
		}
		if got := llm.KindOf(err); got != llm.KindNotConfigured {
			t.Fatalf("maxRetries=%d 错误分类=%q, want %q", maxRetries, got, llm.KindNotConfigured)
		}
		if fake.calls != 0 || counter.reserveCalls != 0 {
			t.Fatalf("maxRetries=%d 时 Provider=%d Reserve=%d, want 0/0", maxRetries, fake.calls, counter.reserveCalls)
		}
	}
}

// P5：0/1/2 边界下实际 Generate 次数必须恰为 maxRetries+2（首次 400 + JSON 降级 + 重试）。
func TestGenerateRespectsMaxGenerateBudget(t *testing.T) {
	cases := []struct{ maxRetries, wantCalls int }{
		{0, 2},
		{1, 3},
		{2, 4},
	}
	for _, tc := range cases {
		attempt := 0
		fake := &genFakeClient{fn: func(*llm.Request) (*llm.Response, error) {
			attempt++
			if attempt == 1 {
				return nil, &llm.Error{Kind: llm.KindBadResponse, StatusCode: 400}
			}
			return nil, &llm.Error{Kind: llm.KindUpstream, StatusCode: 500}
		}}
		counter := &genFakeCounter{}
		svc := newGuardedGenerateService(t, fake, counter, tc.maxRetries)

		if _, _, err := svc.generate(trustedCtx(), generateMessages()); err == nil {
			t.Fatalf("maxRetries=%d 时应当失败", tc.maxRetries)
		}
		if fake.calls != tc.wantCalls {
			t.Fatalf("maxRetries=%d 调用=%d, want %d", tc.maxRetries, fake.calls, tc.wantCalls)
		}
		if fake.calls > tc.maxRetries+config.MaxGenerateOverhead {
			t.Fatalf("maxRetries=%d 调用=%d 超过上限 %d", tc.maxRetries, fake.calls, tc.maxRetries+config.MaxGenerateOverhead)
		}
	}
}

// 缺少可信 UID 时 generate 必须 fail-closed：不 Reserve、不调用 Provider。
func TestGenerateFailsClosedWithoutTrustedUID(t *testing.T) {
	fake := &genFakeClient{fn: func(*llm.Request) (*llm.Response, error) {
		return okGenerateResponse("should-not-happen"), nil
	}}
	counter := &genFakeCounter{}
	svc := newGuardedGenerateService(t, fake, counter, 1)

	_, _, err := svc.generate(context.Background(), generateMessages())
	if err == nil {
		t.Fatal("uid=0 必须返回错误")
	}
	if got := llm.KindOf(err); got != llm.KindAccounting {
		t.Fatalf("错误分类=%q, want %q", got, llm.KindAccounting)
	}
	if fake.calls != 0 || counter.reserveCalls != 0 {
		t.Fatalf("Provider=%d Reserve=%d, want 0/0", fake.calls, counter.reserveCalls)
	}
}

// 可信 UID 必须原样进入 Meta.UserID（L2 归属）。
func TestGeneratePassesTrustedUIDToMeta(t *testing.T) {
	fake := &genFakeClient{fn: func(*llm.Request) (*llm.Response, error) {
		return okGenerateResponse("ok"), nil
	}}
	counter := &genFakeCounter{}
	svc := newGuardedGenerateService(t, fake, counter, 0)

	const uid uint64 = 4242
	if _, _, err := svc.generate(llm.WithUserID(context.Background(), uid), generateMessages()); err != nil {
		t.Fatal(err)
	}
	if len(counter.metas) != 1 || counter.metas[0].UserID != uid {
		t.Fatalf("meta.UserID 透传异常: %+v", counter.metas)
	}
}

// trustedLLMContext 必须用认证链 uid 覆盖调用方自行注入的 uid，并保留业务请求 ID。
func TestTrustedLLMContextOverridesInjectedUserID(t *testing.T) {
	spoofed := llm.WithUserID(llm.WithBusinessRequestID(context.Background(), "br-keep"), 999)
	ctx := trustedLLMContext(spoofed, testGenerateUID)
	if got := llm.UserID(ctx); got != testGenerateUID {
		t.Fatalf("uid=%d, want %d（必须覆盖伪造值）", got, testGenerateUID)
	}
	if got := llm.BusinessRequestID(ctx); got != "br-keep" {
		t.Fatalf("已有 businessRequestId 不应被改写: %q", got)
	}
	if !strings.HasPrefix(llm.BusinessRequestID(trustedLLMContext(context.Background(), 1)), "br-") {
		t.Fatal("缺少 businessRequestId 时应补默认值")
	}
}

// TestMapLLMError_QuotaIsPublic429（P2-10-R5-E，S3-F-002 冻结契约）：
// 额度超限必须映射为公开的 errcode 60007 / HTTP 429，同时保留 KindQuota 与底层 QuotaError 链，
// 便于上层按类别判断；文案不得泄露预算内部路径或敏感配置。
func TestMapLLMError_QuotaIsPublic429(t *testing.T) {
	quotaCause := &callcounter.QuotaError{Dim: callcounter.DimLifetime, Used: callcounter.DefaultLifetimeLimit, Limit: callcounter.DefaultLifetimeLimit}
	quotaErr := &llm.Error{Kind: llm.KindQuota, Message: "调用额度已用尽", Err: quotaCause}

	mapped := mapLLMError(quotaErr)
	var publicErr *errcode.Error
	if !errors.As(mapped, &publicErr) {
		t.Fatalf("quota must map to a public errcode, got %T: %v", mapped, mapped)
	}
	if publicErr.Code != 60007 || publicErr.Code != errcode.ErrAIQuotaExceeded.Code || publicErr.Msg != errcode.ErrAIQuotaExceeded.Msg {
		t.Fatalf("quota code=%d msg=%q, want 60007 %q", publicErr.Code, publicErr.Msg, errcode.ErrAIQuotaExceeded.Msg)
	}
	if publicErr.HTTPStatus != http.StatusTooManyRequests {
		t.Fatalf("quota HTTPStatus=%d, want 429", publicErr.HTTPStatus)
	}
	if got := llm.KindOf(mapped); got != llm.KindQuota {
		t.Fatalf("mapped kind=%q, want %q (Unwrap chain must keep *llm.Error)", got, llm.KindQuota)
	}
	var gotQuota *callcounter.QuotaError
	if !errors.As(mapped, &gotQuota) || gotQuota.Dim != callcounter.DimLifetime {
		t.Fatalf("mapped error chain lost QuotaError: %v", mapped)
	}
	if llm.IsRetryable(mapped) {
		t.Fatal("quota error must not be retryable")
	}
	for _, forbidden := range []string{"/app/", "epoch", "anchor", "ledger", "api_key", "secret"} {
		if strings.Contains(publicErr.Msg, forbidden) || strings.Contains(publicErr.Error(), forbidden) {
			t.Fatalf("quota error leaks internal detail %q: %v", forbidden, publicErr)
		}
	}

	// 预算内部故障（记账失败/账本损坏）绝不能伪装成额度超限。
	for _, kind := range []llm.Kind{llm.KindUpstream, llm.KindAccounting} {
		got := mapLLMError(&llm.Error{Kind: kind, Message: "representative error"})
		if !errors.Is(got, errcode.ErrAIUnavailable) {
			t.Errorf("kind %q mapping changed: got %T %v, want ErrAIUnavailable", kind, got, got)
		}
	}
}
