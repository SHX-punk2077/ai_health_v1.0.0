package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"ai_health/internal/dto/request"
	"ai_health/internal/dto/response"
	"ai_health/internal/model/entity"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/repository"
)

const (
	knowledgeIndexScopePublic  = "public"
	knowledgeIndexMaxPageSize  = 500
	knowledgeIndexDefaultPage  = 200
	knowledgeIndexMaxConfigLen = 4096
	knowledgeIndexMaxValidate  = 200
	knowledgeIndexMaxDimension = 4096
)

var knowledgeChecksumPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// KnowledgeIndexService 编排公共索引版本：列构建切片、创建版本、回写构建结果、
// 激活 / 失败，以及检索候选切片的有效性校验。
//
// 边界：Sidecar 不直接连 MySQL；所有数据库读写都经这里，产物路径只允许
// "<scope>/<indexVersionId>/faiss.index" 与 "<scope>/<indexVersionId>/bm25.index"
// 这两种固定形状（Step 3B 起双路产物必须同时回写），调用方无法指定任意文件路径。
type KnowledgeIndexService struct {
	repo *repository.KnowledgeRepo
}

func NewKnowledgeIndexService(repo *repository.KnowledgeRepo) *KnowledgeIndexService {
	return &KnowledgeIndexService{repo: repo}
}

// ListBuildChunks 分页列出可构建索引的公共切片（active + 当前版本 + approved + public）。
func (s *KnowledgeIndexService) ListBuildChunks(ctx context.Context, scope string, afterID uint64, limit int) (*response.KnowledgeChunkPage, error) {
	scope, err := normalizePublicScope(scope)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = knowledgeIndexDefaultPage
	}
	if limit > knowledgeIndexMaxPageSize {
		limit = knowledgeIndexMaxPageSize
	}
	chunks, err := s.repo.ListCurrentChunksByScopePage(ctx, scope, nil, afterID, limit)
	if err != nil {
		return nil, normalizeIndexError(err)
	}
	items := make([]response.KnowledgeBuildChunk, 0, len(chunks))
	for i := range chunks {
		c := &chunks[i]
		items = append(items, response.KnowledgeBuildChunk{
			ChunkID:         c.ID,
			DocumentID:      c.DocumentID,
			DocumentVersion: c.DocumentVersion,
			ChunkIndex:      c.ChunkIndex,
			Content:         c.Content,
			ContentHash:     c.ContentHash,
			TokenCount:      c.TokenCount,
		})
	}
	page := &response.KnowledgeChunkPage{Items: items}
	if len(chunks) == limit {
		page.NextAfterID = chunks[len(chunks)-1].ID
	}
	return page, nil
}

