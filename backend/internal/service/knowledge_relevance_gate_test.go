package service

import (
	"testing"

	"ai_health/internal/model/entity"
	"ai_health/internal/rag"
)

// PHASE16-R1 证据相关性门控（applyRelevanceGate）测试。
// 阈值 0.55 依据项目真实语料实测：相关问题 Top-1 ≥0.61、域外问题 ≤0.41。

func gateTestService(minScore float64) *KnowledgeRetrievalService {
	return &KnowledgeRetrievalService{cfg: RetrievalConfig{MinFaissScore: minScore}}
}

func TestApplyRelevanceGateKeepsRelevantAndDropsIrrelevant(t *testing.T) {
	svc := gateTestService(0.55)
	bm25Rank := 2
	items := []RetrievalItem{
		{ChunkID: 1, DocumentID: 11, FaissScore: 0.70},                                      // 相关（>=0.58，无需佐证）
		{ChunkID: 2, DocumentID: 11, FaissScore: 0.61},                                      // 相关
		{ChunkID: 3, DocumentID: 12, FaissScore: 0.55, Bm25Rank: &bm25Rank, Bm25Score: 1.0}, // 灰区边界：有词法佐证，保留
		{ChunkID: 4, DocumentID: 12, FaissScore: 0.54},                                      // 低于阈值且非双通道领先：丢弃
		{ChunkID: 5, DocumentID: 13, FaissScore: 0.41},                                      // 域外噪声
	}
	kept, dropped := svc.applyRelevanceGate(items)
	if len(kept) != 3 || dropped != 2 {
		t.Fatalf("kept=%d dropped=%d, want 3/2", len(kept), dropped)
	}
	for _, it := range kept {
		if it.ChunkID == 3 && it.Bm25Rank == nil {
			t.Fatalf("灰区保留项必须带词法佐证: %+v", it)
		}
	}
}

// U3：灰区 [0.55,0.58) 单纯语义相近不足以放行，必须有 BM25 词法佐证。
func TestApplyRelevanceGateGrayBandRequiresLexicalCorroboration(t *testing.T) {
	svc := gateTestService(0.55)
	bm25Rank := 3
	items := []RetrievalItem{
		{ChunkID: 1, FaissScore: 0.5687},                                           // 血尿酸：仅语义相近，丢弃
		{ChunkID: 2, FaissScore: 0.5643, Bm25Rank: &bm25Rank, Bm25Score: 3.325263}, // 甘油三酯：有词法佐证，保留
		{ChunkID: 3, FaissScore: 0.5997},                                           // 高于灰区上界，保留
		{ChunkID: 4, FaissScore: 0.5643, Bm25Rank: &bm25Rank, Bm25Score: 0},        // 词法分数为 0，丢弃
	}
	kept, dropped := svc.applyRelevanceGate(items)
	if len(kept) != 2 || dropped != 2 {
		t.Fatalf("kept=%d dropped=%d, want 2/2: %+v", len(kept), dropped, kept)
	}
	if kept[0].ChunkID != 2 || kept[1].ChunkID != 3 {
		t.Fatalf("灰区保留项错误: %+v", kept)
	}
}

// 分数缺失（nil 经 derefFloat 归一为 0）必须 fail-closed，不能当作"无法判断所以放行"。
func TestApplyRelevanceGateDropsMissingScore(t *testing.T) {
	svc := gateTestService(0.55)
	items := []RetrievalItem{
		{ChunkID: 1, DocumentID: 11, FaissScore: 0},
		{ChunkID: 2, DocumentID: 11, FaissScore: 0.8},
	}
	kept, dropped := svc.applyRelevanceGate(items)
	if len(kept) != 1 || kept[0].ChunkID != 2 || dropped != 1 {
		t.Fatalf("kept=%v dropped=%d", kept, dropped)
	}
}

// 全部低于阈值时返回空集合：调用方据此走 no_evidence，不调用模型。
func TestApplyRelevanceGateDropsAll(t *testing.T) {
	svc := gateTestService(0.55)
	items := []RetrievalItem{{ChunkID: 1, FaissScore: 0.30}, {ChunkID: 2, FaissScore: 0.40}}
	kept, dropped := svc.applyRelevanceGate(items)
	if len(kept) != 0 || dropped != 2 {
		t.Fatalf("kept=%d dropped=%d, want 0/2", len(kept), dropped)
	}
}

// 阈值 <=0 表示关闭门控（排障/对照路径），既有调用不受影响。
func TestApplyRelevanceGateDisabledWhenThresholdZero(t *testing.T) {
	svc := gateTestService(0)
	items := []RetrievalItem{{ChunkID: 1, FaissScore: 0.1}, {ChunkID: 2, FaissScore: 0}}
	kept, dropped := svc.applyRelevanceGate(items)
	if len(kept) != 2 || dropped != 0 {
		t.Fatalf("kept=%d dropped=%d, want 2/0", len(kept), dropped)
	}
}

func gateHit(chunkID string, score float64) rag.HybridHit {
	v := score
	return rag.HybridHit{
		ChunkID:     chunkID,
		DocumentID:  "11",
		ChunkIndex:  0,
		ContentHash: "hash-" + chunkID,
		Content:     "什么是高血压：血压是血液流动时对血管壁产生的侧压力。",
		RRFScore:    0.03,
		FaissScore:  &v,
	}
}

