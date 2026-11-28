package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"ai_health/internal/ai/callcounter"
	"ai_health/internal/ai/llm"
)

// 退出码。2 之后的码都表示「本次运行没有完整成功」，调用方必须停止而不是重试。
const (
	exitOK             = 0
	exitPreflight      = 2
	exitQuota          = 3
	exitCounter        = 4
	exitCompleteFailed = 5
	exitBudget         = 6
	exitCallFailed     = 7
)

// 第一轮固定参数（见 docs/phase6-step5-s3b-implementation-report.md）。
const (
	defaultRunLimit       = 5
	defaultTotalLimit     = 200
	defaultRunBudgetUSD   = 0.02
	defaultTotalBudgetUSD = 0.50
	defaultTimeout        = 30 * time.Second
	defaultMaxTokens      = 1200
	defaultTemperature    = float32(0.3)
	defaultInputCeiling   = 300
	// 输入上界的结构余量：每条消息 32 字节，整个请求再加 64 字节。
	inputStructureOverhead   = 64
	messageStructureOverhead = 32
	officialProvider         = "deepseek"
	officialModel            = "deepseek-flash"
	priceInputMissPeakUSD    = 0.30 // USD / 1M tokens，峰时、cache miss
	priceOutputPeakUSD       = 1.20 // USD / 1M tokens，峰时
	requiredKeyEnv           = "AIH_AI_API_KEY"
	legacyKeyEnv             = "AIH_LLM_API_KEY"
	contentPreviewRunes      = 60
	usageNotVerifiableText   = "usage 未返回，无法核实"
)

// probePrompt 是一次固定探针请求。
type probePrompt struct {
	ID       string
	Text     string
	JSONMode bool
	// System 非空时作为 system 消息发送。固定探针不使用；测试用它与 Text 一起
	// 验证输入上界会累计全部消息，而不是只统计最后一条用户消息。
	System string
}

// defaultPrompts 是首轮三个固定探针：纯文本连通、JSON 模式、一般健康问答。
func defaultPrompts() []probePrompt {
	return []probePrompt{
		{ID: "p1_text", Text: "请只回复两个字：可用"},
		{ID: "p2_json", Text: "请只输出一个 JSON 对象，形如 {\"answer\":\"ok\",\"citations\":[]}，不要输出其他内容。", JSONMode: true},
		{ID: "p3_health", Text: "高血压患者每天吃盐多少合适？请用两句话回答，并说明这不能替代医生建议。"},
	}
}

// clientFactory 与 counterOpener 是测试注入点。
type clientFactory func(baseURL, apiKey, model, provider string, timeout time.Duration, tlsCfg *tls.Config) llm.Client

type counterOpener func(path string, limit int) (counterAPI, error)

// counterAPI 只暴露探针需要的计数器能力，便于在测试中注入 Complete 失败。
type counterAPI interface {
	Used() (int, error)
	Reserve(model, provider string) (*callcounter.Reservation, error)
	Complete(r *callcounter.Reservation, res callcounter.Result) error
}

func openCounter(path string, limit int) (counterAPI, error) {
	return callcounter.Open(path, limit, callcounter.WithLockWait(2*time.Second))
}

// probeOptions 是探针的全部输入。生产入口在 main.go，测试直接调用 runProbe。
type probeOptions struct {
	Confirm        bool
	LookupEnv      func(string) (string, bool)
	Out            io.Writer
	CounterPath    string
	Provider       string
	Model          string
	BaseURL        string
	RunLimit       int
	TotalLimit     int
	RunBudgetUSD   float64
	TotalBudgetUSD float64
	Timeout        time.Duration
	MaxTokens      int
	Temperature    float32
	InputCeiling   int
	Prompts        []probePrompt
	ClientFactory  clientFactory
	CounterOpener  counterOpener
	TLSConfig      *tls.Config
	// StrictOfficial 为 true 时，Provider/Model/BaseURL 必须与本轮授权值完全一致。
	StrictOfficial bool
}

