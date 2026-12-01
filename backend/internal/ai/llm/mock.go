package llm

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
)

// Mock 是离线开发与集成测试用的 Provider：不联网、无密钥、结果确定。
// 它不生成医学内容，只把 Prompt 里实际出现的知识片段回显出来，
// 目的有两个：让 /api/v1/ai/chat 在没有真实 Key 的环境里也能跑通闭环；
// 让引用校验链路（模型输出 chunk_id → Go 侧比对检索结果）能被真实 HTTP 联调覆盖。
type Mock struct {
	model string
}

// NewMock 创建 mock Provider。
func NewMock() *Mock { return &Mock{model: "mock-health-qa"} }

// Name 返回 mock 模型名。
func (m *Mock) Name() string { return m.model }

var (
	mockChunkIDPattern = regexp.MustCompile(`chunk_id=(\d+)`)
	mockContentPattern = regexp.MustCompile(`(?s)内容：\s*(.+?)(?:\n\n|\z)`)
)

// Generate 返回符合问答契约的 JSON。
func (m *Mock) Generate(ctx context.Context, req *Request) (*Response, error) {
	if err := ctx.Err(); err != nil {
		return nil, &Error{Kind: KindCanceled, Message: "调用已取消", Err: err}
	}
	if req == nil || len(req.Messages) == 0 {
		return nil, &Error{Kind: KindBadResponse, Message: "messages 不能为空"}
	}

	var ctxText strings.Builder
	for _, msg := range req.Messages {
		if msg.Role == RoleUser {
			ctxText.Reset()
			ctxText.WriteString(msg.Content)
		}
	}
	text := ctxText.String()

	ids := make([]uint64, 0, 2)
	seen := map[uint64]struct{}{}
	for _, match := range mockChunkIDPattern.FindAllStringSubmatch(text, -1) {
		id, err := parseUint(match[1])
		if err != nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
		if len(ids) == 2 {
			break
		}
	}

	answer := "根据当前公开健康知识库，暂未找到与该问题直接相关的资料，无法给出可靠回答。"
	if len(ids) > 0 {
		snippet := ""
		if match := mockContentPattern.FindStringSubmatch(text); len(match) == 2 {
			snippet = strings.TrimSpace(match[1])
		}
		answer = "（问安演示回答，未调用真实在线模型）根据知识库资料："
		if snippet != "" {
			answer += truncateRunes(snippet, 160)
		} else {
			answer += "已检索到相关资料，请以知识库原文为准。"
		}
	}

	citations := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		citations = append(citations, map[string]any{
			"chunk_id": id,
			"reason":   "mock：该片段出现在本次上下文中",
		})
	}
	payload := map[string]any{
		"answer":                answer,
		"citations":             citations,
		"insufficient_evidence": len(ids) == 0,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, &Error{Kind: KindBadResponse, Message: "mock 序列化失败", Err: err}
	}
	return &Response{Content: string(encoded), Model: m.model, FinishReason: "stop"}, nil
}

func parseUint(s string) (uint64, error) {
	var v uint64
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, errInvalidNumber
		}
		v = v*10 + uint64(r-'0')
	}
	if v == 0 {
		return 0, errInvalidNumber
	}
	return v, nil
}

func truncateRunes(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit]) + "…"
}

type mockError string

func (e mockError) Error() string { return string(e) }

const errInvalidNumber = mockError("invalid number")