func gateChunk(id uint64) entity.KnowledgeChunk {
	return entity.KnowledgeChunk{ID: id, DocumentID: 11, DocumentVersion: 1, ChunkIndex: 0, ContentHash: "hash-" + itoa(id)}
}

func itoa(v uint64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

// 无关问题：候选全部低于阈值 → Retrieve 返回 0 条且不报错。
func TestRetrieveGatesOutIrrelevantCorpus(t *testing.T) {
	searcher := &fakeHybridSearcher{resp: &rag.HybridResponse{Hits: []rag.HybridHit{
		gateHit("31", 0.30), gateHit("32", 0.25),
	}}}
	validator := &fakeChunkValidator{chunks: []entity.KnowledgeChunk{gateChunk(31), gateChunk(32)}}
	cfg := testRetrievalConfig()
	cfg.Enabled = false
	cfg.MinFaissScore = 0.55
	svc := newKnowledgeRetrievalService(validator, searcher, nil, cfg)

	res, err := svc.Retrieve(t.Context(), "如何更换汽车轮胎", 5)
	if err != nil {
		t.Fatalf("Retrieve: %v", err)
	}
	if len(res.Items) != 0 {
		t.Fatalf("irrelevant query must yield 0 items, got %d", len(res.Items))
	}
	if res.GatedOut != 2 {
		t.Fatalf("GatedOut=%d, want 2", res.GatedOut)
	}
}

// U2 根因修复：短关键词问题时 FAISS 余弦可能低于 0.55，但同一片段同时是
// FAISS 第 1 名与 BM25 第 1 名，属于双通道一致领先，必须保留而不是误杀。
func TestApplyRelevanceGateKeepsDualChannelLeader(t *testing.T) {
	svc := gateTestService(0.55)
	faissRank, bm25Rank := 1, 1
	items := []RetrievalItem{{
		ChunkID: 34, DocumentID: 12, DocumentKey: "public-hypertension-lifestyle",
		FaissScore: 0.530357, FaissRank: &faissRank,
		Bm25Score: 2.219102, Bm25Rank: &bm25Rank,
	}}
	kept, dropped := svc.applyRelevanceGate(items)
	if len(kept) != 1 || dropped != 0 {
		t.Fatalf("kept=%d dropped=%d, want 1/0", len(kept), dropped)
	}
	if kept[0].DocumentKey != "public-hypertension-lifestyle" {
		t.Fatalf("docKey 未保留: %+v", kept[0])
	}
}

// 救援只在“双通道都第 1 + 分数达标”时生效；任一条件不满足都必须 fail-closed。
func TestApplyRelevanceGateRescueRequiresBothChannels(t *testing.T) {
	svc := gateTestService(0.55)
	r1, r2, r3 := 1, 2, 3
	cases := []struct {
		name string
		item RetrievalItem
		kept bool
	}{
		{"faiss 第 2 名", RetrievalItem{ChunkID: 1, FaissScore: 0.53, FaissRank: &r2, Bm25Score: 2.2, Bm25Rank: &r1}, false},
		{"bm25 第 2 名", RetrievalItem{ChunkID: 2, FaissScore: 0.53, FaissRank: &r1, Bm25Score: 2.2, Bm25Rank: &r2}, false},
		{"bm25 分数过低", RetrievalItem{ChunkID: 3, FaissScore: 0.53, FaissRank: &r1, Bm25Score: 1.49, Bm25Rank: &r1}, false},
		{"faiss 低于救援底线", RetrievalItem{ChunkID: 4, FaissScore: 0.44, FaissRank: &r1, Bm25Score: 2.2, Bm25Rank: &r1}, false},
		{"缺少 bm25 名次", RetrievalItem{ChunkID: 5, FaissScore: 0.53, FaissRank: &r1, Bm25Score: 2.2}, false},
		{"缺少 faiss 分数", RetrievalItem{ChunkID: 6, FaissScore: 0, FaissRank: &r3, Bm25Score: 2.2, Bm25Rank: &r1}, false},
		{"双通道第 1 且达标", RetrievalItem{ChunkID: 7, FaissScore: 0.46, FaissRank: &r1, Bm25Score: 1.5, Bm25Rank: &r1}, true},
	}
	for _, tc := range cases {
		kept, _ := svc.applyRelevanceGate([]RetrievalItem{tc.item})
		if got := len(kept) == 1; got != tc.kept {
			t.Fatalf("%s: kept=%v want %v", tc.name, got, tc.kept)
		}
	}
}

// 相关问题：候选高于阈值 → 保留并完成回表校验。
func TestRetrieveKeepsRelevantCorpus(t *testing.T) {
	searcher := &fakeHybridSearcher{resp: &rag.HybridResponse{Hits: []rag.HybridHit{gateHit("31", 0.70)}}}
	validator := &fakeChunkValidator{chunks: []entity.KnowledgeChunk{gateChunk(31)}}
	cfg := testRetrievalConfig()
	cfg.Enabled = false
	cfg.MinFaissScore = 0.55
	svc := newKnowledgeRetrievalService(validator, searcher, nil, cfg)

	res, err := svc.Retrieve(t.Context(), "什么是高血压", 5)
	if err != nil {
		t.Fatalf("Retrieve: %v", err)
	}
	if len(res.Items) != 1 || res.GatedOut != 0 {
		t.Fatalf("items=%d gatedOut=%d, want 1/0", len(res.Items), res.GatedOut)
	}
}
