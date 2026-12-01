package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"ai_health/internal/model/entity"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/rag"
)

// ---------- fakes ----------

type fakeHybridSearcher struct {
	resp     *rag.HybridResponse
	err      error
	calls    int
	gotQuery string
	gotTopK  int
}

func (f *fakeHybridSearcher) Hybrid(_ context.Context, query string, topK int) (*rag.HybridResponse, error) {
	f.calls++
	f.gotQuery = query
	f.gotTopK = topK
	return f.resp, f.err
}

type fakeRerankScorer struct {
	resp   *rag.RerankResponse
	err    error
	calls  int
	gotReq rag.RerankRequest
}

func (f *fakeRerankScorer) Rerank(_ context.Context, req rag.RerankRequest) (*rag.RerankResponse, error) {
	f.calls++
	f.gotReq = req
	return f.resp, f.err
}

type fakeChunkValidator struct {
	chunks    []entity.KnowledgeChunk
	docKeys   map[uint64]string
	err       error
	calls     int
	keyCalls  int
	gotScope  string
	gotOwner  *uint64
	gotIDs    []uint64
	gotDocIDs []uint64
}

func (f *fakeChunkValidator) ValidateCurrentChunks(_ context.Context, scope string, ownerUserID *uint64, ids []uint64) ([]entity.KnowledgeChunk, error) {
	f.calls++
	f.gotScope = scope
	f.gotOwner = ownerUserID
	f.gotIDs = append([]uint64(nil), ids...)
	return f.chunks, f.err
}

func (f *fakeChunkValidator) DocumentKeysByIDs(_ context.Context, ids []uint64) (map[uint64]string, error) {
	f.keyCalls++
	f.gotDocIDs = append([]uint64(nil), ids...)
	out := make(map[uint64]string, len(ids))
	if f.err != nil {
		return out, f.err
	}
	for _, id := range ids {
		if key, ok := f.docKeys[id]; ok {
			out[id] = key
		}
	}
	return out, nil
}

// ---------- helpers ----------

func testRetrievalConfig() RetrievalConfig {
	return RetrievalConfig{
		Enabled:       true,
		MaxCandidates: 10,
		DefaultTopK:   5,
		MaxTopK:       10,
		MaxQueryChars: 500,
	}
}

func testHits() []rag.HybridHit {
	return []rag.HybridHit{
		{ChunkID: "11", DocumentID: "2", DocumentVersion: 1, ChunkIndex: 1, ContentHash: "hash-11", RRFScore: 0.03, Content: "hybrid-11"},
		{ChunkID: "12", DocumentID: "2", DocumentVersion: 1, ChunkIndex: 2, ContentHash: "hash-12", RRFScore: 0.02, Content: "hybrid-12"},
		{ChunkID: "13", DocumentID: "2", DocumentVersion: 1, ChunkIndex: 3, ContentHash: "hash-13", RRFScore: 0.01, Content: "hybrid-13"},
	}
}

func testHybridResponse() *rag.HybridResponse {
	return &rag.HybridResponse{Scope: "public", IndexVersionID: "4", Hits: testHits()}
}

// testChunks 构造与 hits 对应的 DB 切片，字段刻意与 hybrid 返回值不同，用于验证覆盖。
func testChunks(ids ...uint64) []entity.KnowledgeChunk {
	chunks := make([]entity.KnowledgeChunk, 0, len(ids))
	for i, id := range ids {
		chunks = append(chunks, entity.KnowledgeChunk{
			ID:              id,
			DocumentID:      9,
			DocumentVersion: 7,
			ChunkIndex:      uint32(i + 1),
			ContentHash:     fmt.Sprintf("dbhash-%d", id),
			Content:         fmt.Sprintf("db-content-%d", id),
		})
	}
	return chunks
}

func testRerankResponse(chunkIDs ...string) *rag.RerankResponse {
	items := make([]rag.RerankItem, 0, len(chunkIDs))
	for i, id := range chunkIDs {
		items = append(items, rag.RerankItem{
			ChunkID:     id,
			Content:     "rerank-" + id,
			RerankRank:  i + 1,
			RerankScore: 5.0 - float64(i),
			RRFRank:     i + 1,
		})
	}
	return &rag.RerankResponse{
		Items:          items,
		Model:          "BAAI/bge-reranker-base",
		CandidateCount: len(chunkIDs),
		ReturnedCount:  len(chunkIDs),
		RerankMS:       12.5,
		ScoringMode:    "cross-encoder",
	}
}

