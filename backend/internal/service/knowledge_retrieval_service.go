package service

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.uber.org/zap"

	"ai_health/internal/model/entity"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/rag"
	"ai_health/internal/repository"
)

// HybridSearcher 混合检索能力（生产实现是 *rag.Client，测试可注入 fake）。
type HybridSearcher interface {
	Hybrid(ctx context.Context, query string, topK int) (*rag.HybridResponse, error)
}

// RerankScorer Cross-Encoder 重排序能力（生产实现是 *rag.Client）。
type RerankScorer interface {
	Rerank(ctx context.Context, req rag.RerankRequest) (*rag.RerankResponse, error)
}

// currentChunkValidator 回表校验切片是否仍然有效（生产实现是 *repository.KnowledgeRepo）。
type currentChunkValidator interface {
	ValidateCurrentChunks(ctx context.Context, scope string, ownerUserID *uint64, ids []uint64) ([]entity.KnowledgeChunk, error)
	// DocumentKeysByIDs 补充稳定业务键，仅用于结果标识与评测，不参与有效性判断。
	DocumentKeysByIDs(ctx context.Context, ids []uint64) (map[uint64]string, error)
}

const (
	retrievalScopePublic = "public"

	retrievalModeRerank = "rerank"
	retrievalModeRRF    = "rrf"

	// 降级原因：只允许这四种，便于日志/指标聚合。
	retrievalDegradeUnavailable = "rerank_unavailable"
	retrievalDegradeTimeout     = "rerank_timeout"
	retrievalDegradeFailed      = "rerank_failed"
	retrievalDegradeInvalid     = "rerank_invalid"

	retrievalDefaultTopK       = 5
	retrievalDefaultMaxTopK    = 10
	retrievalDefaultCandidates = 30
	retrievalDefaultMaxQuery   = 500
	retrievalMaxCandidates     = 50

	// retrievalDefaultMinFaissScore 是证据相关性门控的默认阈值（PHASE16-R1）。
	// 依据：在本项目 5 篇真实知识文档 / 18 切片上实测（PHASE16-FINAL 复测），
	// 相关问题的 Top-1 余弦相似度多数 ≥0.55，而完全域外问题 ≤0.47；
	// 0.55 位于两者之间且两侧保留余量。该阈值只在本语料与该 embedding 模型
	// （bge-small-zh-v1.5）下成立，语料或模型变化后必须重新校准。
	retrievalDefaultMinFaissScore = 0.55

	// 灰区词法佐证（PHASE16-FINAL，U3 校准）。
	//
	// 实测：FAISS 余弦落在 [0.55, 0.58) 的候选里，既有真正相关的短问句
	// （如“甘油三酯高是不是吃油太多” 0.5643，BM25 第 2 名），也有仅因
	// “血/正常值”字面相近而误命中的无证据问题（“血尿酸正常值” 0.5687，BM25 缺失）。
	// 因此灰区内要求同一片段至少有一个 BM25 词法命中（rank 存在且 score>0），
	// 否则丢弃；0.58 以上不再额外要求。全局阈值仍为 0.55，不下调。
	retrievalLexicalCorroborationFaiss = 0.58

	// 双通道领先救援（PHASE16-FINAL，U2 根因修复）。
	//
	// 问题：短关键词式问题（如“隐形盐藏在哪些食物里”）的 FAISS 余弦可能只有
	// 0.53，低于语义阈值，但该切片同时是 FAISS 第 1 名、BM25 第 1 名、RRF 第 1 名。
	// 只用 FAISS 一个信号判定会把“两个独立通道都排第一”的强证据误杀。
	//
	// 规则：仅当同一个切片同时满足下列全部条件时才保留——
	//   - FAISS rank == 1 且 BM25 rank == 1（两个通道独立一致领先）；
	//   - BM25 score >= 1.5（排除仅命中常见字词的低分噪声）；
	//   - FAISS score >= 0.45（保留最低语义相似度底线）。
	// 这不是全局降阈值：单通道领先、分数缺失（derefFloat 归一为 0）或
	// BM25 缺失的条目仍然 fail-closed。
	retrievalLexicalRescueMinFaiss = 0.45
	retrievalLexicalRescueMinBM25  = 1.5
)

