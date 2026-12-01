package llm

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func mockRequest(userText string) *Request {
	return &Request{Model: "any", Messages: []Message{
		{Role: RoleSystem, Content: SystemPromptForTest()},
		{Role: RoleUser, Content: userText},
	}}
}

// SystemPromptForTest 只是占位：mock 只解析最后一条 user 消息。
func SystemPromptForTest() string { return "system" }

type mockPayload struct {
	Answer    string `json:"answer"`
	Citations []struct {
		ChunkID uint64 `json:"chunk_id"`
		Reason  string `json:"reason"`
	} `json:"citations"`
	InsufficientEvidence bool `json:"insufficient_evidence"`
}

func decodeMock(t *testing.T, raw string) mockPayload {
	t.Helper()
	var out mockPayload
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("mock 输出不是合法 JSON: %v raw=%s", err, raw)
	}
	return out
}

func TestMockNoChunkMeansInsufficient(t *testing.T) {
	m := NewMock()
	resp, err := m.Generate(context.Background(), mockRequest("用户问题：如何降血压？\n\n可用知识资料（空）"))
	if err != nil {
		t.Fatalf("mock 生成失败: %v", err)
	}
	if resp.Model != "mock-health-qa" || m.Name() != "mock-health-qa" {
		t.Fatalf("模型名错误: %q", resp.Model)
	}
	payload := decodeMock(t, resp.Content)
	if !payload.InsufficientEvidence {
		t.Fatalf("无片段时必须标记资料不足: %+v", payload)
	}
	if len(payload.Citations) != 0 {
		t.Fatalf("无片段时不得给出引用: %+v", payload.Citations)
	}
	if payload.Answer == "" {
		t.Fatalf("answer 不能为空")
	}
}

func TestMockCitesChunksInOrderWithDedupAndLimit(t *testing.T) {
	text := "[知识片段 K1] chunk_id=11 document_id=1\n标题：高血压\n来源：公开资料\n内容：\n高血压患者应规律运动，避免剧烈运动。\n\n" +
		"[知识片段 K2] chunk_id=11 document_id=1\n内容：\n重复的片段\n\n" +
		"[知识片段 K3] chunk_id=12 document_id=2\n内容：\n低盐饮食有助于控制血压。\n\n" +
		"[知识片段 K4] chunk_id=13 document_id=3\n内容：\n第三个片段"
	m := NewMock()
	resp, err := m.Generate(context.Background(), mockRequest(text))
	if err != nil {
		t.Fatalf("mock 生成失败: %v", err)
	}
	payload := decodeMock(t, resp.Content)
	if payload.InsufficientEvidence {
		t.Fatalf("有片段时不应标记资料不足")
	}
	if len(payload.Citations) != 2 {
		t.Fatalf("最多引用 2 条且去重，实际 %+v", payload.Citations)
	}
	if payload.Citations[0].ChunkID != 11 || payload.Citations[1].ChunkID != 12 {
		t.Fatalf("引用顺序错误: %+v", payload.Citations)
	}
	for _, c := range payload.Citations {
		if c.Reason == "" {
			t.Fatalf("引用理由不能为空: %+v", c)
		}
	}
}

func TestMockCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewMock().Generate(ctx, mockRequest("chunk_id=11")); KindOf(err) != KindCanceled {
		t.Fatalf("应为 canceled，实际 %v", err)
	}
}

func TestMockRejectsEmptyRequest(t *testing.T) {
	if _, err := NewMock().Generate(context.Background(), nil); KindOf(err) != KindBadResponse {
		t.Fatalf("nil 请求应为 bad_response，实际 %v", err)
	}
	if _, err := NewMock().Generate(context.Background(), &Request{}); KindOf(err) != KindBadResponse {
		t.Fatalf("空 messages 应为 bad_response，实际 %v", err)
	}
}

func TestParseUintRejectsZeroAndNonDigit(t *testing.T) {
	if _, err := parseUint("0"); err == nil {
		t.Fatalf("chunk_id=0 应被拒绝")
	}
	if _, err := parseUint("1a"); err == nil {
		t.Fatalf("非数字应被拒绝")
	}
	if v, err := parseUint("42"); err != nil || v != 42 {
		t.Fatalf("合法数字解析失败: %v %d", err, v)
	}
}

func TestMockAnswerPrefixIsProductSafe(t *testing.T) {
	m := NewMock()
	resp, err := m.Generate(context.Background(), mockRequest("[知识片段 K1] chunk_id=11 document_id=1\n标题：高血压\n来源：公开资料\n内容：\n低盐饮食有助于控制血压。"))
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Answer string `json:"answer"`
	}
	if err := json.Unmarshal([]byte(resp.Content), &payload); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(payload.Answer, "问安演示回答") {
		t.Fatalf("Mock 前缀必须明确演示性质: %s", payload.Answer)
	}
	if strings.Contains(payload.Answer, "DeepSeek") {
		t.Fatalf("普通用户可见文本不得出现供应商名: %s", payload.Answer)
	}
}