func newFakeService(searcher HybridSearcher, reranker RerankScorer, validator currentChunkValidator, cfg RetrievalConfig) *KnowledgeRetrievalService {
	return newKnowledgeRetrievalService(validator, searcher, reranker, cfg)
}

func assertErrCode(t *testing.T, err error, want int) {
	t.Helper()
	var e *errcode.Error
	if !errors.As(err, &e) {
		t.Fatalf("期望 *errcode.Error，实际 %T %v", err, err)
	}
	if e.Code != want {
		t.Fatalf("错误码=%d, want %d (%v)", e.Code, want, err)
	}
}

func chunkIDsOf(items []RetrievalItem) []uint64 {
	ids := make([]uint64, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ChunkID)
	}
	return ids
}

func equalIDs(got []uint64, want ...uint64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// ---------- tests ----------

// U5：检索结果必须从数据库补充稳定 docKey，评测与引用不依赖自增 id。
func TestKnowledgeRetrievalPopulatesDocumentKey(t *testing.T) {
	searcher := &fakeHybridSearcher{resp: testHybridResponse()}
	validator := &fakeChunkValidator{
		chunks:  testChunks(11, 12),
		docKeys: map[uint64]string{9: "public-test-doc"},
	}
	cfg := testRetrievalConfig()
	cfg.Enabled = false
	svc := newFakeService(searcher, nil, validator, cfg)

	result, err := svc.Retrieve(context.Background(), "高血压如何运动", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Items) != 2 {
		t.Fatalf("items=%d, want 2", len(result.Items))
	}
	for _, item := range result.Items {
		if item.DocumentKey != "public-test-doc" {
			t.Fatalf("docKey 未填充: %+v", item)
		}
	}
	if validator.keyCalls != 1 || !equalIDs(validator.gotDocIDs, 9) {
		t.Fatalf("docKey 查询次数/文档 id 错误: calls=%d ids=%v", validator.keyCalls, validator.gotDocIDs)
	}
}

func TestKnowledgeRetrievalRerankSuccess(t *testing.T) {
	searcher := &fakeHybridSearcher{resp: testHybridResponse()}
	reranker := &fakeRerankScorer{resp: testRerankResponse("12", "11")}
	validator := &fakeChunkValidator{chunks: testChunks(12, 11)}
	svc := newFakeService(searcher, reranker, validator, testRetrievalConfig())

	result, err := svc.Retrieve(context.Background(), "  高血压如何运动  ", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Mode != retrievalModeRerank || result.Degraded {
		t.Fatalf("mode/degraded 错误: %+v", result)
	}
	if result.IndexVersionID != "4" || result.CandidateCount != 3 || result.Returned != 2 {
		t.Fatalf("结果统计错误: %+v", result)
	}
	if !equalIDs(chunkIDsOf(result.Items), 12, 11) {
		t.Fatalf("重排序顺序未生效: %v", chunkIDsOf(result.Items))
	}

	// 混合检索：trim 后 query，Enabled=true 时候选数 = min(MaxCandidates, MaxTopK) = 10。
	if searcher.gotQuery != "高血压如何运动" || searcher.gotTopK != 10 {
		t.Fatalf("hybrid 入参错误: query=%q topK=%d", searcher.gotQuery, searcher.gotTopK)
	}
	// 重排序请求：rrfRank 按 hybrid 原始顺序 1..n，topK=min(topK, 候选数)。
	if reranker.gotReq.TopK != 2 || len(reranker.gotReq.Candidates) != 3 {
		t.Fatalf("rerank 入参错误: %+v", reranker.gotReq)
	}
	for i, cand := range reranker.gotReq.Candidates {
		wantID := []string{"11", "12", "13"}[i]
		if cand.ChunkID != wantID || cand.RRFRank != i+1 {
			t.Fatalf("候选 %d 错误: %+v", i, cand)
		}
	}

	// 回表校验：scope=public、owner=nil、id 去重后按结果顺序。
	if validator.gotScope != "public" || validator.gotOwner != nil || !equalIDs(validator.gotIDs, 12, 11) {
		t.Fatalf("回表入参错误: scope=%q owner=%v ids=%v", validator.gotScope, validator.gotOwner, validator.gotIDs)
	}

	first := result.Items[0]
	// 文档状态一律以 DB 为准，不信任 Sidecar 返回。
	if first.DocumentID != 9 || first.DocumentVersion != 7 || first.ContentHash != "dbhash-12" {
		t.Fatalf("DB 字段未覆盖: %+v", first)
	}
	if first.Content != "db-content-12" {
		t.Fatalf("DB 正文未覆盖: %q", first.Content)
	}
	if first.RerankRank == nil || *first.RerankRank != 1 || first.RerankScore == nil || *first.RerankScore != 5.0 {
		t.Fatalf("rerank 排名/分数错误: %+v", first)
	}
	if first.RRFScore != 0.02 {
		t.Fatalf("RRF 分数未保留: %v", first.RRFScore)
	}
}

func TestKnowledgeRetrievalRerankContentFallback(t *testing.T) {
	searcher := &fakeHybridSearcher{resp: testHybridResponse()}
	resp := testRerankResponse("12")
	resp.Items[0].Content = "  " // 允许为空/空白，用候选 content 补齐。
	reranker := &fakeRerankScorer{resp: resp}
	svc := newFakeService(searcher, reranker, nil, testRetrievalConfig())

	result, err := svc.Retrieve(context.Background(), "q", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Items) != 1 {
		t.Fatalf("条目数错误: %d", len(result.Items))
	}
	item := result.Items[0]
	if item.Content != "hybrid-12" {
		t.Fatalf("空正文未回填候选 content: %q", item.Content)
	}
	// 无 validator 时 document 状态来自候选（hybrid 返回值）。
	if item.DocumentID != 2 || item.DocumentVersion != 1 || item.ContentHash != "hash-12" {
		t.Fatalf("候选文档字段错误: %+v", item)
	}
}

func TestKnowledgeRetrievalRerankFailureDegrades(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantReason string
	}{
		{name: "超时", err: rag.ErrTimeout, wantReason: retrievalDegradeTimeout},
		{name: "context 超时", err: context.DeadlineExceeded, wantReason: retrievalDegradeTimeout},
		{name: "连接失败", err: rag.ErrUnavailable, wantReason: retrievalDegradeUnavailable},
		{name: "503 RERANK_UNAVAILABLE", err: &rag.APIError{StatusCode: 503, Code: "RERANK_UNAVAILABLE", Message: "x"}, wantReason: retrievalDegradeUnavailable},
		{name: "503 无 code", err: &rag.APIError{StatusCode: 503, Message: "x"}, wantReason: retrievalDegradeUnavailable},
		{name: "504 RERANK_TIMEOUT", err: &rag.APIError{StatusCode: 504, Code: "RERANK_TIMEOUT", Message: "x"}, wantReason: retrievalDegradeTimeout},
		{name: "500", err: &rag.APIError{StatusCode: 500, Code: "RERANK_FAILED", Message: "x"}, wantReason: retrievalDegradeFailed},
		{name: "未知错误", err: errors.New("boom"), wantReason: retrievalDegradeFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			searcher := &fakeHybridSearcher{resp: testHybridResponse()}
			reranker := &fakeRerankScorer{err: tc.err}
			validator := &fakeChunkValidator{chunks: testChunks(11, 12, 13)}
			svc := newFakeService(searcher, reranker, validator, testRetrievalConfig())

			result, err := svc.Retrieve(context.Background(), "q", 2)
			if err != nil {
				t.Fatalf("重排序失败不应让检索失败: %v", err)
			}
			if result.Mode != retrievalModeRRF || !result.Degraded || result.DegradedReason != tc.wantReason {
				t.Fatalf("降级结果错误: %+v", result)
			}
			// 降级保持 hybrid 原始顺序，只取 topK。
			if !equalIDs(chunkIDsOf(result.Items), 11, 12) {
				t.Fatalf("降级顺序错误: %v", chunkIDsOf(result.Items))
			}
			if result.Items[0].RerankRank != nil {
				t.Fatalf("降级结果不应带 rerank 排名")
			}
		})
	}
}