// RetrievalConfig 检索服务的运行参数，零值由 normalizeConfig 补齐。
type RetrievalConfig struct {
	Enabled       bool // 是否启用 Cross-Encoder 重排序（false 时只做 RRF）
	MaxCandidates int  // 送重排序的候选上限
	DefaultTopK   int  // 请求未指定 topK 时的默认值
	MaxTopK       int  // 允许请求的最大 topK，超出直接 400
	MaxQueryChars int  // query 字符数上限（按 rune 计）
	// MinFaissScore 是证据相关性门控阈值（向量余弦相似度）。
	// <=0 表示关闭门控（仅用于排障/对照，不作为默认）。
	MinFaissScore float64
}

// RetrievalItem 单条检索结果。
//
// DocumentID/DocumentVersion/ChunkIndex/ContentHash 一律以 MySQL 回表结果为准，
// 不信任 Python Sidecar 返回的文档状态；Faiss/Bm25 通道可能缺席，故用指针表示 null。
type RetrievalItem struct {
	ChunkID uint64 `json:"chunkId"`
	// DocumentKey 是文档稳定业务键（doc_key），由回表查询补充；
	// 用于评测/引用与数据库自增 id 解耦，不参与有效性判断。
	DocumentKey     string   `json:"documentKey,omitempty"`
	DocumentID      uint64   `json:"documentId"`
	DocumentVersion uint32   `json:"documentVersion"`
	ChunkIndex      uint32   `json:"chunkIndex"`
	ContentHash     string   `json:"contentHash"`
	Content         string   `json:"content"`
	FaissRank       *int     `json:"faissRank"`
	Bm25Rank        *int     `json:"bm25Rank"`
	FaissScore      float64  `json:"faissScore"`
	Bm25Score       float64  `json:"bm25Score"`
	RRFScore        float64  `json:"rrfScore"`
	RerankRank      *int     `json:"rerankRank"`
	RerankScore     *float64 `json:"rerankScore"`
}

// RetrievalResult 检索结果：mode 区分最终排序依据，degraded 标记是否从 rerank 降级。
type RetrievalResult struct {
	Mode           string `json:"mode"`
	Degraded       bool   `json:"degraded"`
	DegradedReason string `json:"degradedReason,omitempty"`
	IndexVersionID string `json:"indexVersionId"`
	CandidateCount int    `json:"candidateCount"`
	Returned       int    `json:"returned"`
	// GatedOut 是被证据相关性门控丢弃的候选数（PHASE16-R1），仅用于日志与验收，不进入 API 响应。
	GatedOut int             `json:"gatedOut,omitempty"`
	HybridMS float64         `json:"hybridMs"`
	RerankMS float64         `json:"rerankMs"`
	TotalMS  float64         `json:"totalMs"`
	Items    []RetrievalItem `json:"items"`
}

// KnowledgeRetrievalService 编排「混合检索 → Cross-Encoder 重排序 → 回表校验 → 降级」。
//
// 降级原则：重排序是增强项，任何重排序失败都不能让检索整体失败；只要混合检索拿到了
// 候选，就退回 RRF 顺序返回。只有混合检索本身失败才向上抛错。
type KnowledgeRetrievalService struct {
	validator currentChunkValidator
	searcher  HybridSearcher
	reranker  RerankScorer
	cfg       RetrievalConfig
}

// NewKnowledgeRetrievalService 生产构造：validator 直接复用知识库仓储的回表校验。
func NewKnowledgeRetrievalService(validator *repository.KnowledgeRepo, searcher HybridSearcher, reranker RerankScorer, cfg RetrievalConfig) *KnowledgeRetrievalService {
	var v currentChunkValidator
	if validator != nil {
		v = validator
	}
	return newKnowledgeRetrievalService(v, searcher, reranker, cfg)
}

