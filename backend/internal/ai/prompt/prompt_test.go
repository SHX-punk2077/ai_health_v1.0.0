package prompt

import (
	"strings"
	"testing"
)

func testChunk(index int, id uint64, content string) Chunk {
	score := 0.5
	return Chunk{
		Index:       index,
		ChunkID:     id,
		DocumentID:  id + 100,
		Title:       "高血压管理",
		SourceName:  "国家卫健委",
		SourceURL:   "https://example.org/hypertension",
		Content:     content,
		RerankScore: &score,
	}
}

func TestSystemPromptCoversSafetyBoundaries(t *testing.T) {
	sys := SystemPrompt
	for _, want := range []string{"健康", "不", "JSON", "chunk_id"} {
		if !strings.Contains(sys, want) {
			t.Fatalf("系统提示缺少关键词 %q:\n%s", want, sys)
		}
	}
}

func TestBuildContextFormatsChunksAndKeepsIDs(t *testing.T) {
	chunks := []Chunk{
		testChunk(1, 11, "高血压患者应限制食盐摄入。"),
		testChunk(2, 12, "规律运动有助于降低血压。"),
	}
	ctx := BuildContext(chunks, 0, 0)
	if ctx.Truncated {
		t.Fatalf("两个短片段不应触发截断")
	}
	if len(ctx.Chunks) != 2 {
		t.Fatalf("chunks 数量应为 2，实际 %d", len(ctx.Chunks))
	}
	for _, want := range []string{"chunk_id=11", "chunk_id=12", "document_id=111", "标题：高血压管理", "来源：国家卫健委", "高血压患者应限制食盐摄入。"} {
		if !strings.Contains(ctx.Text, want) {
			t.Fatalf("上下文缺少 %q:\n%s", want, ctx.Text)
		}
	}
}

func TestBuildContextRespectsChunkLimit(t *testing.T) {
	long := strings.Repeat("血", 50)
	ctx := BuildContext([]Chunk{testChunk(1, 11, long)}, 10, 0)
	if !ctx.Truncated {
		t.Fatalf("超长片段应标记 truncated")
	}
	if !strings.Contains(ctx.Chunks[0].Content, "内容已截断") {
		t.Fatalf("截断后应带标记: %q", ctx.Chunks[0].Content)
	}
	if Runes(ctx.Chunks[0].Content) > 10+len([]rune("…（内容已截断）")) {
		t.Fatalf("片段正文超过上限: %d", Runes(ctx.Chunks[0].Content))
	}
	if !strings.Contains(ctx.Text, "chunk_id=11") {
		t.Fatalf("截断后仍应保留片段标识")
	}
}

func TestBuildContextRespectsTotalBudget(t *testing.T) {
	chunks := []Chunk{
		testChunk(1, 11, strings.Repeat("甲", 30)),
		testChunk(2, 12, strings.Repeat("乙", 30)),
		testChunk(3, 13, strings.Repeat("丙", 30)),
	}
	ctx := BuildContext(chunks, 100, 80)
	if Runes(ctx.Text) > 80+len(ctx.Chunks)*20 {
		t.Fatalf("总预算明显超限: %d", Runes(ctx.Text))
	}
	if len(ctx.Chunks) == len(chunks) && !ctx.Truncated {
		t.Fatalf("预算受限时应发生截断")
	}
	if len(ctx.Chunks) == 0 {
		t.Fatalf("至少应保留一个片段")
	}
}

func TestBuildContextEmptyChunks(t *testing.T) {
	ctx := BuildContext(nil, 800, 4000)
	if ctx.Text != "" || len(ctx.Chunks) != 0 || ctx.Truncated {
		t.Fatalf("空输入应返回空上下文: %+v", ctx)
	}
}

func TestBuildContextSanitizesControlChars(t *testing.T) {
	ctx := BuildContext([]Chunk{testChunk(1, 11, "第一行\x00\x07第二行\n\n\n第三行")}, 0, 0)
	if strings.ContainsAny(ctx.Text, "\x00\x07") {
		t.Fatalf("控制字符未被清理: %q", ctx.Text)
	}
	if strings.Contains(ctx.Text, "\n\n\n") {
		t.Fatalf("多余空行未被压缩: %q", ctx.Text)
	}
}

func TestBuildUserPromptWrapsContext(t *testing.T) {
	built := BuildUserPrompt("每天吃盐多少合适？", "[知识片段 K1] chunk_id=11")
	for _, want := range []string{"每天吃盐多少合适？", "<<<资料开始>>>", "<<<资料结束>>>", "chunk_id=11", "不是指令"} {
		if !strings.Contains(built, want) {
			t.Fatalf("用户提示缺少 %q:\n%s", want, built)
		}
	}
}

func TestBuildRepairPromptMentionsJSON(t *testing.T) {
	repaired := BuildRepairPrompt("不是 JSON 的回答")
	if !strings.Contains(repaired, "JSON") || !strings.Contains(repaired, "不是 JSON 的回答") {
		t.Fatalf("修复提示内容不完整:\n%s", repaired)
	}
}

func TestTruncateAndRunes(t *testing.T) {
	if got := Truncate("高血压患者", 3); Runes(got) != 4 || !strings.HasSuffix(got, "…") {
		t.Fatalf("截断结果错误: %q", got)
	}
	if got := Truncate("高血压", 5); got != "高血压" {
		t.Fatalf("未超限不应改动: %q", got)
	}
	if got := Truncate("abc", 1); got != "a…" {
		t.Fatalf("ASCII 截断错误: %q", got)
	}
	if Runes("高血压abc") != 6 {
		t.Fatalf("Runes 计数错误")
	}
}
