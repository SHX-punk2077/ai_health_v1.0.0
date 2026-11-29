package llm

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

// TestGenerateThinkingPayload 检查实际发出的 HTTP 请求体：
// Thinking 非 nil 时必须序列化为 {"thinking":{"type":...}}，nil 时必须完全省略。
func TestGenerateThinkingPayload(t *testing.T) {
	okBody := `{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}]}`
	cases := []struct {
		name        string
		thinking    *ThinkingConfig
		wantPresent bool
		wantType    string
	}{
		{name: "disabled", thinking: &ThinkingConfig{Type: ThinkingDisabled}, wantPresent: true, wantType: "disabled"},
		{name: "enabled", thinking: &ThinkingConfig{Type: ThinkingEnabled}, wantPresent: true, wantType: "enabled"},
		{name: "nil_omits_field", thinking: nil, wantPresent: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cs := newCaptureServer(t, http.StatusOK, okBody)
			c := newTestClient(t, cs.URL)

			if _, err := c.Generate(context.Background(), &Request{
				Messages:    []Message{{Role: RoleUser, Content: "你好"}},
				Temperature: 0.3,
				MaxTokens:   512,
				JSONMode:    true,
				Thinking:    tc.thinking,
			}); err != nil {
				t.Fatalf("生成失败: %v", err)
			}
			if cs.callCount != 1 {
				t.Fatalf("请求次数=%d, want 1", cs.callCount)
			}

			rawThinking, present := cs.gotBody["thinking"]
			if present != tc.wantPresent {
				t.Fatalf("thinking 是否存在=%v, want %v; body=%v", present, tc.wantPresent, cs.gotBody)
			}
			if tc.wantPresent {
				obj, ok := rawThinking.(map[string]any)
				if !ok {
					t.Fatalf("thinking 必须是对象，实际类型 %T 值 %v", rawThinking, rawThinking)
				}
				if len(obj) != 1 {
					t.Fatalf("thinking 只能包含 type 一个键，实际 %v", obj)
				}
				if obj["type"] != tc.wantType {
					t.Fatalf("thinking.type=%v, want %q", obj["type"], tc.wantType)
				}
				if _, isBool := rawThinking.(bool); isBool {
					t.Fatalf("thinking 不能序列化为布尔值: %v", rawThinking)
				}
			}

			// 其他既有字段必须保持原样，避免 thinking 改动影响正常请求。
			if got := cs.gotBody["model"]; got != "test-model" {
				t.Fatalf("model=%v, want test-model", got)
			}
			if got := cs.gotBody["stream"]; got != false {
				t.Fatalf("stream=%v, want false", got)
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
				t.Fatalf("messages=%v", cs.gotBody["messages"])
			}
			first, ok := msgs[0].(map[string]any)
			if !ok || first["role"] != "user" || first["content"] != "你好" {
				t.Fatalf("messages[0]=%v", msgs[0])
			}
		})
	}
}

// TestGenerateRejectsUnknownThinkingType 检查非法开关在发送前被拒绝，而不是静默带上游。
func TestGenerateRejectsUnknownThinkingType(t *testing.T) {
	cs := newCaptureServer(t, http.StatusOK, `{"choices":[{"message":{"content":"ok"}}]}`)
	c := newTestClient(t, cs.URL)

	_, err := c.Generate(context.Background(), &Request{
		Messages: []Message{{Role: RoleUser, Content: "hi"}},
		Thinking: &ThinkingConfig{Type: "off"},
	})
	if err == nil {
		t.Fatal("非法 thinking.type 应报错")
	}
	if KindOf(err) != KindBadResponse {
		t.Fatalf("kind=%v, want %v", KindOf(err), KindBadResponse)
	}
	var llmErr *Error
	if !errors.As(err, &llmErr) || llmErr.Kind != KindBadResponse {
		t.Fatalf("err=%v, want *Error{Kind:%v}", err, KindBadResponse)
	}
	if cs.callCount != 0 {
		t.Fatalf("非法 thinking 仍发出了 %d 次请求", cs.callCount)
	}
}