// newKnowledgeRetrievalService 允许测试注入窄接口 validator，避免单测依赖 MySQL。
func newKnowledgeRetrievalService(validator currentChunkValidator, searcher HybridSearcher, reranker RerankScorer, cfg RetrievalConfig) *KnowledgeRetrievalService {
	cfg = normalizeRetrievalConfig(cfg)
	return &KnowledgeRetrievalService{validator: validator, searcher: searcher, reranker: reranker, cfg: cfg}
}

// Retrieve 对外统一入口：校验入参 → 混合检索 → 可选重排序 → 回表校验 → 组装结果。
func (s *KnowledgeRetrievalService) Retrieve(ctx context.Context, query string, topK int) (*RetrievalResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errcode.ErrInvalidParam.WithDetail("query 不能为空")
	}
	if utf8.RuneCountInString(query) > s.cfg.MaxQueryChars {
		return nil, errcode.ErrInvalidParam.WithDetail("query 长度不能超过 %d 字符", s.cfg.MaxQueryChars)
	}
	if topK <= 0 {
		topK = s.cfg.DefaultTopK
	}
	if topK > s.cfg.MaxTopK {
		return nil, errcode.ErrInvalidParam.WithDetail("topK 必须在 1~%d 之间", s.cfg.MaxTopK)
	}

	started := time.Now()
	// 候选数只看配置上限，与请求 topK 无关；但至少要够请求的 topK 条。
	candidateN := s.candidateCount()
	hybridTopK := topK
	if s.cfg.Enabled {
		hybridTopK = candidateN
		if hybridTopK < topK {
			hybridTopK = topK
		}
	}

	hybridStarted := time.Now()
	hybrid, err := s.searcher.Hybrid(ctx, query, hybridTopK)
	hybridMS := millisSince(hybridStarted)
	if err != nil {
		reason := classifyHybridFailure(err)
		logRetrieval("混合检索失败", "", reason, hybridMS, 0, 0)
		return nil, mapHybridFailure(err)
	}
	if hybrid == nil {
		hybrid = &rag.HybridResponse{}
	}
	result := &RetrievalResult{
		Mode:           retrievalModeRRF,
		IndexVersionID: hybrid.IndexVersionID,
		CandidateCount: len(hybrid.Hits),
		HybridMS:       hybridMS,
		Items:          make([]RetrievalItem, 0, topK),
	}
	if len(hybrid.Hits) == 0 {
		// 没有候选不叫降级：此时重排序根本没有输入，概念上仍然是纯 RRF。
		result.TotalMS = millisSince(started)
		return result, nil
	}

	hits := hybrid.Hits
	if len(hits) > candidateN {
		hits = hits[:candidateN]
		result.CandidateCount = len(hits)
	}

	if !s.cfg.Enabled {
		items, gatedOut := s.applyRelevanceGate(itemsFromHits(hits, topK))
		result.GatedOut = gatedOut
		filtered, err := s.keepCurrentChunks(ctx, items)
		if err != nil {
			return nil, err
		}
		result.Items = filtered
		result.Returned = len(filtered)
		result.TotalMS = millisSince(started)
		return result, nil
	}

	// 重排序：hybrid 返回已按 RRF 排序，rrfRank 用其下标（从 1 开始）。
	candidates := make([]rag.RerankCandidate, 0, len(hits))
	hitsByID := make(map[uint64]rag.HybridHit, len(hits))
	for i := range hits {
		hit := hits[i]
		chunkID, ok := parseChunkID(hit.ChunkID)
		if !ok {
			continue
		}
		hitsByID[chunkID] = hit
		candidates = append(candidates, rag.RerankCandidate{
			ChunkID:    hit.ChunkID,
			Content:    hit.Content,
			RRFRank:    i + 1,
			RRFScore:   hit.RRFScore,
			FaissRank:  hit.FaissRank,
			FaissScore: hit.FaissScore,
			Bm25Rank:   hit.Bm25Rank,
			Bm25Score:  hit.Bm25Score,
		})
	}
	rerankTopK := topK
	if rerankTopK > len(candidates) {
		rerankTopK = len(candidates)
	}

	rerankStarted := time.Now()
	reranked, rerankErr := s.reranker.Rerank(ctx, rag.RerankRequest{Query: query, Candidates: candidates, TopK: rerankTopK})
	rerankMS := millisSince(rerankStarted)
	result.RerankMS = rerankMS

	if rerankErr != nil {
		reason := classifyRerankFailure(rerankErr)
		logRetrieval("重排序失败，降级为 RRF", retrievalModeRRF, reason, hybridMS, rerankMS, len(candidates))
		return s.degradeToRRF(ctx, started, result, hits, topK, reason)
	}

	items, ok := itemsFromRerank(reranked, hitsByID, rerankTopK)
	if ok {
		var gatedOut int
		items, gatedOut = s.applyRelevanceGate(items)
		result.GatedOut = gatedOut
	}
	if !ok {
		reason := retrievalDegradeInvalid
		logRetrieval("重排序结果非法，降级为 RRF", retrievalModeRRF, reason, hybridMS, rerankMS, len(candidates))
		return s.degradeToRRF(ctx, started, result, hits, topK, reason)
	}
	// 二次回表校验：结果条目数必须与有效切片数一致，否则视为重排序结果不可信。
	filtered, matched, unique, err := s.validateCurrent(ctx, items)
	if err != nil {
		return nil, err
	}
	if matched != unique {
		reason := retrievalDegradeInvalid
		logRetrieval("重排序结果回表校验不完整，降级为 RRF", retrievalModeRRF, reason, hybridMS, rerankMS, len(candidates))
		return s.degradeToRRF(ctx, started, result, hits, topK, reason)
	}

	result.Mode = retrievalModeRerank
	result.Items = filtered
	result.Returned = len(filtered)
	result.TotalMS = millisSince(started)
	return result, nil
}