func (o *probeOptions) normalize() {
	if o.Out == nil {
		o.Out = io.Discard
	}
	if o.LookupEnv == nil {
		o.LookupEnv = os.LookupEnv
	}
	if o.ClientFactory == nil {
		o.ClientFactory = newProbeClient
	}
	if o.CounterOpener == nil {
		o.CounterOpener = openCounter
	}
	if len(o.Prompts) == 0 {
		o.Prompts = defaultPrompts()
	}
	if o.RunLimit == 0 {
		o.RunLimit = defaultRunLimit
	}
	if o.TotalLimit == 0 {
		o.TotalLimit = defaultTotalLimit
	}
	if o.RunBudgetUSD == 0 {
		o.RunBudgetUSD = defaultRunBudgetUSD
	}
	if o.TotalBudgetUSD == 0 {
		o.TotalBudgetUSD = defaultTotalBudgetUSD
	}
	if o.Timeout == 0 {
		o.Timeout = defaultTimeout
	}
	if o.MaxTokens == 0 {
		o.MaxTokens = defaultMaxTokens
	}
	if o.Temperature == 0 {
		o.Temperature = defaultTemperature
	}
	if o.InputCeiling == 0 {
		o.InputCeiling = defaultInputCeiling
	}
}

// runProbe 执行「预检 → 打开计数器 → 预算检查 → Reserve → 单次 Generate → Complete」。
func runProbe(ctx context.Context, opt probeOptions) int {
	opt.normalize()
	if !opt.Confirm {
		fmt.Fprintln(opt.Out, "preflight error: 未设置 -confirm-real-request，拒绝发出任何真实请求")
		return exitPreflight
	}
	if err := opt.validateTarget(); err != nil {
		fmt.Fprintf(opt.Out, "preflight error: %v\n", err)
		return exitPreflight
	}
	apiKey, source := resolveAPIKey(opt.LookupEnv)
	if apiKey == "" {
		fmt.Fprintf(opt.Out, "preflight error: 未配置 API Key，请在本机终端设置 %s（不回显值）\n", requiredKeyEnv)
		return exitPreflight
	}
	if source == legacyKeyEnv {
		fmt.Fprintf(opt.Out, "warning: 正在使用兼容变量 %s，建议改用 %s\n", legacyKeyEnv, requiredKeyEnv)
	}
	if strings.TrimSpace(opt.CounterPath) == "" {
		fmt.Fprintln(opt.Out, "preflight error: 计数器路径为空")
		return exitPreflight
	}
	// 输入上界必须覆盖本次实际发送的全部消息，并且必须在打开计数器、Reserve、
	// 调用 Provider 之前完成：超限时不得消耗额度，也不得写入任何请求记录。
	for _, p := range opt.Prompts {
		messages := probeMessages(p)
		for _, m := range messages {
			if !utf8.ValidString(m.Content) {
				fmt.Fprintf(opt.Out, "preflight error: 提示 %s 的消息正文不是合法 UTF-8，拒绝发送\n", p.ID)
				return exitPreflight
			}
		}
		bound := inputTokenUpperBound(messages)
		if bound > int64(opt.InputCeiling) {
			fmt.Fprintf(opt.Out, "preflight error: 提示 %s 输入上界 %d tokens 超过上限 %d（UTF-8 字节域保守上界，不是 tokenizer 精确值）\n", p.ID, bound, opt.InputCeiling)
			return exitPreflight
		}
	}

	counter, err := opt.CounterOpener(opt.CounterPath, opt.TotalLimit)
	if err != nil {
		fmt.Fprintf(opt.Out, "counter error: 打开或校验计数器失败：%v\n", err)
		return exitCounter
	}
	used, err := counter.Used()
	if err != nil {
		fmt.Fprintf(opt.Out, "counter error: 读取已用额度失败：%v\n", err)
		return exitCounter
	}
	remaining := opt.TotalLimit - used
	if remaining <= 0 {
		fmt.Fprintf(opt.Out, "quota: 已用 %d / %d，禁止继续请求\n", used, opt.TotalLimit)
		return exitQuota
	}
	calls := len(opt.Prompts)
	if calls > opt.RunLimit {
		calls = opt.RunLimit
	}
	if calls > remaining {
		calls = remaining
	}
	if calls <= 0 {
		fmt.Fprintf(opt.Out, "quota: 本轮可用次数为 0（已用 %d / %d）\n", used, opt.TotalLimit)
		return exitQuota
	}

	costPerCall := worstCaseCallCostUSD(opt.InputCeiling, opt.MaxTokens)
	if float64(calls)*costPerCall > opt.RunBudgetUSD+1e-9 {
		fmt.Fprintf(opt.Out, "budget: 本轮最坏费用 %.6f USD 超过上限 %.6f USD，未发出请求\n", float64(calls)*costPerCall, opt.RunBudgetUSD)
		return exitBudget
	}
	if float64(used+calls)*costPerCall > opt.TotalBudgetUSD+1e-9 {
		fmt.Fprintf(opt.Out, "budget: 累计最坏费用 %.6f USD 超过上限 %.6f USD，未发出请求\n", float64(used+calls)*costPerCall, opt.TotalBudgetUSD)
		return exitBudget
	}

	fmt.Fprintf(opt.Out, "preflight ok: provider=%s model=%s counter_used=%d/%d calls=%d cost_upper_per_call=%.6f USD input_ceiling=%d(estimate)\n",
		opt.Provider, opt.Model, used, opt.TotalLimit, calls, costPerCall, opt.InputCeiling)

	client := opt.ClientFactory(opt.BaseURL, apiKey, opt.Model, opt.Provider, opt.Timeout, opt.TLSConfig)
	success, failed, unknown := 0, 0, 0
	for i := 0; i < calls; i++ {
		prompt := opt.Prompts[i]
		reservation, err := counter.Reserve(opt.Model, opt.Provider)
		if err != nil {
			fmt.Fprintf(opt.Out, "counter error: Reserve 失败：%v\n", err)
			if errors.Is(err, callcounter.ErrQuotaExceeded) {
				return exitQuota
			}
			return exitCounter
		}

		// Reserve 已成功并落盘，此后每个预约只允许一次 Generate，禁止重试。
		started := time.Now()
		resp, genErr := client.Generate(ctx, &llm.Request{
			Model:       opt.Model,
			Messages:    probeMessages(prompt),
			Temperature: opt.Temperature,
			MaxTokens:   opt.MaxTokens,
			Timeout:     opt.Timeout,
			JSONMode:    prompt.JSONMode,
			// 探针固定要求关闭 thinking：DeepSeek 在 thinking 模式下会忽略 temperature，
			// 且输出预算与计费口径不同，与本次「最小连通性 + JSON 形态」验证目标不符。
			Thinking: &llm.ThinkingConfig{Type: llm.ThinkingDisabled},
		})
		latency := time.Since(started)

		outcome := classifyOutcome(resp, genErr, prompt.JSONMode)
		result := callcounter.Result{
			Status:           outcome.status,
			HTTPStatus:       outcome.httpStatus,
			LatencyMS:        latency.Milliseconds(),
			PromptTokens:     outcome.promptTokens,
			CompletionTokens: outcome.completionTokens,
			UsageVerified:    outcome.usageVerified,
			FinishReason:     outcome.finishReason,
			ParseOK:          outcome.parseOK,
			ErrorKind:        outcome.errorKind,
		}
		if err := counter.Complete(reservation, result); err != nil {
			fmt.Fprintf(opt.Out, "complete error: 结果未能确认（callId=%s）：%v；停止后续请求，禁止重发\n", reservation.CallID, err)
			return exitCompleteFailed
		}
		// 延迟只测量一次：同一个 latency.Milliseconds() 同时写入计数器 result 与 stdout 报告，
		// 不允许 stdout 与计数器各自再计算一次时间，否则两边可能不一致且 stdout 会丢失真实值。
		writeCallReport(opt.Out, reservation, prompt, outcome, genErr, latency.Milliseconds())
		switch outcome.status {
		case callcounter.StatusSuccess:
			success++
		case callcounter.StatusUnknown:
			unknown++
		default:
			failed++
		}
		if genErr != nil {
			fmt.Fprintf(opt.Out, "stopping: 调用失败（%s），本次运行不再发起后续请求\n", outcome.errorKind)
			writeSummary(opt, counter, success, failed, unknown, used, true)
			return exitCallFailed
		}
	}
	writeSummary(opt, counter, success, failed, unknown, used, false)
	return exitOK
}