func TestKnowledgeRetrievalDegradedKeepsRRFOrder(t *testing.T) {
	searcher := &fakeHybridSearcher{resp: testHybridResponse()}
	reranker := &fakeRerankScorer{err: rag.ErrTimeout}
	svc := newFakeService(searcher, reranker, nil, testRetrievalConfig())

	result, err := svc.Retrieve(context.Background(), "q", 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !equalIDs(chunkIDsOf(result.Items), 11, 12, 13) {
		t.Fatalf("降级应保持 RRF 顺序: %v", chunkIDsOf(result.Items))
	}
	if result.Returned != 3 || result.CandidateCount != 3 || result.RerankMS < 0 {
		t.Fatalf("统计字段错误: %+v", result)
	}
}

func TestKnowledgeRetrievalRerankInvalidDegrades(t *testing.T) {
	cases := []struct {
		name  string
		topK  int
		resp  *rag.RerankResponse
		build func(*rag.RerankResponse)
	}{
		{
			name: "未知 chunkId",
			topK: 2,
			build: func(r *rag.RerankResponse) {
				r.Items = append(r.Items, rag.RerankItem{ChunkID: "999"})
				r.ReturnedCount = len(r.Items)
			},
		},
		{
			name: "重复 chunkId",
			topK: 2,
			build: func(r *rag.RerankResponse) {
				r.Items = append(r.Items, rag.RerankItem{ChunkID: "12"})
				r.ReturnedCount = len(r.Items)
			},
		},
		{
			name: "chunkId 非数字",
			topK: 2,
			build: func(r *rag.RerankResponse) {
				r.Items[0].ChunkID = "abc"
			},
		},
		{
			name: "chunkId 为 0",
			topK: 2,
			build: func(r *rag.RerankResponse) {
				r.Items[0].ChunkID = "0"
			},
		},
		{
			name: "items 超过 topK",
			topK: 1,
			build: func(r *rag.RerankResponse) {
				r.Items = append(r.Items, rag.RerankItem{ChunkID: "12"})
				r.ReturnedCount = len(r.Items)
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := testRerankResponse("12")
			tc.build(resp)
			searcher := &fakeHybridSearcher{resp: testHybridResponse()}
			reranker := &fakeRerankScorer{resp: resp}
			svc := newFakeService(searcher, reranker, nil, testRetrievalConfig())

			result, err := svc.Retrieve(context.Background(), "q", tc.topK)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result.Mode != retrievalModeRRF || !result.Degraded || result.DegradedReason != retrievalDegradeInvalid {
				t.Fatalf("应降级为 rerank_invalid: %+v", result)
			}
		})
	}
}

func TestKnowledgeRetrievalNilRerankResponseDegrades(t *testing.T) {
	searcher := &fakeHybridSearcher{resp: testHybridResponse()}
	reranker := &fakeRerankScorer{resp: nil}
	svc := newFakeService(searcher, reranker, nil, testRetrievalConfig())

	result, err := svc.Retrieve(context.Background(), "q", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Degraded || result.DegradedReason != retrievalDegradeInvalid || result.Mode != retrievalModeRRF {
		t.Fatalf("nil 响应应降级: %+v", result)
	}
}

func TestKnowledgeRetrievalValidationMismatchDegrades(t *testing.T) {
	searcher := &fakeHybridSearcher{resp: testHybridResponse()}
	reranker := &fakeRerankScorer{resp: testRerankResponse("12", "11")}
	// 只有 11 仍有效：rerank 结果 2 条但只回表到 1 条 → 视为不可信。
	validator := &fakeChunkValidator{chunks: testChunks(11)}
	svc := newFakeService(searcher, reranker, validator, testRetrievalConfig())

	result, err := svc.Retrieve(context.Background(), "q", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Mode != retrievalModeRRF || !result.Degraded || result.DegradedReason != retrievalDegradeInvalid {
		t.Fatalf("回表不完整应降级: %+v", result)
	}
	// 降级结果同样回表过滤：12 失效，只剩 11。
	if !equalIDs(chunkIDsOf(result.Items), 11) {
		t.Fatalf("降级结果过滤错误: %v", chunkIDsOf(result.Items))
	}
}

func TestKnowledgeRetrievalAllChunksInvalidReturnsEmpty(t *testing.T) {
	searcher := &fakeHybridSearcher{resp: testHybridResponse()}
	reranker := &fakeRerankScorer{resp: testRerankResponse("12", "11")}
	validator := &fakeChunkValidator{chunks: nil}
	svc := newFakeService(searcher, reranker, validator, testRetrievalConfig())

	result, err := svc.Retrieve(context.Background(), "q", 2)
	if err != nil {
		t.Fatalf("切片全部失效不应报错: %v", err)
	}
	if len(result.Items) != 0 || result.Returned != 0 {
		t.Fatalf("期望空结果: %+v", result)
	}
	if !result.Degraded || result.DegradedReason != retrievalDegradeInvalid {
		t.Fatalf("仍应标记降级: %+v", result)
	}
}

func TestKnowledgeRetrievalDBErrorIsInternal(t *testing.T) {
	searcher := &fakeHybridSearcher{resp: testHybridResponse()}
	reranker := &fakeRerankScorer{resp: testRerankResponse("12")}
	validator := &fakeChunkValidator{err: errors.New("db down")}
	svc := newFakeService(searcher, reranker, validator, testRetrievalConfig())

	_, err := svc.Retrieve(context.Background(), "q", 2)
	if err == nil {
		t.Fatal("回表失败应返回错误")
	}
	assertErrCode(t, err, errcode.ErrInternal.Code)
}

func TestKnowledgeRetrievalDisabledUsesHybridOnly(t *testing.T) {
	searcher := &fakeHybridSearcher{resp: testHybridResponse()}
	reranker := &fakeRerankScorer{resp: testRerankResponse("12")}
	validator := &fakeChunkValidator{chunks: testChunks(11, 12, 13)}
	cfg := testRetrievalConfig()
	cfg.Enabled = false
	svc := newFakeService(searcher, reranker, validator, cfg)

	result, err := svc.Retrieve(context.Background(), "q", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if reranker.calls != 0 {
		t.Fatalf("Enabled=false 不应调用重排序，实际调用了 %d 次", reranker.calls)
	}
	if searcher.gotTopK != 2 {
		t.Fatalf("Enabled=false 时 hybrid topK 应等于请求 topK，实际 %d", searcher.gotTopK)
	}
	if result.Mode != retrievalModeRRF || result.Degraded {
		t.Fatalf("mode 错误: %+v", result)
	}
	if !equalIDs(chunkIDsOf(result.Items), 11, 12) {
		t.Fatalf("RRF 顺序错误: %v", chunkIDsOf(result.Items))
	}
}

func TestKnowledgeRetrievalEmptyHits(t *testing.T) {
	cases := []struct {
		name string
		resp *rag.HybridResponse
	}{
		{name: "空 hits", resp: &rag.HybridResponse{IndexVersionID: "4"}},
		{name: "nil 响应", resp: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			searcher := &fakeHybridSearcher{resp: tc.resp}
			reranker := &fakeRerankScorer{resp: testRerankResponse("12")}
			svc := newFakeService(searcher, reranker, nil, testRetrievalConfig())

			result, err := svc.Retrieve(context.Background(), "q", 3)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result.Mode != retrievalModeRRF || result.Degraded {
				t.Fatalf("无候选不属于降级: %+v", result)
			}
			if result.CandidateCount != 0 || result.Returned != 0 || len(result.Items) != 0 {
				t.Fatalf("空结果字段错误: %+v", result)
			}
			if reranker.calls != 0 {
				t.Fatalf("无候选不应调用重排序")
			}
		})
	}
}

func TestKnowledgeRetrievalParamErrors(t *testing.T) {
	cases := []struct {
		name  string
		query string
		topK  int
		cfg   RetrievalConfig
	}{
		{name: "空 query", query: "   ", topK: 2, cfg: testRetrievalConfig()},
		{name: "超长 query", query: strings.Repeat("高", 6), topK: 2, cfg: func() RetrievalConfig {
			c := testRetrievalConfig()
			c.MaxQueryChars = 5
			return c
		}()},
		{name: "topK 越界", query: "q", topK: 11, cfg: testRetrievalConfig()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			searcher := &fakeHybridSearcher{resp: testHybridResponse()}
			svc := newFakeService(searcher, &fakeRerankScorer{}, nil, tc.cfg)

			_, err := svc.Retrieve(context.Background(), tc.query, tc.topK)
			if err == nil {
				t.Fatal("期望参数错误")
			}
			if !errors.Is(err, errcode.ErrInvalidParam) {
				t.Fatalf("期望 ErrInvalidParam，实际 %v", err)
			}
			if searcher.calls != 0 {
				t.Fatalf("参数错误时不应发起检索")
			}
		})
	}
}

func TestKnowledgeRetrievalDefaultTopK(t *testing.T) {
	searcher := &fakeHybridSearcher{resp: testHybridResponse()}
	cfg := testRetrievalConfig()
	cfg.Enabled = false
	svc := newFakeService(searcher, &fakeRerankScorer{}, nil, cfg)

	result, err := svc.Retrieve(context.Background(), "q", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if searcher.gotTopK != 5 {
		t.Fatalf("topK<=0 应使用默认 5，实际 %d", searcher.gotTopK)
	}
	if result.Returned != 3 { // 只有 3 条 hits
		t.Fatalf("returned=%d", result.Returned)
	}
}

func TestKnowledgeRetrievalHybridFailure(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		wantCode int
	}{
		{name: "超时", err: rag.ErrTimeout, wantCode: errcode.ErrRAGTimeout.Code},
		{name: "context deadline", err: context.DeadlineExceeded, wantCode: errcode.ErrRAGTimeout.Code},
		{name: "不可用", err: rag.ErrUnavailable, wantCode: errcode.ErrRAGUnavailable.Code},
		{name: "未知错误", err: errors.New("boom"), wantCode: errcode.ErrRAGUnavailable.Code},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			searcher := &fakeHybridSearcher{err: tc.err}
			svc := newFakeService(searcher, &fakeRerankScorer{}, nil, testRetrievalConfig())

			_, err := svc.Retrieve(context.Background(), "q", 2)
			if err == nil {
				t.Fatal("混合检索失败应向上抛错")
			}
			assertErrCode(t, err, tc.wantCode)
		})
	}
}