// degradeToRRF 用混合检索原始顺序构造降级结果，并同样做一次回表校验。
// 降级结果保持 hybrid hits 的原始顺序（rrfRank 1..n），不能因为 rerank 失败而重排。
func (s *KnowledgeRetrievalService) degradeToRRF(ctx context.Context, started time.Time, base *RetrievalResult, hits []rag.HybridHit, topK int, reason string) (*RetrievalResult, error) {
	items, gatedOut := s.applyRelevanceGate(itemsFromHits(hits, topK))
	base.GatedOut = gatedOut
	filtered, err := s.keepCurrentChunks(ctx, items)
	if err != nil {
		return nil, err
	}
	base.Mode = retrievalModeRRF
	base.Degraded = true
	base.DegradedReason = reason
	base.Items = filtered
	base.Returned = len(filtered)
	base.TotalMS = millisSince(started)
	return base, nil
}

// applyRelevanceGate 丢弃不满足相关性证据的候选（PHASE16-R1 门控 + PHASE16-FINAL 词法救援）。
//
// 设计取舍（最小实现，不引入新模型或新服务）：
//   - 主通道只使用混合检索已经返回的 FAISS 余弦相似度，不新增第二次模型调用；
//   - 分数缺失（nil 经 derefFloat 归一为 0）一律视为不合格 —— fail-closed：
//     宁可不给证据，也不把无法判断相关性的资料当作回答依据；
//   - 灰区 [MinFaissScore, 0.58) 内要求同一片段有 BM25 词法佐证：单纯语义相近
//     不足以把“血尿酸正常值”这类问题误接到“血糖正常值”片段；
//   - 另一个例外是双通道领先救援：同一片段同时是 FAISS 与 BM25 的第 1 名，
//     且 BM25 分数达到下限、FAISS 分数不低于救援底线。两个独立通道一致领先
//     本身就是相关性证据，不是“放宽全局阈值”；
//   - 阈值 <=0 时关闭门控（仅用于排障/对照，生产默认 0.55）。
//
// 返回保留项与被丢弃数量，便于日志与验收核对。
func (s *KnowledgeRetrievalService) applyRelevanceGate(items []RetrievalItem) ([]RetrievalItem, int) {
	threshold := s.cfg.MinFaissScore
	if threshold <= 0 || len(items) == 0 {
		return items, 0
	}
	kept := make([]RetrievalItem, 0, len(items))
	for _, item := range items {
		if s.passesRelevanceGate(item) {
			kept = append(kept, item)
		}
	}
	return kept, len(items) - len(kept)
}

