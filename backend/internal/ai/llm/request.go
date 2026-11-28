package llm

import "time"

// BuildChatRequest 构造生产对话请求。
// 生产代码只能通过本函数构造 llm.Request；Thinking 无条件固定为 disabled，
// 不提供配置项、环境变量或参数旁路。
func BuildChatRequest(
	model string,
	messages []Message,
	temperature float32,
	maxTokens int,
	timeout time.Duration,
	jsonMode bool,
) *Request {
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
