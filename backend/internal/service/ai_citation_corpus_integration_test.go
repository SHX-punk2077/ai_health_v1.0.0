package service_test

import (
	"context"
	"strings"
	"testing"

	"ai_health/internal/ai/llm"
	"ai_health/internal/dto/request"
	"ai_health/internal/model/entity"
	"ai_health/internal/repository"
)

// PHASE16-FINAL / U4：真实知识语料 + Fake LLM 的端到端引用一致性验证。
// 仅使用 AIH_TEST_MYSQL_DSN 指向的一次性测试库；未设置时跳过。

const (
	integrationLipidChunk0 = `血脂是血液中胆固醇、甘油三酯和类脂的总称，临床常查的血脂四项是总胆固醇（TC）、甘油三酯（TG）、高密度脂蛋白胆固醇（HDL-C）和低密度脂蛋白胆固醇（LDL-C）。TC 是血液中各脂蛋白所含胆固醇的总和；TG 主要存在于乳糜微粒和极低密度脂蛋白中，受饮食和生活方式影响较大；HDL-C 参与把胆固醇从外周组织运回肝脏，常被称为“好胆固醇”；LDL-C 是低密度脂蛋白中的胆固醇，水平升高是动脉粥样硬化性心血管疾病（ASCVD）的重要致病性危险因素，也是血脂干预的首要靶点。`
	integrationLipidChunk3 = `血脂检测通常包括 TC、TG、HDL-C、LDL-C，必要时加测脂蛋白(a)等。检测前建议禁食 8 至 12 小时（非空腹血脂测定除外），可少量饮水；采血前 24 小时避免剧烈运动，近 2 周保持日常饮食和稳定体重。TC 也可用非空腹标本检测；若非空腹血清 TG 达到 4.52 mmol/L，需要采集空腹标本复查。首次发现血脂异常，建议间隔 1 至 2 周复查，两次差异小于 15% 时可取平均值作为基线。筛查方面，40 岁以下成年人每 2 至 5 年检测 1 次，40 岁及以上成年人每年至少 1 次，高危人群按医生要求个体化检测。`
)

func seedLipidCorpusDoc(t *testing.T, repo *repository.KnowledgeRepo) (*entity.KnowledgeDocument, []entity.KnowledgeChunk) {
	t.Helper()
	sourceName := "中国血脂管理指南（2023年）；成人高脂血症食养指南（2023年版）"
	sourceURL := "https://csc.cma.org.cn/art/2023/3/28/art_619_50122.html"
	bodies := []string{integrationLipidChunk0, integrationLipidChunk3}
	doc := &entity.KnowledgeDocument{
		DocKey:       "public-blood-lipid",
		Title:        "血脂异常与动脉粥样硬化",
		Category:     "disease",
		SourceType:   "guideline",
		SourceName:   &sourceName,
		SourceURL:    &sourceURL,
		ContentHash:  hashOf(strings.Join(bodies, "")),
		Version:      1,
		Status:       entity.KnowledgeDocumentStatusActive,
		ReviewStatus: entity.KnowledgeReviewApproved,
		Visibility:   entity.KnowledgeVisibilityPublic,
		ChunkCount:   uint32(len(bodies)),
	}
	if err := repo.CreateDocument(context.Background(), doc); err != nil {
		t.Fatalf("创建真实语料文档失败: %v", err)
	}
	list := make([]entity.KnowledgeChunk, 0, len(bodies))
	for i, body := range bodies {
		list = append(list, entity.KnowledgeChunk{
			DocumentID:      doc.ID,
			DocumentVersion: 1,
			ChunkIndex:      uint32(i * 3), // 对应真实语料的 chunk_index 0 与 3
			Content:         body,
			ContentHash:     hashOf(body),
			TokenCount:      uint32(len([]rune(body))),
			Status:          entity.KnowledgeChunkStatusActive,
		})
	}
	if err := repo.CreateChunks(context.Background(), list); err != nil {
		t.Fatalf("创建真实语料切片失败: %v", err)
	}
	return doc, list
}

func TestAIChatCitationMatchesRealCorpusEndToEnd(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-corpus-citation")
	doc, chunks := seedLipidCorpusDoc(t, env.knowledge)
	env.retriever.result = retrievalOf(itemOf(*doc, chunks[0], 1), itemOf(*doc, chunks[1], 2))
	env.model.fn = func(*llm.Request) (*llm.Response, error) {
		// 有效引用 + 重复引用 + 不存在的切片：只允许保留有效且去重后的一条。
		return modelAnswerJSON(chunks[0].ID, chunks[0].ID, 999999), nil
	}

	answer, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "血脂检查前要空腹多久？"})
	if err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if answer.Mode != "model" || answer.EvidenceStatus != "cited" {
		t.Fatalf("模式/证据状态错误: mode=%s status=%s", answer.Mode, answer.EvidenceStatus)
	}
	if len(answer.Citations) != 1 {
		t.Fatalf("引用应去重并丢弃未知切片，实际 %+v", answer.Citations)
	}
	c := answer.Citations[0]
	if c.ChunkID != chunks[0].ID || c.DocumentID != doc.ID {
		t.Fatalf("引用未对应实际检索到的切片: %+v", c)
	}
	if c.DocumentKey != "public-blood-lipid" || c.ChunkIndex != 0 {
		t.Fatalf("docKey/chunkIndex 映射错误: %+v", c)
	}
	if c.DocumentTitle != doc.Title || c.SourceName != *doc.SourceName || c.SourceURL != *doc.SourceURL {
		t.Fatalf("引用来源未取自数据库文档记录: %+v", c)
	}
	if !strings.HasPrefix(integrationLipidChunk0, strings.TrimSuffix(c.Snippet, "…")) {
		t.Fatalf("引用摘要与真实切片正文不一致: %q", c.Snippet)
	}
}

func TestAIChatDropsFabricatedCitations(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-corpus-fabricated")
	doc, chunks := seedLipidCorpusDoc(t, env.knowledge)
	env.retriever.result = retrievalOf(itemOf(*doc, chunks[0], 1))
	env.model.fn = func(*llm.Request) (*llm.Response, error) {
		return modelAnswerJSON(999999), nil
	}

	answer, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "血脂四项包括哪些指标？"})
	if err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if len(answer.Citations) != 0 {
		t.Fatalf("未知 chunkId 不得生成引用: %+v", answer.Citations)
	}
	if answer.EvidenceStatus != "no_citation" {
		t.Fatalf("证据状态应为 no_citation，实际 %s", answer.EvidenceStatus)
	}
}

func TestAIChatNoEvidenceDoesNotCallModel(t *testing.T) {
	env := newAIEnv(t)
	uid := seedAIUser(t, env.db, "ai-corpus-noevidence")
	seedLipidCorpusDoc(t, env.knowledge)
	env.retriever.result = retrievalOf()
	env.model.fn = func(*llm.Request) (*llm.Response, error) {
		t.Fatal("无证据时不得调用模型")
		return nil, nil
	}

	answer, err := env.svc.Chat(context.Background(), uid, &request.ChatReq{Message: "汽车轮胎多久更换？"})
	if err != nil {
		t.Fatalf("问答失败: %v", err)
	}
	if answer.Mode != "no_evidence" || !answer.InsufficientEvidence || len(answer.Citations) != 0 || answer.Model != "" {
		t.Fatalf("无证据降级不符合契约: %+v", answer)
	}
	if env.model.calls != 0 {
		t.Fatalf("无证据时模型调用次数=%d, want 0", env.model.calls)
	}
}