// passesRelevanceGate 单个候选的门控判定（三条路径共用，语义固定）。
func (s *KnowledgeRetrievalService) passesRelevanceGate(item RetrievalItem) bool {
	if item.FaissScore >= s.cfg.MinFaissScore {
		if item.FaissScore >= retrievalLexicalCorroborationFaiss ||
			(item.Bm25Rank != nil && item.Bm25Score > 0) {
			return true
		}
	}
	return isDualChannelLeader(item)
}

// isDualChannelLeader 判断片段是否同时领先于 FAISS 与 BM25 两个通道。
// 任何一路缺失或低于下限都返回 false（fail-closed）。
func isDualChannelLeader(item RetrievalItem) bool {
	if item.FaissRank == nil || *item.FaissRank != 1 {
		return false
	}
	if item.Bm25Rank == nil || *item.Bm25Rank != 1 {
		return false
	}
	return item.Bm25Score >= retrievalLexicalRescueMinBM25 &&
		item.FaissScore >= retrievalLexicalRescueMinFaiss
}

// keepCurrentChunks 回表校验并过滤已失效切片；全部失效时返回空列表且不报错。
func (s *KnowledgeRetrievalService) keepCurrentChunks(ctx context.Context, items []RetrievalItem) ([]RetrievalItem, error) {
	filtered, _, _, err := s.validateCurrent(ctx, items)
	if err != nil {
		return nil, err
	}
	return filtered, nil
}

// validateCurrent 回表校验 items 并覆盖文档字段。
// 返回：过滤后的条目、命中的有效切片数、去重后的 id 数。
func (s *KnowledgeRetrievalService) validateCurrent(ctx context.Context, items []RetrievalItem) ([]RetrievalItem, int, int, error) {
	ids := make([]uint64, 0, len(items))
	seen := make(map[uint64]struct{}, len(items))
	for i := range items {
		if _, ok := seen[items[i].ChunkID]; ok {
			continue
		}
		seen[items[i].ChunkID] = struct{}{}
		ids = append(ids, items[i].ChunkID)
	}
	if len(items) == 0 || s.validator == nil {
		return items, len(ids), len(ids), nil
	}
	chunks, err := s.validator.ValidateCurrentChunks(ctx, retrievalScopePublic, nil, ids)
	if err != nil {
		return nil, 0, 0, normalizeRetrievalDBError(err)
	}
	byID := make(map[uint64]entity.KnowledgeChunk, len(chunks))
	docIDs := make([]uint64, 0, len(chunks))
	seenDoc := make(map[uint64]struct{}, len(chunks))
	for i := range chunks {
		byID[chunks[i].ID] = chunks[i]
		if _, ok := seenDoc[chunks[i].DocumentID]; ok {
			continue
		}
		seenDoc[chunks[i].DocumentID] = struct{}{}
		docIDs = append(docIDs, chunks[i].DocumentID)
	}
	docKeys, err := s.validator.DocumentKeysByIDs(ctx, docIDs)
	if err != nil {
		return nil, 0, 0, normalizeRetrievalDBError(err)
	}
	filtered := make([]RetrievalItem, 0, len(items))
	for i := range items {
		chunk, ok := byID[items[i].ChunkID]
		if !ok {
			continue
		}
		item := items[i]
		item.DocumentKey = docKeys[chunk.DocumentID]
		item.DocumentID = chunk.DocumentID
		item.DocumentVersion = chunk.DocumentVersion
		item.ChunkIndex = chunk.ChunkIndex
		item.ContentHash = chunk.ContentHash
		if strings.TrimSpace(chunk.Content) != "" {
			item.Content = chunk.Content
		}
		filtered = append(filtered, item)
	}
	return filtered, len(chunks), len(ids), nil
}