func (o *probeOptions) validateTarget() error {
	if strings.TrimSpace(o.Provider) == "" || strings.TrimSpace(o.Model) == "" || strings.TrimSpace(o.BaseURL) == "" {
		return errors.New("provider / model / base_url 不能为空")
	}
	if !o.StrictOfficial {
		return nil
	}
	if o.Provider != officialProvider {
		return fmt.Errorf("provider 必须是 %q，收到 %q", officialProvider, o.Provider)
	}
	if o.Model != officialModel {
		return fmt.Errorf("model 必须是 %q，收到 %q", officialModel, o.Model)
	}
	if strings.TrimRight(strings.TrimSpace(o.BaseURL), "/") != officialBaseURL {
		return fmt.Errorf("base_url 必须是 %q，收到 %q", officialBaseURL, o.BaseURL)
	}
	return nil
}

// resolveAPIKey 只返回 Key 与来源标记，绝不回显值。
func resolveAPIKey(lookup func(string) (string, bool)) (string, string) {
	if v, ok := lookup(requiredKeyEnv); ok {
		if key := strings.TrimSpace(v); key != "" {
			return key, requiredKeyEnv
		}
	}
	if v, ok := lookup(legacyKeyEnv); ok {
		if key := strings.TrimSpace(v); key != "" {
			return key, legacyKeyEnv
		}
	}
	return "", ""
}