// CreateVersion 创建 building 状态的公共索引版本。
func (s *KnowledgeIndexService) CreateVersion(ctx context.Context, req request.KnowledgeIndexVersionCreateReq) (*response.KnowledgeIndexVersionInfo, error) {
	scope, err := normalizePublicScope(req.Scope)
	if err != nil {
		return nil, err
	}
	model := strings.TrimSpace(req.EmbeddingModel)
	if model == "" || utf8.RuneCountInString(model) > 100 {
		return nil, errcode.ErrKnowledgeImportInvalid.WithDetail("embedding_model 必填且不超过 100 字符")
	}
	if req.Dimension == 0 || req.Dimension > knowledgeIndexMaxDimension {
		return nil, errcode.ErrKnowledgeImportInvalid.WithDetail("dimension 必须在 1~%d 之间", knowledgeIndexMaxDimension)
	}
	if err := validateIndexConfig(req.Config); err != nil {
		return nil, errcode.ErrKnowledgeImportInvalid.WithDetail("config 不合法: %v", err)
	}
	now := time.Now().UTC()
	v := &entity.KnowledgeIndexVersion{
		Scope:              scope,
		EmbeddingModel:     model,
		EmbeddingDimension: req.Dimension,
		ChunkCount:         0,
		Config:             req.Config,
		Status:             "building",
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if err := s.repo.CreateIndexVersion(ctx, v); err != nil {
		return nil, normalizeIndexError(err)
	}
	return indexVersionInfo(v), nil
}

// GetActiveVersion 返回某 scope 当前 active 索引；不存在时返回 70005，供 Sidecar 明确报错。
func (s *KnowledgeIndexService) GetActiveVersion(ctx context.Context, scope string) (*response.KnowledgeIndexVersionInfo, error) {
	scope, err := normalizePublicScope(scope)
	if err != nil {
		return nil, err
	}
	v, err := s.repo.GetActiveIndexVersion(ctx, scope, nil)
	if err != nil {
		return nil, normalizeIndexError(err)
	}
	if v == nil {
		return nil, errcode.ErrKnowledgeIndexNotFound.WithDetail("scope=%s 没有 active 索引", scope)
	}
	return indexVersionInfo(v), nil
}

// UpdateBuildResult 回写构建产物元数据；校验版本仍为 building、双路路径形状、checksum 格式。
// Step 3B：FAISS 与 BM25 双路产物必须同时回写，缺一路或路径形状不符都会被拒。
func (s *KnowledgeIndexService) UpdateBuildResult(ctx context.Context, id uint64, req request.KnowledgeIndexBuildResultReq) (*response.KnowledgeIndexVersionInfo, error) {
	v, err := s.repo.GetIndexVersion(ctx, id)
	if err != nil {
		return nil, normalizeIndexError(err)
	}
	if v == nil {
		return nil, errcode.ErrKnowledgeIndexNotFound.WithDetail("索引版本 %d 不存在", id)
	}
	if v.Status != "building" {
		return nil, errcode.ErrKnowledgeIndexConflict.WithDetail("索引版本 %d 当前状态 %s，不能回写构建结果", id, v.Status)
	}
	if req.ChunkCount == 0 {
		return nil, errcode.ErrKnowledgeImportInvalid.WithDetail("chunk_count 必须大于 0")
	}
	expectedFAISS := fmt.Sprintf("%s/%d/faiss.index", v.Scope, v.ID)
	if req.FAISSPath != expectedFAISS {
		return nil, errcode.ErrKnowledgeImportInvalid.WithDetail("faiss_path 必须是 %q，收到 %q", expectedFAISS, req.FAISSPath)
	}
	// Step 3B：BM25 产物路径同样是服务端唯一确定的形状，缺省或指向其它版本都会拒绝。
	expectedBM25 := fmt.Sprintf("%s/%d/bm25.index", v.Scope, v.ID)
	if req.BM25Path != expectedBM25 {
		return nil, errcode.ErrKnowledgeImportInvalid.WithDetail("bm25_path 必须是 %q，收到 %q", expectedBM25, req.BM25Path)
	}
	checksum := strings.ToLower(strings.TrimSpace(req.Checksum))
	if !knowledgeChecksumPattern.MatchString(checksum) {
		return nil, errcode.ErrKnowledgeImportInvalid.WithDetail("checksum 必须是 64 位小写十六进制")
	}
	if err := s.repo.UpdateIndexVersionBuildResult(ctx, id, req.ChunkCount, req.FAISSPath, req.BM25Path, checksum, nil); err != nil {
		return nil, normalizeIndexError(err)
	}
	updated, err := s.repo.GetIndexVersion(ctx, id)
	if err != nil {
		return nil, normalizeIndexError(err)
	}
	return indexVersionInfo(updated), nil
}

// Activate 激活索引版本（building → active，旧 active → retired），复用 Step 1 事务与行锁。
func (s *KnowledgeIndexService) Activate(ctx context.Context, id uint64) (*response.KnowledgeIndexVersionInfo, error) {
	if err := s.repo.ActivateIndexVersion(ctx, id); err != nil {
		return nil, normalizeIndexError(err)
	}
	updated, err := s.repo.GetIndexVersion(ctx, id)
	if err != nil {
		return nil, normalizeIndexError(err)
	}
	if updated == nil {
		return nil, errcode.ErrKnowledgeIndexNotFound.WithDetail("索引版本 %d 不存在", id)
	}
	return indexVersionInfo(updated), nil
}

// Fail 把构建失败的版本标记为 failed；旧 active 不受影响。
func (s *KnowledgeIndexService) Fail(ctx context.Context, id uint64) (*response.KnowledgeIndexVersionInfo, error) {
	if err := s.repo.FailIndexVersion(ctx, id); err != nil {
		return nil, normalizeIndexError(err)
	}
	updated, err := s.repo.GetIndexVersion(ctx, id)
	if err != nil {
		return nil, normalizeIndexError(err)
	}
	if updated == nil {
		return nil, errcode.ErrKnowledgeIndexNotFound.WithDetail("索引版本 %d 不存在", id)
	}
	return indexVersionInfo(updated), nil
}

// ValidateChunks 回表校验检索候选切片；不符合当前公共索引口径的切片被丢弃。
func (s *KnowledgeIndexService) ValidateChunks(ctx context.Context, req request.KnowledgeChunkValidateReq) (*response.KnowledgeChunkValidation, error) {
	scope, err := normalizePublicScope(req.Scope)
	if err != nil {
		return nil, err
	}
	if len(req.Chunks) == 0 {
		return nil, errcode.ErrKnowledgeImportInvalid.WithDetail("chunks 不能为空")
	}
	if len(req.Chunks) > knowledgeIndexMaxValidate {
		return nil, errcode.ErrKnowledgeImportInvalid.WithDetail("chunks 数量超过上限 %d", knowledgeIndexMaxValidate)
	}
	ids := make([]uint64, 0, len(req.Chunks))
	seen := make(map[uint64]struct{}, len(req.Chunks))
	for i, ref := range req.Chunks {
		if ref.ChunkID == 0 {
			return nil, errcode.ErrKnowledgeImportInvalid.WithDetail("第 %d 个 chunk_id 必须大于 0", i)
		}
		if _, dup := seen[ref.ChunkID]; dup {
			return nil, errcode.ErrKnowledgeImportInvalid.WithDetail("chunk_id %d 重复", ref.ChunkID)
		}
		seen[ref.ChunkID] = struct{}{}
		ids = append(ids, ref.ChunkID)
	}
	valid, err := s.repo.ValidateCurrentChunks(ctx, scope, nil, ids)
	if err != nil {
		return nil, normalizeIndexError(err)
	}
	byID := make(map[uint64]entity.KnowledgeChunk, len(valid))
	docIDs := make([]uint64, 0, len(valid))
	seenDoc := make(map[uint64]struct{}, len(valid))
	for i := range valid {
		byID[valid[i].ID] = valid[i]
		if _, ok := seenDoc[valid[i].DocumentID]; ok {
			continue
		}
		seenDoc[valid[i].DocumentID] = struct{}{}
		docIDs = append(docIDs, valid[i].DocumentID)
	}
	docKeys, err := s.repo.DocumentKeysByIDs(ctx, docIDs)
	if err != nil {
		return nil, normalizeIndexError(err)
	}
	out := &response.KnowledgeChunkValidation{Items: make([]response.KnowledgeValidatedChunk, 0, len(ids))}
	for _, ref := range req.Chunks {
		c, ok := byID[ref.ChunkID]
		if !ok || c.DocumentID != ref.DocumentID || c.DocumentVersion != ref.DocumentVersion {
			out.RejectedCount++
			out.RejectedIDs = append(out.RejectedIDs, ref.ChunkID)
			continue
		}
		if ref.ContentHash != "" && c.ContentHash != strings.ToLower(ref.ContentHash) {
			out.RejectedCount++
			out.RejectedIDs = append(out.RejectedIDs, ref.ChunkID)
			continue
		}
		out.Items = append(out.Items, response.KnowledgeValidatedChunk{
			ChunkID:         c.ID,
			DocumentID:      c.DocumentID,
			DocumentKey:     docKeys[c.DocumentID],
			DocumentVersion: c.DocumentVersion,
			ChunkIndex:      c.ChunkIndex,
			ContentHash:     c.ContentHash,
			Content:         c.Content,
			TokenCount:      c.TokenCount,
		})
	}
	return out, nil
}

func normalizePublicScope(scope string) (string, error) {
	scope = strings.ToLower(strings.TrimSpace(scope))
	if scope == "" {
		scope = knowledgeIndexScopePublic
	}
	if scope != knowledgeIndexScopePublic {
		return "", errcode.ErrKnowledgeImportInvalid.WithDetail("本阶段仅支持 scope=public，收到 %q", scope)
	}
	return scope, nil
}

func validateIndexConfig(raw json.RawMessage) error {
	if len(raw) == 0 {
		return nil
	}
	if len(raw) > knowledgeIndexMaxConfigLen {
		return fmt.Errorf("超过 %d 字节", knowledgeIndexMaxConfigLen)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return fmt.Errorf("必须是 JSON 对象")
	}
	return walkMetadata(obj)
}

func indexVersionInfo(v *entity.KnowledgeIndexVersion) *response.KnowledgeIndexVersionInfo {
	if v == nil {
		return nil
	}
	info := &response.KnowledgeIndexVersionInfo{
		IndexVersionID:     v.ID,
		Scope:              v.Scope,
		EmbeddingModel:     v.EmbeddingModel,
		EmbeddingDimension: v.EmbeddingDimension,
		ChunkCount:         v.ChunkCount,
		Status:             v.Status,
		BuiltAt:            v.BuiltAt,
		CreatedAt:          v.CreatedAt,
	}
	if v.FAISSPath != nil {
		info.FAISSPath = *v.FAISSPath
	}
	if v.BM25Path != nil {
		info.BM25Path = *v.BM25Path
	}
	if v.Checksum != nil {
		info.Checksum = *v.Checksum
	}
	return info
}

func normalizeIndexError(err error) error {
	var e *errcode.Error
	if errors.As(err, &e) {
		return err
	}
	switch {
	case errors.Is(err, repository.ErrKnowledgeIndexVersionNotFound):
		return errcode.ErrKnowledgeIndexNotFound.WithDetail("%v", err)
	case errors.Is(err, repository.ErrKnowledgeIndexNotReady):
		return errcode.ErrKnowledgeIndexNotReady.WithDetail("%v", err)
	case errors.Is(err, repository.ErrKnowledgeIndexVersionNotBuildable),
		errors.Is(err, repository.ErrKnowledgeInvalidIndexPath),
		errors.Is(err, repository.ErrKnowledgeInvalidScope),
		errors.Is(err, repository.ErrKnowledgeOwnerMismatch):
		return errcode.ErrKnowledgeIndexConflict.WithDetail("%v", err)
	}
	return err
}