// itemsFromHits 按混合检索原始顺序取前 topK 条（RRF 降级路径）。
func itemsFromHits(hits []rag.HybridHit, topK int) []RetrievalItem {
	if topK > len(hits) {
		topK = len(hits)
	}
	items := make([]RetrievalItem, 0, topK)
	for i := 0; i < topK; i++ {
		hit := hits[i]
		chunkID, ok := parseChunkID(hit.ChunkID)
		if !ok {
			continue
		}
		items = append(items, RetrievalItem{
			ChunkID:         chunkID,
			DocumentID:      parseUintOrZero(hit.DocumentID),
			DocumentVersion: hit.DocumentVersion,
			ChunkIndex:      hit.ChunkIndex,
			ContentHash:     hit.ContentHash,
			Content:         hit.Content,
			FaissRank:       hit.FaissRank,
			Bm25Rank:        hit.Bm25Rank,
			FaissScore:      derefFloat(hit.FaissScore),
			Bm25Score:       derefFloat(hit.Bm25Score),
			RRFScore:        hit.RRFScore,
		})
	}
	return items
}

// itemsFromRerank 校验重排序结果形状并转换成 RetrievalItem。
// 返回 false 表示结果不可信（数量越界 / chunkId 非法 / 重复 / 不在候选集合内），调用方应降级。
func itemsFromRerank(resp *rag.RerankResponse, hitsByID map[uint64]rag.HybridHit, topK int) ([]RetrievalItem, bool) {
	if resp == nil || len(resp.Items) > topK {
		return nil, false
	}
	items := make([]RetrievalItem, 0, len(resp.Items))
	seen := make(map[uint64]struct{}, len(resp.Items))
	for i := range resp.Items {
		raw := resp.Items[i]
		chunkID, ok := parseChunkID(raw.ChunkID)
		if !ok {
			return nil, false
		}
		if _, dup := seen[chunkID]; dup {
			return nil, false
		}
		hit, ok := hitsByID[chunkID]
		if !ok {
			return nil, false
		}
		seen[chunkID] = struct{}{}
		content := raw.Content
		if strings.TrimSpace(content) == "" {
			content = hit.Content
		}
		rerankRank := raw.RerankRank
		rerankScore := raw.RerankScore
		items = append(items, RetrievalItem{
			ChunkID:         chunkID,
			DocumentID:      parseUintOrZero(hit.DocumentID),
			DocumentVersion: hit.DocumentVersion,
			ChunkIndex:      hit.ChunkIndex,
			ContentHash:     hit.ContentHash,
			Content:         content,
			FaissRank:       hit.FaissRank,
			Bm25Rank:        hit.Bm25Rank,
			FaissScore:      derefFloat(hit.FaissScore),
			Bm25Score:       derefFloat(hit.Bm25Score),
			RRFScore:        hit.RRFScore,
			RerankRank:      &rerankRank,
			RerankScore:     &rerankScore,
		})
	}
	return items, true
}

// candidateCount 送重排序的候选数量。
//
// 候选深度只由 MaxCandidates 决定，与 MaxTopK 无关：MaxTopK 限制的是最终返回条数，
// 把两者混在一起会让重排序只能看到很浅的候选池（例如 MaxCandidates=30、MaxTopK=10
// 时只看 10 条），从而削弱重排序的效果。
func (s *KnowledgeRetrievalService) candidateCount() int {
	n := s.cfg.MaxCandidates
	if n < s.cfg.DefaultTopK {
		n = s.cfg.DefaultTopK
	}
	return n
}