// probeMessages 返回一次探针实际发送的全部消息。
// 固定探针只有一条 user 消息；System 为空时不构造 system 消息。
// 输入上界按本列表逐条计算，未来加入 system/history 会自动纳入。
func probeMessages(p probePrompt) []llm.Message {
	messages := make([]llm.Message, 0, 2)
	if strings.TrimSpace(p.System) != "" {
		messages = append(messages, llm.Message{Role: llm.RoleSystem, Content: p.System})
	}
	return append(messages, llm.Message{Role: llm.RoleUser, Content: p.Text})
}

// inputTokenUpperBound 返回请求消息的输入 Token 保守上界。
//
// DeepSeek 的 tokenizer 是字节级 BPE：每个 token 至少覆盖一个 UTF-8 字节，
// 因此 token 数不会超过正文的 UTF-8 字节数。每条消息再加 messageStructureOverhead
// 的结构余量，全部消息再加 inputStructureOverhead，得到不会低于真实值的上界。
// 它不是精确 tokenizer 计数，只用于发送前 fail-closed 闸门。
func inputTokenUpperBound(messages []llm.Message) int64 {
	const maxInt64 = int64(^uint64(0) >> 1)
	bound := int64(inputStructureOverhead)
	for _, m := range messages {
		add := int64(len(m.Content)) + messageStructureOverhead
		if add < 0 || bound > maxInt64-add {
			return maxInt64
		}
		bound += add
	}
	return bound
}

func worstCaseCallCostUSD(inputTokens, outputTokens int) float64 {
	return float64(inputTokens)/1e6*priceInputMissPeakUSD + float64(outputTokens)/1e6*priceOutputPeakUSD
}

type callOutcome struct {
	status           string
	httpStatus       int
	errorKind        string
	promptTokens     *int
	completionTokens *int
	usageVerified    bool
	finishReason     string
	parseOK          bool
	contentPreview   string
}

// classifyOutcome 区分「服务器已回应」与「无法确定是否发出」。
func classifyOutcome(resp *llm.Response, err error, jsonMode bool) callOutcome {
	if err == nil {
		out := callOutcome{
			status:        callcounter.StatusSuccess,
			httpStatus:    200,
			usageVerified: resp.Usage.PromptTokens != nil && resp.Usage.CompletionTokens != nil,
			finishReason:  resp.FinishReason,
			parseOK:       true,
		}
		if jsonMode {
			out.parseOK = json.Valid([]byte(strings.TrimSpace(resp.Content)))
		}
		out.promptTokens = resp.Usage.PromptTokens
		out.completionTokens = resp.Usage.CompletionTokens
		out.contentPreview = truncateRunes(resp.Content, contentPreviewRunes)
		return out
	}
	var llmErr *llm.Error
	kind := string(llm.KindOf(err))
	status := callcounter.StatusFailed
	httpStatus := 0
	if errors.As(err, &llmErr) {
		kind = string(llmErr.Kind)
		httpStatus = llmErr.StatusCode
	}
	if httpStatus == 0 {
		switch llm.KindOf(err) {
		case llm.KindTimeout, llm.KindUpstream, llm.KindCanceled:
			status = callcounter.StatusUnknown
		}
	}
	return callOutcome{status: status, httpStatus: httpStatus, errorKind: kind}
}

