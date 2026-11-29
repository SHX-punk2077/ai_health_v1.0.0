package llm

import (
	"context"
	"errors"
	"strings"
	"time"

	"ai_health/internal/ai/callcounter"
)

// CallCounter 是 GuardedClient 依赖的账本接口；*callcounter.Counter 直接满足。
// 抽成接口是为了单测注入假实现，不把计数器文件写入测试环境。
type CallCounter interface {
	ReserveWithMeta(model, provider string, meta callcounter.Meta) (*callcounter.Reservation, error)
	Complete(r *callcounter.Reservation, res callcounter.Result) error
}

// GuardedClient 在每次 Provider.Generate 之前做额度预登记、之后写结果行。
//
// 约束：
//   - Reserve 失败时绝不调用 inner；错误分类为 KindAccounting（不可重试）；
//   - Provider 返回错误时仍尝试 Complete；
//   - Complete 失败时丢弃响应并返回 KindAccounting，调用方必须停止后续调用；
//   - Reserve 从不释放、不退款，行为与 callcounter 既有语义一致。
type GuardedClient struct {
	inner    Client
	counter  CallCounter
	provider string
	now      func() time.Time
}

// NewGuardedClient 包装一个 Provider。provider 是计费归属的厂商标识
// （Client.Name() 返回的是模型名，不能代替 provider）。
func NewGuardedClient(inner Client, counter CallCounter, provider string) (*GuardedClient, error) {
	if inner == nil {
		return nil, errors.New("llm: guarded client 需要非空 inner")
	}
	if counter == nil {
		return nil, errors.New("llm: guarded client 需要非空 counter")
	}
	provider = strings.TrimSpace(provider)
	if provider == "" {
		provider = inner.Name()
	}
	return &GuardedClient{inner: inner, counter: counter, provider: provider, now: time.Now}, nil
}

// Name 透传内部 Provider 名称。
func (g *GuardedClient) Name() string { return g.inner.Name() }

// Generate 执行「预登记 → Provider 调用 → 结果记账」，保持旧行为不变。
func (g *GuardedClient) Generate(ctx context.Context, req *Request) (*Response, error) {
	resp, _, err := g.generateOnce(ctx, req)
	return resp, err
}

// GenerateOnce 是问安在线咨询的单次调用入口：语义与 Generate 相同，但额外返回
// sent 表示“是否已经尝试发出真实 HTTP 请求”。上层只在 sent=false 时释放用户额度。
//
// sent 判定：Reserve 失败为 false；inner 返回 KindNotConfigured（缺 key/base_url/model，
// 发生在 HTTP 之前）为 false；一旦发起 HTTP（超时/连接失败/401/429/5xx/解析失败）为 true。
func (g *GuardedClient) GenerateOnce(ctx context.Context, req *Request) (*Response, bool, error) {
	return g.generateOnce(ctx, req)
}

func (g *GuardedClient) generateOnce(ctx context.Context, req *Request) (*Response, bool, error) {
	if req == nil {
		return nil, false, &Error{Kind: KindBadResponse, Message: "request 不能为空"}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	// 可信 UID 只能来自服务端认证链写入的 context；0 表示不可信，必须 fail-closed。
	uid := UserID(ctx)
	if uid == 0 {
		return nil, false, &Error{Kind: KindAccounting, Message: "缺少可信用户身份（uid=0），拒绝发起真实调用（fail-closed）"}
	}
	meta := callcounter.Meta{
		BusinessRequestID: BusinessRequestID(ctx),
		AttemptKind:       AttemptKind(ctx),
		UserID:            uid,
	}
	// 直接调用（非 AIService 生产链路）时也保证可追溯：补默认值而不是写空。
	if meta.BusinessRequestID == "" {
		meta.BusinessRequestID = NewBusinessRequestID()
	}
	if meta.AttemptKind == "" {
		meta.AttemptKind = "unspecified"
	}

	started := g.now()
	// 账本必须记录非空 model：mock 等 Provider 的请求不带 model（生产容器要求
	// AIH_AI_MODEL 为空），此时回退为内层 Provider 名称，避免记账被 ErrInvalid
	// 拒绝而阻断整条 AI 业务链。真实 Provider 的 model 由授权三元组强制非空。
	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = g.inner.Name()
	}
	resv, err := g.counter.ReserveWithMeta(model, g.provider, meta)
	if err != nil {
		if errors.Is(err, callcounter.ErrQuotaExceeded) {
			return nil, false, &Error{Kind: KindQuota, Message: "调用额度已用尽", Err: err}
		}
		return nil, false, accountingError("调用计数器拒绝了本次调用（fail-closed）", err)
	}

	resp, genErr := g.inner.Generate(ctx, req)
	sent := true
	if genErr != nil && KindOf(genErr) == KindNotConfigured {
		// 缺 key/base_url/model 在 HTTP 之前返回，确定没有发出请求。
		sent = false
	}
	latency := g.now().Sub(started).Milliseconds()
	if latency < 0 {
		latency = 0
	}
	result := callcounter.Result{LatencyMS: latency, ParseOK: genErr == nil}
	if resp != nil {
		if resp.LatencyMS > 0 {
			result.LatencyMS = resp.LatencyMS
		}
		result.PromptTokens = resp.Usage.PromptTokens
		result.CompletionTokens = resp.Usage.CompletionTokens
		result.UsageVerified = resp.Usage.PromptTokens != nil && resp.Usage.CompletionTokens != nil
		result.FinishReason = resp.FinishReason
	}
	if genErr != nil {
		kind := KindOf(genErr)
		result.Status = callcounter.StatusFailed
		result.ErrorKind = string(kind)
		var upstream *Error
		if errors.As(genErr, &upstream) {
			result.HTTPStatus = upstream.StatusCode
		}
		if kind == KindTimeout || kind == KindCanceled {
			result.Status = callcounter.StatusUnknown
		}
	} else {
		result.Status = callcounter.StatusSuccess
	}

	if cerr := g.counter.Complete(resv, result); cerr != nil {
		return nil, sent, accountingError("调用结果记账失败，已停止后续调用", cerr)
	}
	if genErr != nil {
		return nil, sent, genErr
	}
	return resp, sent, nil
}

// accountingError 构造不可重试的记账错误。Err 保留原始原因，供 errors.Is 判断。
func accountingError(message string, cause error) *Error {
	return &Error{Kind: KindAccounting, Message: message, Err: cause}
}

// 编译期断言：GuardedClient 满足 Client 接口。
var _ Client = (*GuardedClient)(nil)