func normalizeRetrievalConfig(cfg RetrievalConfig) RetrievalConfig {
	if cfg.MaxTopK <= 0 {
		cfg.MaxTopK = retrievalDefaultMaxTopK
	}
	if cfg.DefaultTopK <= 0 {
		cfg.DefaultTopK = retrievalDefaultTopK
	}
	if cfg.DefaultTopK > cfg.MaxTopK {
		cfg.DefaultTopK = cfg.MaxTopK
	}
	if cfg.MaxCandidates <= 0 {
		cfg.MaxCandidates = retrievalDefaultCandidates
	}
	if cfg.MaxCandidates > retrievalMaxCandidates {
		cfg.MaxCandidates = retrievalMaxCandidates
	}
	if cfg.MaxCandidates < cfg.DefaultTopK {
		cfg.MaxCandidates = cfg.DefaultTopK
	}
	if cfg.MinFaissScore < 0 {
		cfg.MinFaissScore = 0
	}
	if cfg.MinFaissScore > 1 {
		cfg.MinFaissScore = 1
	}
	if cfg.MaxQueryChars <= 0 {
		cfg.MaxQueryChars = retrievalDefaultMaxQuery
	}
	return cfg
}

// mapHybridFailure 把混合检索错误映射为 503/504 业务码（混合检索失败时没有候选可降级）。
func mapHybridFailure(err error) error {
	switch {
	case errors.Is(err, rag.ErrTimeout) || errors.Is(err, context.DeadlineExceeded):
		return errcode.ErrRAGTimeout.WithDetail("混合检索超时: %v", err)
	case errors.Is(err, rag.ErrUnavailable):
		return errcode.ErrRAGUnavailable.WithDetail("混合检索不可用: %v", err)
	default:
		return errcode.ErrRAGUnavailable.WithDetail("混合检索失败: %v", err)
	}
}

// classifyHybridFailure 供日志使用的失败原因。
func classifyHybridFailure(err error) string {
	switch {
	case errors.Is(err, rag.ErrTimeout) || errors.Is(err, context.DeadlineExceeded):
		return "hybrid_timeout"
	case errors.Is(err, rag.ErrUnavailable):
		return "hybrid_unavailable"
	default:
		return "hybrid_failed"
	}
}

// classifyRerankFailure 把重排序错误归为四种降级原因之一。
func classifyRerankFailure(err error) string {
	var apiErr *rag.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.Code {
		case "RERANK_UNAVAILABLE":
			return retrievalDegradeUnavailable
		case "RERANK_TIMEOUT":
			return retrievalDegradeTimeout
		}
		switch apiErr.StatusCode {
		case 503:
			return retrievalDegradeUnavailable
		case 504:
			return retrievalDegradeTimeout
		}
		return retrievalDegradeFailed
	}
	switch {
	case errors.Is(err, rag.ErrTimeout) || errors.Is(err, context.DeadlineExceeded):
		return retrievalDegradeTimeout
	case errors.Is(err, rag.ErrUnavailable):
		return retrievalDegradeUnavailable
	default:
		return retrievalDegradeFailed
	}
}

// normalizeRetrievalDBError 回表校验失败属于服务端内部错误（不当作切片失效）。
func normalizeRetrievalDBError(err error) error {
	var e *errcode.Error
	if errors.As(err, &e) {
		return e
	}
	return errcode.ErrInternal.WithDetail("校验检索切片失败: %v", err)
}

// logRetrieval 统一降级日志：不记录 query 全文、正文与令牌。
func logRetrieval(msg, mode, reason string, hybridMS, rerankMS float64, candidateCount int) {
	fields := []zap.Field{
		zap.String("reason", reason),
		zap.Float64("hybrid_ms", hybridMS),
		zap.Float64("rerank_ms", rerankMS),
		zap.Int("candidate_count", candidateCount),
	}
	if mode != "" {
		fields = append(fields, zap.String("mode", mode))
	}
	zap.L().Warn(msg, fields...)
}

func parseChunkID(raw string) (uint64, bool) {
	id, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if err != nil || id == 0 {
		return 0, false
	}
	return id, true
}

func parseUintOrZero(raw string) uint64 {
	id, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0
	}
	return id
}

func derefFloat(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}

func millisSince(t time.Time) float64 {
	return float64(time.Since(t).Microseconds()) / 1000
}
