package llm_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai_health/internal/ai/callcounter"
	"ai_health/internal/ai/llm"
)

func intp(v int) *int { return &v }

// testUID 是测试用可信用户 ID；生产链路由 AIService.Chat 从 JWT 身份注入。
const testUID uint64 = 7

func opCtx() context.Context { return llm.WithUserID(context.Background(), testUID) }

// fakeCounter 是内存版账本，按顺序记录 Reserve/Complete，便于断言调用次序。
type fakeCounter struct {
	reserveErr    error
	completeErr   error
	metas         []callcounter.Meta
	results       []callcounter.Result
	reservations  []*callcounter.Reservation
	order         []string
	reserveCalls  int
	completeCalls int
	seq           int
}

func (f *fakeCounter) ReserveWithMeta(model, provider string, meta callcounter.Meta) (*callcounter.Reservation, error) {
	f.order = append(f.order, "reserve")
	f.reserveCalls++
	if f.reserveErr != nil {
		return nil, f.reserveErr
	}
	f.seq++
	r := &callcounter.Reservation{
		CallID:            fmt.Sprintf("call-%d", f.seq),
		Seq:               uint64(f.seq),
		Model:             model,
		Provider:          provider,
		BusinessRequestID: meta.BusinessRequestID,
		AttemptKind:       meta.AttemptKind,
	}
	f.metas = append(f.metas, meta)
	f.reservations = append(f.reservations, r)
	return r, nil
}

func (f *fakeCounter) Complete(_ *callcounter.Reservation, res callcounter.Result) error {
	f.order = append(f.order, "complete")
	f.completeCalls++
	if f.completeErr != nil {
		return f.completeErr
	}
	f.results = append(f.results, res)
	return nil
}

// fakeClient 是可编排的 Provider：不联网、不读 Key。
type fakeClient struct {
	name    string
	fn      func(context.Context, *llm.Request) (*llm.Response, error)
	calls   int
	lastReq *llm.Request
	lastCtx context.Context
	order   *[]string
}

func (f *fakeClient) Generate(ctx context.Context, req *llm.Request) (*llm.Response, error) {
	f.calls++
	f.lastReq = req
	f.lastCtx = ctx
	if f.order != nil {
		*f.order = append(*f.order, "generate")
	}
	if f.fn != nil {
		return f.fn(ctx, req)
	}
	return okResponse(), nil
}

func (f *fakeClient) Name() string {
	if f.name == "" {
		return "fake-model"
	}
	return f.name
}

func okResponse() *llm.Response {
	return &llm.Response{
		Content:      `{"answer":"ok","citations":[]}`,
		Model:        "fake-model",
		Usage:        llm.Usage{PromptTokens: intp(100), CompletionTokens: intp(40), TotalTokens: intp(140)},
		FinishReason: "stop",
		LatencyMS:    17,
	}
}

func newGuarded(t *testing.T, inner llm.Client, counter llm.CallCounter, provider string) *llm.GuardedClient {
	t.Helper()
	g, err := llm.NewGuardedClient(inner, counter, provider)
	if err != nil {
		t.Fatalf("NewGuardedClient: %v", err)
	}
	return g
}

func reqFixture() *llm.Request {
	return &llm.Request{Model: "deepseek-flash", Messages: []llm.Message{{Role: llm.RoleUser, Content: "你好"}}}
}

// ST-01 Reserve 成功 → Provider 恰好被调用一次。
func TestGuardedClientST01ReserveSuccessCallsProvider(t *testing.T) {
	counter := &fakeCounter{}
	client := &fakeClient{order: &counter.order}
	g := newGuarded(t, client, counter, "deepseek")

	resp, err := g.Generate(opCtx(), reqFixture())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if resp == nil {
		t.Fatal("响应不应为 nil")
	}
	if client.calls != 1 {
		t.Fatalf("Provider 调用次数=%d, want 1", client.calls)
	}
	if got := strings.Join(counter.order, ","); got != "reserve,generate,complete" {
		t.Fatalf("调用顺序=%q, want reserve,generate,complete", got)
	}
}

