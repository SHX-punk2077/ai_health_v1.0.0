package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// maxResponseBytes 限制上游响应体大小，避免异常 Provider 把内存打满。
const maxResponseBytes = 1 << 20

// OpenAIOptions 构造 OpenAI 兼容客户端所需的参数。
type OpenAIOptions struct {
	BaseURL string
	APIKey  string
	Model   string
	// Provider 仅用于日志与 Name()，不参与请求。
	Provider   string
	Timeout    time.Duration
	HTTPClient *http.Client
}

// OpenAICompatible 调用 `POST {base_url}/chat/completions`。
type OpenAICompatible struct {
	baseURL    string
	apiKey     string
	model      string
	provider   string
	timeout    time.Duration
	httpClient *http.Client
}

// NewOpenAICompatible 创建客户端。密钥缺失不在这里报错：
// 服务仍然要能启动，只有真正发起问答时才返回 ErrAINotConfigured。
func NewOpenAICompatible(opt OpenAIOptions) *OpenAICompatible {
	hc := opt.HTTPClient
	if hc == nil {
		// 超时由每次请求的 context 控制，避免 http.Client 的全局超时与 per-request 冲突。
		//
		// CheckRedirect 阻断 3xx 自动跟随：默认策略最多跟随 10 跳，且 307/308 会用 GetBody
		// 把完整 POST body 再发一次。一旦上游或中间层返回 3xx，同一次 Generate 就可能对应
		// 两条被处理的 wire 请求，而 CallCounter 只记一次（S3-F-001-R1 U-A2）。
		hc = &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return &OpenAICompatible{
		baseURL:    strings.TrimRight(strings.TrimSpace(opt.BaseURL), "/"),
		apiKey:     strings.TrimSpace(opt.APIKey),
		model:      strings.TrimSpace(opt.Model),
		provider:   opt.Provider,
		timeout:    opt.Timeout,
		httpClient: hc,
	}
}

// Name 返回模型名，未配置模型时退回 provider 名（mock / deepseek ...）。
func (c *OpenAICompatible) Name() string {
	if c.model != "" {
		return c.model
	}
	if c.provider != "" {
		return c.provider
	}
	return "openai_compatible"
}

type openAIChoice struct {
	Message struct {
		Content string `json:"content"`
	} `json:"message"`
	FinishReason string `json:"finish_reason"`
}

type openAIUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type openAIResponse struct {
	Model   string         `json:"model"`
	Choices []openAIChoice `json:"choices"`
	Usage   *openAIUsage   `json:"usage"`
}

// Generate 调用上游并返回首个 choice。所有错误都以 *Error 返回。
func (c *OpenAICompatible) Generate(ctx context.Context, req *Request) (*Response, error) {
	if req == nil {
		return nil, &Error{Kind: KindBadResponse, Message: "request 不能为空"}
	}
	if c.apiKey == "" || c.baseURL == "" {
		return nil, &Error{Kind: KindNotConfigured, Message: "LLM 未配置 api_key 或 base_url"}
	}
	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = c.model
	}
	if model == "" {
		return nil, &Error{Kind: KindNotConfigured, Message: "LLM 未配置 model"}
	}
	if len(req.Messages) == 0 {
		return nil, &Error{Kind: KindBadResponse, Message: "messages 不能为空"}
	}
	if req.Thinking != nil {
		switch req.Thinking.Type {
		case ThinkingEnabled, ThinkingDisabled:
		default:
			// 非法值必须在发送前拒绝，避免把错误开关当作默认值静默发给上游。
			return nil, &Error{Kind: KindBadResponse, Message: "thinking.type 必须是 enabled 或 disabled"}
		}
	}

	payload := map[string]any{
		"model":       model,
		"messages":    req.Messages,
		"stream":      false,
		"temperature": req.Temperature,
	}
	if req.MaxTokens > 0 {
		payload["max_tokens"] = req.MaxTokens
	}
	if req.JSONMode {
		payload["response_format"] = map[string]string{"type": "json_object"}
	}
	if req.Thinking != nil {
		// DeepSeek 等 Provider 的协议形态：{"thinking":{"type":"disabled"}}。
		// 只在调用方显式设置时出现，nil 不添加该字段。
		payload["thinking"] = map[string]string{"type": string(req.Thinking.Type)}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, &Error{Kind: KindBadResponse, Message: "序列化请求失败", Err: err}
	}

	timeout := req.Timeout
	if timeout <= 0 {
		timeout = c.timeout
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(callCtx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, &Error{Kind: KindBadResponse, Message: "构建 HTTP 请求失败", Err: err}
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	// 注意：Authorization 只在请求头里出现，任何日志与错误信息都不得包含它。
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

	started := time.Now()
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, classifyTransportError(ctx, callCtx, err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	latency := time.Since(started).Milliseconds()
	if readErr != nil {
		return nil, &Error{Kind: KindUpstream, StatusCode: resp.StatusCode, Message: "读取上游响应失败", Err: readErr}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, classifyStatus(resp.StatusCode, raw)
	}

	var parsed openAIResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, &Error{Kind: KindBadResponse, StatusCode: resp.StatusCode, Message: "上游响应不是合法 JSON", Err: err}
	}
	if len(parsed.Choices) == 0 {
		return nil, &Error{Kind: KindEmptyResponse, StatusCode: resp.StatusCode, Message: "上游响应没有 choices"}
	}
	content := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if content == "" {
		return nil, &Error{Kind: KindEmptyResponse, StatusCode: resp.StatusCode, Message: "上游响应内容为空"}
	}

	out := &Response{
		Content:      content,
		Model:        parsed.Model,
		FinishReason: parsed.Choices[0].FinishReason,
		LatencyMS:    latency,
	}
	if out.Model == "" {
		out.Model = model
	}
	if parsed.Usage != nil {
		p, cpl, total := parsed.Usage.PromptTokens, parsed.Usage.CompletionTokens, parsed.Usage.TotalTokens
		out.Usage = Usage{PromptTokens: &p, CompletionTokens: &cpl, TotalTokens: &total}
	}
	return out, nil
}

// classifyTransportError 区分超时、主动取消与连接失败。
func classifyTransportError(parent, callCtx context.Context, err error) error {
	if parent.Err() != nil {
		return &Error{Kind: KindCanceled, Message: "调用已取消", Err: err}
	}
	if errors.Is(callCtx.Err(), context.DeadlineExceeded) {
		return &Error{Kind: KindTimeout, Message: "调用上游超时", Err: err}
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return &Error{Kind: KindTimeout, Message: "调用上游超时", Err: err}
	}
	return &Error{Kind: KindUpstream, Message: "连接上游失败", Err: err}
}

// providerError 只取上游错误里的 message/code，且截断，避免把整段响应写进日志。
type providerError struct {
	Error struct {
		Message string `json:"message"`
		Code    any    `json:"code"`
		Type    string `json:"type"`
	} `json:"error"`
}

var secretPattern = regexp.MustCompile(`sk-[A-Za-z0-9_\-]{8,}`)

// classifyStatus 把 HTTP 状态映射成错误分类。
func classifyStatus(status int, raw []byte) error {
	detail := ""
	var pe providerError
	if err := json.Unmarshal(raw, &pe); err == nil && pe.Error.Message != "" {
		detail = pe.Error.Message
	}
	detail = truncateRunes(secretPattern.ReplaceAllString(strings.TrimSpace(detail), "sk-***"), 200)

	kind := KindBadResponse
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		kind = KindAuth
	case status == http.StatusTooManyRequests:
		kind = KindRateLimited
	case status >= 500:
		kind = KindUpstream
	}
	if detail == "" {
		detail = http.StatusText(status)
	}
	return &Error{Kind: kind, StatusCode: status, Message: detail}
}

func truncateRunes(s string, limit int) string {
	rs := []rune(s)
	if len(rs) <= limit {
		return s
	}
	return string(rs[:limit]) + "…"
}
