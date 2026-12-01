// Package llm 定义后端生成接口、Mock 客户端和调用保护层使用的请求/错误类型。
// 问安离线问答通过本地 RAG 与规则/模板回答，不依赖远程 Provider。
package llm

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Role 是生成请求中的消息角色。
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message 一条对话消息。
type Message struct {
	Role    Role   `json:"role"`
	Content string `json:"content"`
}

// ThinkingType 表示支持 thinking 的 Provider（如 DeepSeek）的模式开关。
type ThinkingType string

const (
	// ThinkingEnabled 显式启用 thinking。
	ThinkingEnabled ThinkingType = "enabled"
	// ThinkingDisabled 显式关闭 thinking。
	ThinkingDisabled ThinkingType = "disabled"
)

// ThinkingConfig 可选的 thinking 配置。Request.Thinking 为 nil 时不发送该字段，
// 由 Provider 使用自身默认行为；非 nil 时必须显式给出 enabled 或 disabled。
type ThinkingConfig struct {
	Type ThinkingType
}

// Request 一次生成请求。零值字段由客户端按配置补齐。
type Request struct {
	Model       string
	Messages    []Message
	Temperature float32
	MaxTokens   int
	Timeout     time.Duration
	// JSONMode 要求上游返回单个 JSON 对象（response_format=json_object）。
	// 并非所有 OpenAI 兼容服务都支持；不支持时上游会报 400，由调用方退回文本解析。
	JSONMode bool
	// Thinking 是可选 thinking 开关。nil 表示不发送该字段、沿用 Provider 默认行为；
	// 非 nil 时只有 enabled / disabled 两个合法值，其他值在发送前拒绝。
	Thinking *ThinkingConfig
}

// Usage token 用量。Provider 不返回时为 nil —— 不允许用 0 冒充「没有消耗」。
type Usage struct {
	PromptTokens     *int
	CompletionTokens *int
	TotalTokens      *int
}

// Response 一次生成结果。
type Response struct {
	Content      string
	Model        string
	Usage        Usage
	FinishReason string
	LatencyMS    int64
}

// Client 是所有 Provider 的统一入口。
type Client interface {
	Generate(ctx context.Context, req *Request) (*Response, error)
	Name() string
}

// BuildChatRequest 统一构造服务层使用的生成请求。
func BuildChatRequest(model string, messages []Message, temperature float32, maxTokens int, timeout time.Duration, jsonMode bool) *Request {
	return &Request{
		Model:       model,
		Messages:    messages,
		Temperature: temperature,
		MaxTokens:   maxTokens,
		Timeout:     timeout,
		JSONMode:    jsonMode,
		Thinking:    &ThinkingConfig{Type: ThinkingDisabled},
	}
}

// Kind 错误分类。
type Kind string

const (
	// KindNotConfigured 表示 api_key / base_url / model 缺失，属于部署问题，不是用户问题。
	KindNotConfigured Kind = "not_configured"
	KindTimeout       Kind = "timeout"
	KindCanceled      Kind = "canceled"
	// KindAuth 表示上游 401/403：密钥无效或过期，需要运维介入，但不能把密钥写进日志。
	KindAuth        Kind = "auth"
	KindRateLimited Kind = "rate_limited"
	// KindUpstream 覆盖 5xx 与连接失败。
	KindUpstream      Kind = "upstream"
	KindEmptyResponse Kind = "empty_response"
	KindBadResponse   Kind = "bad_response"
)

// Error 统一错误类型。Message 只保留可对外说明的摘要，不含请求头与密钥。
type Error struct {
	Kind       Kind
	StatusCode int
	Message    string
	Err        error
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	msg := fmt.Sprintf("llm: %s", e.Kind)
	if e.StatusCode > 0 {
		msg += fmt.Sprintf(" (status=%d)", e.StatusCode)
	}
	if e.Message != "" {
		msg += ": " + e.Message
	}
	return msg
}

// Unwrap 保留底层错误，方便上层用 errors.Is 判断 context 超时。
func (e *Error) Unwrap() error { return e.Err }

// KindOf 返回错误分类；非本包错误一律归为 upstream，避免把未知错误当成功。
func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return KindUpstream
}

// IsRetryable 判断是否值得重试：限流与 5xx 可重试；鉴权、配置、超时、空响应不重试。
func IsRetryable(err error) bool {
	switch KindOf(err) {
	case KindRateLimited, KindUpstream:
		return true
	}
	return false
}