// ST-01b 请求 model 为空（mock 生产形态）时，账本应回退为内层 Provider 名称，
// 而不是因空 model 拒绝记账、阻断业务。
func TestGuardedClientFallsBackToInnerNameWhenRequestModelEmpty(t *testing.T) {
	counter := &fakeCounter{}
	client := &fakeClient{name: "mock-health-qa"}
	g := newGuarded(t, client, counter, "mock")

	resp, err := g.Generate(opCtx(), &llm.Request{})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if resp == nil {
		t.Fatal("响应不应为 nil")
	}
	if client.calls != 1 {
		t.Fatalf("Provider 调用次数=%d, want 1", client.calls)
	}
	if len(counter.reservations) != 1 {
		t.Fatalf("Reserve 次数=%d, want 1", len(counter.reservations))
	}
	if got := counter.reservations[0].Model; got != "mock-health-qa" {
		t.Fatalf("账本 model=%q, want 内层 Provider 名称 mock-health-qa", got)
	}
	if got := counter.reservations[0].Provider; got != "mock" {
		t.Fatalf("账本 provider=%q, want mock", got)
	}
}

// ST-02 Reserve 失败 → Provider 调用次数为 0。
func TestGuardedClientST02ReserveFailureSkipsProvider(t *testing.T) {
	counter := &fakeCounter{reserveErr: callcounter.ErrQuotaExceeded}
	client := &fakeClient{order: &counter.order}
	g := newGuarded(t, client, counter, "deepseek")

	_, err := g.Generate(opCtx(), reqFixture())
	if err == nil {
		t.Fatal("Reserve 失败必须返回错误")
	}
	if client.calls != 0 {
		t.Fatalf("Provider 调用次数=%d, want 0", client.calls)
	}
	if counter.completeCalls != 0 {
		t.Fatalf("Complete 次数=%d, want 0", counter.completeCalls)
	}
	if got := llm.KindOf(err); got != llm.KindQuota {
		t.Fatalf("错误分类=%q, want %q", got, llm.KindQuota)
	}
	if !errors.Is(err, callcounter.ErrQuotaExceeded) {
		t.Fatal("必须保留原始原因 ErrQuotaExceeded")
	}
}

func TestGuardedClientQuotaErrorRemainsDistinctAndNonRetryable(t *testing.T) {
	cause := &callcounter.QuotaError{Dim: callcounter.DimUserDaily, Used: 10, Limit: 10}
	counter := &fakeCounter{reserveErr: cause}
	client := &fakeClient{}
	g := newGuarded(t, client, counter, "deepseek")

	_, err := g.Generate(opCtx(), reqFixture())
	if llm.KindOf(err) != llm.KindQuota || llm.IsRetryable(err) {
		t.Fatalf("quota kind/retryable = %q/%v", llm.KindOf(err), llm.IsRetryable(err))
	}
	var got *callcounter.QuotaError
	if !errors.As(err, &got) || got.Dim != callcounter.DimUserDaily {
		t.Fatalf("wrapped QuotaError lost: %v", err)
	}
	if client.calls != 0 {
		t.Fatalf("Provider 调用=%d, want 0", client.calls)
	}
}

