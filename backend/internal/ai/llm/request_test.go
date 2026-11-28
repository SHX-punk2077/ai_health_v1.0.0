package llm

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

// TestBuildChatRequest 覆盖 ST-1：构造器原样传递六个字段，并强制 Thinking disabled。
func TestBuildChatRequest(t *testing.T) {
	messages := []Message{
		{Role: RoleSystem, Content: "system"},
		{Role: RoleUser, Content: "你好"},
	}
	req := BuildChatRequest("deepseek-flash", messages, 0.3, 512, 3*time.Second, true)
	if req == nil {
		t.Fatal("BuildChatRequest 返回 nil")
	}
	if req.Model != "deepseek-flash" {
		t.Fatalf("Model=%q, want deepseek-flash", req.Model)
	}
	if len(req.Messages) != len(messages) || req.Messages[0] != messages[0] || req.Messages[1] != messages[1] {
		t.Fatalf("Messages 未原样传递: %+v", req.Messages)
	}
	if req.Temperature != 0.3 {
		t.Fatalf("Temperature=%v, want 0.3", req.Temperature)
	}
	if req.MaxTokens != 512 {
		t.Fatalf("MaxTokens=%d, want 512", req.MaxTokens)
	}
	if req.Timeout != 3*time.Second {
		t.Fatalf("Timeout=%s, want 3s", req.Timeout)
	}
	if !req.JSONMode {
		t.Fatal("JSONMode=false, want true")
	}
	if req.Thinking == nil {
		t.Fatal("Thinking 不能为 nil：必须显式 disabled")
	}
	if req.Thinking.Type != ThinkingDisabled {
		t.Fatalf("Thinking.Type=%q, want %q", req.Thinking.Type, ThinkingDisabled)
	}
}

// TestBuildChatRequestThinkingPayload 覆盖 ST-2：
// 经真实 OpenAI-compatible 序列化链，确认最终 wire JSON 显式携带 thinking.type=disabled，
// 且模型名、路径与既有字段不被构造器改变。仅连本机 httptest。
func TestBuildChatRequestThinkingPayload(t *testing.T) {
	const answerBody = `{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}]}`
	cs := newCaptureServer(t, 200, answerBody)
	c := NewOpenAICompatible(OpenAIOptions{
		BaseURL:  cs.URL,
		APIKey:   "sk-dummy-thinking-payload-0001",
		Model:    "deepseek-flash",
		Provider: "deepseek",
		Timeout:  2 * time.Second,
	})

	messages := []Message{{Role: RoleUser, Content: "你好"}}
	req := BuildChatRequest("deepseek-flash", messages, 0.3, 512, 2*time.Second, true)
	resp, err := c.Generate(context.Background(), req)
	if err != nil {
		t.Fatalf("Generate 失败: %v", err)
	}
	if resp == nil || resp.Content != "ok" {
		t.Fatalf("响应异常: %+v", resp)
	}
	if cs.callCount != 1 {
		t.Fatalf("请求次数=%d, want 1", cs.callCount)
	}
	if cs.gotPath != "/chat/completions" {
		t.Fatalf("请求路径=%q, want /chat/completions（不得带 /v1）", cs.gotPath)
	}
	if strings.Contains(cs.gotPath, "/v1") {
		t.Fatalf("请求路径不得包含 /v1: %q", cs.gotPath)
	}

	rawThinking, present := cs.gotBody["thinking"]
	if !present {
		t.Fatalf("wire JSON 缺失 thinking 字段: %v", cs.gotBody)
	}
	obj, ok := rawThinking.(map[string]any)
	if !ok {
		t.Fatalf("thinking 必须是对象，实际 %T=%v", rawThinking, rawThinking)
	}
	if len(obj) != 1 {
		t.Fatalf("thinking 只能包含 type 一个键: %v", obj)
	}
	if obj["type"] != "disabled" {
		t.Fatalf("thinking.type=%v, want disabled", obj["type"])
	}
	if got := cs.gotBody["stream"]; got != false {
		t.Fatalf("stream=%v, want false", got)
	}
	if got := cs.gotBody["model"]; got != "deepseek-flash" {
		t.Fatalf("model=%v, want deepseek-flash", got)
	}
	if got := cs.gotBody["temperature"]; got != 0.3 {
		t.Fatalf("temperature=%v, want 0.3", got)
	}
	if got := cs.gotBody["max_tokens"]; got != float64(512) {
		t.Fatalf("max_tokens=%v, want 512", got)
	}
	rf, ok := cs.gotBody["response_format"].(map[string]any)
	if !ok || rf["type"] != "json_object" {
		t.Fatalf("response_format=%v, want {type:json_object}", cs.gotBody["response_format"])
	}
	msgs, ok := cs.gotBody["messages"].([]any)
	if !ok || len(msgs) != 1 {
		t.Fatalf("messages=%v, want 1 条", cs.gotBody["messages"])
	}

	// ST-2 失败路径：上游 500 只发一次请求（本层不重试），错误归类为 upstream，
	// 且失败请求同样携带 thinking.type=disabled。
	t.Run("上游 500 单次请求", func(t *testing.T) {
		failCS := newCaptureServer(t, http.StatusInternalServerError, `{"error":{"message":"boom"}}`)
		failClient := NewOpenAICompatible(OpenAIOptions{
			BaseURL:  failCS.URL,
			APIKey:   "sk-dummy-thinking-payload-0001",
			Model:    "deepseek-flash",
			Provider: "deepseek",
			Timeout:  2 * time.Second,
		})
		_, err := failClient.Generate(context.Background(),
			BuildChatRequest("deepseek-flash", messages, 0.3, 512, 2*time.Second, true))
		if err == nil {
			t.Fatal("上游 500 应返回错误")
		}
		var llmErr *Error
		if !errors.As(err, &llmErr) {
			t.Fatalf("错误类型=%T, want *Error", err)
		}
		if llmErr.Kind != KindUpstream || llmErr.StatusCode != http.StatusInternalServerError {
			t.Fatalf("kind=%v status=%d, want %v/500", llmErr.Kind, llmErr.StatusCode, KindUpstream)
		}
		if failCS.callCount != 1 {
			t.Fatalf("请求次数=%d, want 1（客户端层不重试）", failCS.callCount)
		}
		obj, ok := failCS.gotBody["thinking"].(map[string]any)
		if !ok || obj["type"] != "disabled" {
			t.Fatalf("失败路径 thinking 必须 disabled: %v", failCS.gotBody["thinking"])
		}
	})
}
