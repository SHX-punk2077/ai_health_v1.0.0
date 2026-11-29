// Package llm 封装后端对 LLM Provider 的调用。
//
// 第六阶段 Step 4 的约束：
//   - Provider 统一走 OpenAI 兼容的 /chat/completions，换厂商只换配置；
//   - API Key 只从配置（最终来自环境变量）读取，绝不写进日志、响应或 Python Sidecar；
//   - 所有错误都归类成 Kind，上层据此映射稳定错误码，且不向上游细节泄露密钥。
package llm

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Role 消息角色，与 OpenAI 协议一致。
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
	// KindAccounting 表示调用计数/记账失败（Reserve 被拒或 Complete 失败）。
	// 这是本地安全闸门，不是上游错误：绝不可重试，也不能当作可用回答继续后续调用。
	KindAccounting Kind = "accounting"
	// KindQuota 表示预算额度已耗尽；与普通账本故障区分，且始终不可重试。
	KindQuota Kind = "quota_exceeded"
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