func TestGuardedClientWatermarkWriteFailureSkipsProvider(t *testing.T) {
	path := filepath.Join(t.TempDir(), "calls.jsonl")
	counter, err := callcounter.Open(path, 5)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := counter.Reserve("m", "p"); err != nil {
		t.Fatal(err)
	}
	// writeWatermark must open this temporary path as a file; making it a directory
	// injects a deterministic persistence failure after the reservation row is appended.
	if err := os.Mkdir(path+".watermark.tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	client := &fakeClient{}
	g := newGuarded(t, client, counter, "p")
	_, err = g.Generate(opCtx(), reqFixture())
	if err == nil {
		t.Fatal("watermark persistence failure must reject Generate")
	}
	if client.calls != 0 {
		t.Fatalf("Provider calls=%d, want 0", client.calls)
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if strings.Count(string(data), "\n") != 2 {
		t.Fatalf("ledger lines=%d, want 2 (failed reservation remains consumed)", strings.Count(string(data), "\n"))
	}
}

// ST-03 Provider 成功 → Complete 写入成功状态、usage、时延与 finish_reason。
func TestGuardedClientST03CompleteSuccessResult(t *testing.T) {
	counter := &fakeCounter{}
	client := &fakeClient{order: &counter.order}
	g := newGuarded(t, client, counter, "deepseek")

	if _, err := g.Generate(opCtx(), reqFixture()); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if counter.completeCalls != 1 || len(counter.results) != 1 {
		t.Fatalf("Complete 调用=%d 结果=%d, want 1/1", counter.completeCalls, len(counter.results))
	}
	res := counter.results[0]
	if res.Status != callcounter.StatusSuccess {
		t.Fatalf("Status=%q, want %q", res.Status, callcounter.StatusSuccess)
	}
	if !res.UsageVerified || res.PromptTokens == nil || *res.PromptTokens != 100 || res.CompletionTokens == nil || *res.CompletionTokens != 40 {
		t.Fatalf("usage 记账异常: %+v", res)
	}
	if res.LatencyMS != 17 {
		t.Fatalf("LatencyMS=%d, want 17（使用 Provider 上报值）", res.LatencyMS)
	}
	if res.FinishReason != "stop" || !res.ParseOK {
		t.Fatalf("FinishReason/ParseOK 异常: %+v", res)
	}
}

// ST-04 Provider 返回错误 → 仍然 Complete，并保留错误分类/HTTP 状态。
func TestGuardedClientST04ProviderErrorStillCompletes(t *testing.T) {
	upstream := &llm.Error{Kind: llm.KindRateLimited, StatusCode: 429, Message: "too many requests"}
	counter := &fakeCounter{}
	client := &fakeClient{fn: func(context.Context, *llm.Request) (*llm.Response, error) {
		return nil, upstream
	}}
	g := newGuarded(t, client, counter, "deepseek")

	_, err := g.Generate(opCtx(), reqFixture())
	if !errors.Is(err, upstream) {
		t.Fatalf("应原样返回 Provider 错误，实际 %v", err)
	}
	if counter.completeCalls != 1 || len(counter.results) != 1 {
		t.Fatalf("Complete 调用=%d 结果=%d, want 1/1", counter.completeCalls, len(counter.results))
	}
	res := counter.results[0]
	if res.Status != callcounter.StatusFailed {
		t.Fatalf("Status=%q, want %q", res.Status, callcounter.StatusFailed)
	}
	if res.HTTPStatus != 429 || res.ErrorKind != string(llm.KindRateLimited) {
		t.Fatalf("错误元数据异常: %+v", res)
	}
	if res.ParseOK {
		t.Fatal("失败调用 ParseOK 必须为 false")
	}
}

// ST-04b 超时/取消属于「上游结果未知」，记账状态必须是 unknown，避免被当成成功或普通失败。
func TestGuardedClientTimeoutRecordedUnknown(t *testing.T) {
	counter := &fakeCounter{}
	client := &fakeClient{fn: func(context.Context, *llm.Request) (*llm.Response, error) {
		return nil, &llm.Error{Kind: llm.KindTimeout}
	}}
	g := newGuarded(t, client, counter, "deepseek")

	if _, err := g.Generate(opCtx(), reqFixture()); err == nil {
		t.Fatal("超时必须返回错误")
	}
	if counter.results[0].Status != callcounter.StatusUnknown {
		t.Fatalf("Status=%q, want %q", counter.results[0].Status, callcounter.StatusUnknown)
	}
}

// ST-05 Complete 失败 → 返回受控错误、丢弃响应。
func TestGuardedClientST05CompleteFailureReturnsControlledError(t *testing.T) {
	diskErr := errors.New("磁盘写入失败")
	counter := &fakeCounter{completeErr: diskErr}
	client := &fakeClient{}
	g := newGuarded(t, client, counter, "deepseek")

	resp, err := g.Generate(opCtx(), reqFixture())
	if resp != nil {
		t.Fatal("Complete 失败时不得把响应当成功返回")
	}
	if got := llm.KindOf(err); got != llm.KindAccounting {
		t.Fatalf("错误分类=%q, want %q", got, llm.KindAccounting)
	}
	if !errors.Is(err, diskErr) {
		t.Fatal("必须保留 Complete 的原始错误")
	}
}

// ST-06 Complete 失败必须是不可重试错误，否则业务层会继续 Repair/Fallback。
func TestGuardedClientST06CompleteFailureNotRetryable(t *testing.T) {
	counter := &fakeCounter{completeErr: errors.New("accounting down")}
	g := newGuarded(t, &fakeClient{}, counter, "deepseek")

	_, err := g.Generate(opCtx(), reqFixture())
	if err == nil {
		t.Fatal("Complete 失败必须返回错误")
	}
	if llm.IsRetryable(err) {
		t.Fatal("记账失败不得被标记为可重试")
	}
}

// ST-07 两次 Generate → 两个不同 attemptId（CallID）。
func TestGuardedClientST07DistinctAttemptIDs(t *testing.T) {
	counter := &fakeCounter{}
	g := newGuarded(t, &fakeClient{}, counter, "deepseek")

	for i := 0; i < 2; i++ {
		if _, err := g.Generate(opCtx(), reqFixture()); err != nil {
			t.Fatalf("第 %d 次 Generate: %v", i+1, err)
		}
	}
	if len(counter.reservations) != 2 {
		t.Fatalf("预登记次数=%d, want 2", len(counter.reservations))
	}
	if counter.reservations[0].CallID == counter.reservations[1].CallID {
		t.Fatalf("两次调用 attemptId 相同: %q", counter.reservations[0].CallID)
	}
}

// ST-08 同一业务请求的多次 Generate 共享 businessRequestId，attemptKind 可区分。
func TestGuardedClientST08SameBusinessRequest(t *testing.T) {
	counter := &fakeCounter{}
	g := newGuarded(t, &fakeClient{}, counter, "deepseek")

	ctx := llm.WithUserID(llm.WithBusinessRequestID(context.Background(), "br-fixed-1"), testUID)
	if _, err := g.Generate(ctx, reqFixture()); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Generate(llm.WithAttemptKind(ctx, "repair"), reqFixture()); err != nil {
		t.Fatal(err)
	}
	if len(counter.metas) != 2 {
		t.Fatalf("meta 数=%d, want 2", len(counter.metas))
	}
	if counter.metas[0].BusinessRequestID != "br-fixed-1" || counter.metas[1].BusinessRequestID != "br-fixed-1" {
		t.Fatalf("businessRequestId 应相同: %+v", counter.metas)
	}
	if counter.metas[0].AttemptKind != "unspecified" || counter.metas[1].AttemptKind != "repair" {
		t.Fatalf("attemptKind 异常: %+v", counter.metas)
	}
}

// ST-09 不同业务请求的 businessRequestId 不同。
func TestGuardedClientST09DifferentBusinessRequests(t *testing.T) {
	counter := &fakeCounter{}
	g := newGuarded(t, &fakeClient{}, counter, "deepseek")

	for _, id := range []string{"br-a", "br-b"} {
		if _, err := g.Generate(llm.WithUserID(llm.WithBusinessRequestID(context.Background(), id), testUID), reqFixture()); err != nil {
			t.Fatal(err)
		}
	}
	if counter.metas[0].BusinessRequestID == counter.metas[1].BusinessRequestID {
		t.Fatalf("不同业务请求不应共享 businessRequestId: %+v", counter.metas)
	}
}

// ST-10 计数器存储不可用（通用错误）→ fail-closed，Provider 0 次调用。
func TestGuardedClientST10CounterUnavailableFailsClosed(t *testing.T) {
	counter := &fakeCounter{reserveErr: errors.New("counter file locked")}
	client := &fakeClient{}
	g := newGuarded(t, client, counter, "deepseek")

	_, err := g.Generate(opCtx(), reqFixture())
	if err == nil {
		t.Fatal("计数器不可用必须返回错误")
	}
	if client.calls != 0 {
		t.Fatalf("Provider 调用次数=%d, want 0", client.calls)
	}
	if got := llm.KindOf(err); got != llm.KindAccounting {
		t.Fatalf("错误分类=%q, want accounting", got)
	}
}

// 无调用方 trace 时也要写默认值，保证每条生产调用可追溯。
func TestGuardedClientDefaultsTraceFields(t *testing.T) {
	counter := &fakeCounter{}
	g := newGuarded(t, &fakeClient{}, counter, "deepseek")
	if _, err := g.Generate(opCtx(), reqFixture()); err != nil {
		t.Fatal(err)
	}
	meta := counter.metas[0]
	if !strings.HasPrefix(meta.BusinessRequestID, "br-") {
		t.Fatalf("businessRequestId 默认值异常: %q", meta.BusinessRequestID)
	}
	if meta.AttemptKind != "unspecified" {
		t.Fatalf("attemptKind 默认值异常: %q", meta.AttemptKind)
	}
	if meta.UserID != testUID {
		t.Fatalf("meta.UserID=%d, want %d", meta.UserID, testUID)
	}
}

// 缺少可信 UID（uid=0）必须 fail-closed：既不预登记，也不调用 Provider。
func TestGuardedClientRejectsMissingUserID(t *testing.T) {
	counter := &fakeCounter{}
	client := &fakeClient{}
	g := newGuarded(t, client, counter, "deepseek")

	_, err := g.Generate(context.Background(), reqFixture())
	if err == nil {
		t.Fatal("uid=0 必须拒绝调用")
	}
	if got := llm.KindOf(err); got != llm.KindAccounting {
		t.Fatalf("错误分类=%q, want %q", got, llm.KindAccounting)
	}
	if counter.reserveCalls != 0 {
		t.Fatalf("Reserve 次数=%d, want 0", counter.reserveCalls)
	}
	if client.calls != 0 || counter.completeCalls != 0 {
		t.Fatalf("Provider=%d Complete=%d, want 0/0", client.calls, counter.completeCalls)
	}
	if llm.IsRetryable(err) {
		t.Fatal("身份缺失不得被标记为可重试")
	}
}

// 显式写入 uid=0 与未写入等价，不得被当成「游客额度」。
func TestGuardedClientRejectsExplicitZeroUserID(t *testing.T) {
	counter := &fakeCounter{}
	g := newGuarded(t, &fakeClient{}, counter, "deepseek")

	if _, err := g.Generate(llm.WithUserID(context.Background(), 0), reqFixture()); err == nil {
		t.Fatal("显式 uid=0 必须拒绝调用")
	}
	if counter.reserveCalls != 0 {
		t.Fatalf("Reserve 次数=%d, want 0", counter.reserveCalls)
	}
}

// 可信 UID 必须原样进入 Meta.UserID，供 L2 归属使用。
func TestGuardedClientPropagatesUserID(t *testing.T) {
	counter := &fakeCounter{}
	g := newGuarded(t, &fakeClient{}, counter, "deepseek")

	const uid uint64 = 4242
	if _, err := g.Generate(llm.WithUserID(context.Background(), uid), reqFixture()); err != nil {
		t.Fatal(err)
	}
	if len(counter.metas) != 1 || counter.metas[0].UserID != uid {
		t.Fatalf("meta.UserID 透传异常: %+v", counter.metas)
	}
}

// Provider 未返回 usage 时不得用 0 冒充，UsageVerified 必须为 false。
func TestGuardedClientMissingUsageNotVerified(t *testing.T) {
	counter := &fakeCounter{}
	client := &fakeClient{fn: func(context.Context, *llm.Request) (*llm.Response, error) {
		return &llm.Response{Content: "{}"}, nil
	}}
	g := newGuarded(t, client, counter, "deepseek")
	if _, err := g.Generate(opCtx(), reqFixture()); err != nil {
		t.Fatal(err)
	}
	res := counter.results[0]
	if res.UsageVerified || res.PromptTokens != nil || res.CompletionTokens != nil {
		t.Fatalf("缺 usage 时不得伪造 token 数: %+v", res)
	}
}

// 构造器与参数防御。
func TestNewGuardedClientValidation(t *testing.T) {
	if _, err := llm.NewGuardedClient(nil, &fakeCounter{}, "deepseek"); err == nil {
		t.Fatal("inner 为 nil 必须报错")
	}
	if _, err := llm.NewGuardedClient(&fakeClient{}, nil, "deepseek"); err == nil {
		t.Fatal("counter 为 nil 必须报错")
	}
	g := newGuarded(t, &fakeClient{name: "mock-health-qa"}, &fakeCounter{}, "")
	if g.Name() != "mock-health-qa" {
		t.Fatalf("Name 应透传: %q", g.Name())
	}
	if _, err := g.Generate(context.Background(), nil); err == nil {
		t.Fatal("request 为 nil 必须报错")
	}
}

// PHASE30：GenerateOnce 的 sent 语义决定用户在线额度是否释放，必须覆盖关键分支。
func TestGuardedClientGenerateOnceReserveFailureNotSent(t *testing.T) {
	counter := &fakeCounter{reserveErr: callcounter.ErrQuotaExceeded}
	inner := &fakeClient{}
	g, err := llm.NewGuardedClient(inner, counter, "deepseek")
	if err != nil {
		t.Fatal(err)
	}
	resp, sent, err := g.GenerateOnce(opCtx(), &llm.Request{Model: "m"})
	if resp != nil || !errors.Is(err, callcounter.ErrQuotaExceeded) {
		t.Fatalf("resp=%v err=%v, want nil quota", resp, err)
	}
	if sent {
		t.Fatal("Reserve 失败时 sent 必须为 false")
	}
	if inner.calls != 0 {
		t.Fatalf("Provider 调用次数 = %d, want 0", inner.calls)
	}
}

func TestGuardedClientGenerateOnceSuccessSent(t *testing.T) {
	counter := &fakeCounter{}
	inner := &fakeClient{}
	g, err := llm.NewGuardedClient(inner, counter, "deepseek")
	if err != nil {
		t.Fatal(err)
	}
	resp, sent, err := g.GenerateOnce(opCtx(), &llm.Request{Model: "m"})
	if err != nil || resp == nil {
		t.Fatalf("resp=%v err=%v", resp, err)
	}
	if !sent {
		t.Fatal("成功调用后 sent 必须为 true")
	}
	if inner.calls != 1 || counter.reserveCalls != 1 || counter.completeCalls != 1 {
		t.Fatalf("calls=%d reserve=%d complete=%d", inner.calls, counter.reserveCalls, counter.completeCalls)
	}
}

func TestGuardedClientGenerateOnceNotConfiguredNotSent(t *testing.T) {
	counter := &fakeCounter{}
	inner := &fakeClient{fn: func(context.Context, *llm.Request) (*llm.Response, error) {
		return nil, &llm.Error{Kind: llm.KindNotConfigured, Message: "no key"}
	}}
	g, err := llm.NewGuardedClient(inner, counter, "deepseek")
	if err != nil {
		t.Fatal(err)
	}
	_, sent, err := g.GenerateOnce(opCtx(), &llm.Request{Model: "m"})
	if llm.KindOf(err) != llm.KindNotConfigured {
		t.Fatalf("err=%v, want not_configured", err)
	}
	if sent {
		t.Fatal("缺 key/base_url/model 未发出 HTTP，sent 必须为 false")
	}
	if counter.completeCalls != 1 {
		t.Fatal("即使未配置也应写入失败结果行")
	}
}

func TestGuardedClientGenerateOnceTimeoutSent(t *testing.T) {
	counter := &fakeCounter{}
	inner := &fakeClient{fn: func(context.Context, *llm.Request) (*llm.Response, error) {
		return nil, &llm.Error{Kind: llm.KindTimeout, Message: "timeout"}
	}}
	g, err := llm.NewGuardedClient(inner, counter, "deepseek")
	if err != nil {
		t.Fatal(err)
	}
	_, sent, err := g.GenerateOnce(opCtx(), &llm.Request{Model: "m"})
	if llm.KindOf(err) != llm.KindTimeout || !sent {
		t.Fatalf("err=%v sent=%v, want timeout sent=true", err, sent)
	}
}

func TestGuardedClientGenerateOnceCompleteFailureSent(t *testing.T) {
	counter := &fakeCounter{completeErr: errors.New("disk")}
	inner := &fakeClient{}
	g, err := llm.NewGuardedClient(inner, counter, "deepseek")
	if err != nil {
		t.Fatal(err)
	}
	_, sent, err := g.GenerateOnce(opCtx(), &llm.Request{Model: "m"})
	if llm.KindOf(err) != llm.KindAccounting || !sent {
		t.Fatalf("err=%v sent=%v, want accounting sent=true", err, sent)
	}
}
