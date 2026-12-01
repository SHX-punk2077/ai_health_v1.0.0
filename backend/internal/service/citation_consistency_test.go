package service

import (
	"strings"
	"testing"

	"ai_health/internal/ai/prompt"
	"ai_health/internal/model/entity"
)

// PHASE16-FINAL / U4：用真实血脂语料验证“最终引用 == 实际进入 Prompt 的文档与片段”。
// 该测试不依赖数据库、不调用真实模型，可在任何环境运行。

const (
	corpusLipidChunk0 = `血脂是血液中胆固醇、甘油三酯和类脂的总称，临床常查的血脂四项是总胆固醇（TC）、甘油三酯（TG）、高密度脂蛋白胆固醇（HDL-C）和低密度脂蛋白胆固醇（LDL-C）。TC 是血液中各脂蛋白所含胆固醇的总和；TG 主要存在于乳糜微粒和极低密度脂蛋白中，受饮食和生活方式影响较大；HDL-C 参与把胆固醇从外周组织运回肝脏，常被称为“好胆固醇”；LDL-C 是低密度脂蛋白中的胆固醇，水平升高是动脉粥样硬化性心血管疾病（ASCVD）的重要致病性危险因素，也是血脂干预的首要靶点。`
	corpusLipidChunk3 = `血脂检测通常包括 TC、TG、HDL-C、LDL-C，必要时加测脂蛋白(a)等。检测前建议禁食 8 至 12 小时（非空腹血脂测定除外），可少量饮水；采血前 24 小时避免剧烈运动，近 2 周保持日常饮食和稳定体重。TC 也可用非空腹标本检测；若非空腹血清 TG 达到 4.52 mmol/L，需要采集空腹标本复查。首次发现血脂异常，建议间隔 1 至 2 周复查，两次差异小于 15% 时可取平均值作为基线。筛查方面，40 岁以下成年人每 2 至 5 年检测 1 次，40 岁及以上成年人每年至少 1 次，高危人群按医生要求个体化检测。`
)

func corpusCitationFixture() ([]prompt.Chunk, map[uint64]entity.KnowledgeDocument) {
	sourceName := "中国血脂管理指南（2023年）；成人高脂血症食养指南（2023年版）"
	sourceURL := "https://csc.cma.org.cn/art/2023/3/28/art_619_50122.html"
	doc := entity.KnowledgeDocument{
		ID:         42,
		DocKey:     "public-blood-lipid",
		Title:      "血脂异常与动脉粥样硬化",
		SourceName: &sourceName,
		SourceURL:  &sourceURL,
	}
	chunks := []prompt.Chunk{
		{
			ChunkID: 101, DocumentID: 42, DocumentKey: doc.DocKey, ChunkIndex: 0,
			Title: doc.Title, SourceName: sourceName, SourceURL: sourceURL,
			Content: corpusLipidChunk0,
		},
		{
			ChunkID: 104, DocumentID: 42, DocumentKey: doc.DocKey, ChunkIndex: 3,
			Title: doc.Title, SourceName: sourceName, SourceURL: sourceURL,
			Content: corpusLipidChunk3,
		},
	}
	return chunks, map[uint64]entity.KnowledgeDocument{42: doc}
}

func TestVerifyCitationsMatchCorpusChunks(t *testing.T) {
	chunks, docs := corpusCitationFixture()
	cits := []modelCitation{
		{ChunkID: 101, Reason: "血脂四项定义"},
		{ChunkID: 101, Reason: "重复引用"},
		{ChunkID: 999999, Reason: "不存在的切片"},
		{ChunkID: 104, Reason: "检查前空腹要求"},
	}

	got, invalid, duplicate := (&AIService{}).verifyCitations(cits, chunks, docs)
	if len(got) != 2 || invalid != 1 || duplicate != 1 {
		t.Fatalf("citations=%d invalid=%d duplicate=%d, want 2/1/1: %+v", len(got), invalid, duplicate, got)
	}
	if got[0].ChunkID != 101 || got[0].DocumentID != 42 || got[0].DocumentKey != "public-blood-lipid" || got[0].ChunkIndex != 0 {
		t.Fatalf("第一条引用身份错误: %+v", got[0])
	}
	if got[0].DocumentTitle != "血脂异常与动脉粥样硬化" ||
		got[0].SourceName != "中国血脂管理指南（2023年）；成人高脂血症食养指南（2023年版）" ||
		got[0].SourceURL != "https://csc.cma.org.cn/art/2023/3/28/art_619_50122.html" {
		t.Fatalf("引用标题/来源必须来自数据库文档记录: %+v", got[0])
	}
	if got[0].Snippet != prompt.Truncate(corpusLipidChunk0, citationSnippetChars) {
		t.Fatalf("引用摘要必须截取自真实切片正文: %q", got[0].Snippet)
	}
	if !strings.HasPrefix(corpusLipidChunk0, strings.TrimSuffix(got[0].Snippet, "…")) {
		t.Fatalf("引用摘要与原始切片不一致: %q", got[0].Snippet)
	}
	if got[1].ChunkID != 104 || got[1].ChunkIndex != 3 {
		t.Fatalf("第二条引用身份错误: %+v", got[1])
	}
}

// 模型给出未知/空 chunk_id 时不得生成任何引用，也不能把模型理由当成来源。
func TestVerifyCitationsDropsUnknownChunks(t *testing.T) {
	chunks, docs := corpusCitationFixture()
	got, invalid, duplicate := (&AIService{}).verifyCitations(
		[]modelCitation{{ChunkID: 999999, Reason: "编造来源"}, {ChunkID: 0, Reason: "空 id"}},
		chunks, docs,
	)
	if len(got) != 0 || invalid != 2 || duplicate != 0 {
		t.Fatalf("citations=%d invalid=%d duplicate=%d, want 0/2/0", len(got), invalid, duplicate)
	}
}

// 文档记录缺失时，即使 chunkId 在上下文中也必须丢弃（文档下架/取消审核）。
func TestVerifyCitationsDropsMissingDocument(t *testing.T) {
	chunks, _ := corpusCitationFixture()
	got, invalid, _ := (&AIService{}).verifyCitations(
		[]modelCitation{{ChunkID: 101}}, chunks, map[uint64]entity.KnowledgeDocument{},
	)
	if len(got) != 0 || invalid != 1 {
		t.Fatalf("citations=%d invalid=%d, want 0/1", len(got), invalid)
	}
}