func truncateRunes(s string, limit int) string {
	rs := []rune(strings.TrimSpace(s))
	if len(rs) <= limit {
		return string(rs)
	}
	return string(rs[:limit]) + "…"
}

type callReport struct {
	Kind                 string  `json:"kind"`
	CallID               string  `json:"callId"`
	Seq                  uint64  `json:"seq"`
	Prompt               string  `json:"prompt"`
	Status               string  `json:"status"`
	HTTPStatus           int     `json:"httpStatus,omitempty"`
	LatencyMS            int64   `json:"latencyMs"`
	EstimatedInputTokens int     `json:"estimatedInputTokens"`
	PromptTokens         *int    `json:"promptTokens,omitempty"`
	CompletionTokens     *int    `json:"completionTokens,omitempty"`
	UsageVerified        bool    `json:"usageVerified"`
	FinishReason         string  `json:"finishReason,omitempty"`
	ParseOK              bool    `json:"parseOk"`
	ErrorKind            string  `json:"errorKind,omitempty"`
	ContentPreview       string  `json:"contentPreview,omitempty"`
	CostUpperUSD         float64 `json:"costUpperUSD"`
}

func writeCallReport(w io.Writer, r *callcounter.Reservation, p probePrompt, outcome callOutcome, genErr error, latencyMS int64) {
	report := callReport{
		Kind:                 "call",
		CallID:               r.CallID,
		Seq:                  r.Seq,
		Prompt:               p.ID,
		Status:               outcome.status,
		HTTPStatus:           outcome.httpStatus,
		LatencyMS:            latencyMS,
		PromptTokens:         outcome.promptTokens,
		CompletionTokens:     outcome.completionTokens,
		UsageVerified:        outcome.usageVerified,
		FinishReason:         outcome.finishReason,
		ParseOK:              outcome.parseOK,
		ErrorKind:            outcome.errorKind,
		ContentPreview:       outcome.contentPreview,
		EstimatedInputTokens: int(inputTokenUpperBound(probeMessages(p))),
		CostUpperUSD:         worstCaseCallCostUSD(int(inputTokenUpperBound(probeMessages(p))), 1200),
	}
	if genErr != nil {
		report.ParseOK = false
		report.ContentPreview = ""
	}
	writeJSONLine(w, report)
	if !outcome.usageVerified && genErr == nil {
		fmt.Fprintln(w, usageNotVerifiableText)
	}
}

type summaryReport struct {
	Kind           string  `json:"kind"`
	Calls          int     `json:"calls"`
	Success        int     `json:"success"`
	Failed         int     `json:"failed"`
	Unknown        int     `json:"unknown"`
	UsedBefore     int     `json:"usedBefore"`
	UsedAfter      int     `json:"usedAfter"`
	RunBudgetUSD   float64 `json:"runBudgetUsd"`
	TotalBudgetUSD float64 `json:"totalBudgetUsd"`
	Stopped        bool    `json:"stopped"`
}

func writeSummary(opt probeOptions, counter counterAPI, success, failed, unknown, usedBefore int, stopped bool) {
	usedAfter := -1
	if v, err := counter.Used(); err == nil {
		usedAfter = v
	}
	writeJSONLine(opt.Out, summaryReport{
		Kind:           "summary",
		Calls:          success + failed + unknown,
		Success:        success,
		Failed:         failed,
		Unknown:        unknown,
		UsedBefore:     usedBefore,
		UsedAfter:      usedAfter,
		RunBudgetUSD:   opt.RunBudgetUSD,
		TotalBudgetUSD: opt.TotalBudgetUSD,
		Stopped:        stopped,
	})
}

func writeJSONLine(w io.Writer, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		fmt.Fprintf(w, "output error: %v\n", err)
		return
	}
	fmt.Fprintln(w, string(b))
}