func TestKnowledgeRetrievalCandidateCountTruncatesHits(t *testing.T) {
	cfg := testRetrievalConfig()
	cfg.MaxCandidates = 2
	cfg.MaxTopK = 10
	cfg.DefaultTopK = 2
	searcher := &fakeHybridSearcher{resp: testHybridResponse()}
	reranker := &fakeRerankScorer{resp: testRerankResponse("11")}
	svc := newFakeService(searcher, reranker, nil, cfg)

	result, err := svc.Retrieve(context.Background(), "q", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// candidateCount = min(MaxCandidates=2, MaxTopK=10) = 2，hits 被截断为 2 条。
	if searcher.gotTopK != 2 || result.CandidateCount != 2 || len(reranker.gotReq.Candidates) != 2 {
		t.Fatalf("候选截断错误: hybridTopK=%d candidateCount=%d candidates=%d",
			searcher.gotTopK, result.CandidateCount, len(reranker.gotReq.Candidates))
	}
}

func TestKnowledgeRetrievalCandidateDepthIndependentOfMaxTopK(t *testing.T) {
	cfg := testRetrievalConfig()
	cfg.MaxCandidates = 30
	cfg.MaxTopK = 10
	cfg.DefaultTopK = 5
	searcher := &fakeHybridSearcher{resp: testHybridResponse()}
	reranker := &fakeRerankScorer{resp: testRerankResponse("11")}
	svc := newFakeService(searcher, reranker, nil, cfg)

	result, err := svc.Retrieve(context.Background(), "q", 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// 候选深度只由 MaxCandidates 决定：hybrid 要 30 条，不能被 MaxTopK=10 截浅。
	if searcher.gotTopK != 30 {
		t.Fatalf("hybridTopK 应等于 MaxCandidates=30，实际 %d", searcher.gotTopK)
	}
	if len(reranker.gotReq.Candidates) != 3 || result.CandidateCount != 3 {
		t.Fatalf("候选数量错误: candidates=%d candidateCount=%d", len(reranker.gotReq.Candidates), result.CandidateCount)
	}
}

func TestKnowledgeRetrievalHybridTopKAtLeastRequested(t *testing.T) {
	cfg := testRetrievalConfig()
	cfg.MaxCandidates = 2
	cfg.DefaultTopK = 2
	cfg.MaxTopK = 10
	searcher := &fakeHybridSearcher{resp: testHybridResponse()}
	reranker := &fakeRerankScorer{resp: testRerankResponse("11")}
	svc := newFakeService(searcher, reranker, nil, cfg)

	if _, err := svc.Retrieve(context.Background(), "q", 5); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// 候选上限小于请求 topK 时，hybrid 至少取够 topK 条，避免返回条数不足。
	if searcher.gotTopK != 5 {
		t.Fatalf("hybridTopK 应至少等于请求 topK=5，实际 %d", searcher.gotTopK)
	}
}

func TestKnowledgeRetrievalValidatorReceivesDefaults(t *testing.T) {
	searcher := &fakeHybridSearcher{resp: testHybridResponse()}
	reranker := &fakeRerankScorer{resp: testRerankResponse("11")}
	validator := &fakeChunkValidator{chunks: testChunks(11)}
	svc := newFakeService(searcher, reranker, validator, testRetrievalConfig())

	if _, err := svc.Retrieve(context.Background(), "q", 1); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if validator.gotScope != "public" || validator.gotOwner != nil {
		t.Fatalf("回表 scope/owner 错误: %q %v", validator.gotScope, validator.gotOwner)
	}
}
