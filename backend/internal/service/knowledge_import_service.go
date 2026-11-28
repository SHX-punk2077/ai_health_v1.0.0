package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	knowledgeMaxChunks        = 2000
	knowledgeMaxChunkRunes    = 20000
	knowledgeMaxMetadataBytes = 4096
)

var (
	knowledgeDocKeyPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{1,127}$`)
	knowledgeHex64Pattern   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	knowledgeDrivePattern   = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
	knowledgeMetadataBanned = map[string]struct{}{
		"path": {}, "file": {}, "filename": {}, "localpath": {}, "local_path": {},
		"directory": {}, "dir": {}, "root": {},
	}
)

// KnowledgeImportService 处理 RAG Sidecar 的公共文档导入。
//
// 该 Service 只服务内部 Sidecar，不暴露给普通用户：
//   - 强制 public + owner_user_id=NULL，请求体无法指定私有归属；
//   - 强制 review_status=pending，未审核内容不会进入公共索引；
//   - 内容未变不新建版本；内容变化则整版追加切片并推进版本，旧切片原样保留；
//   - 切片写入与文档版本推进在同一事务内完成，失败不会留下半成品当前版本。
type KnowledgeImportService struct {
	repo *repository.KnowledgeRepo
}

func NewKnowledgeImportService(repo *repository.KnowledgeRepo) *KnowledgeImportService {
	return &KnowledgeImportService{repo: repo}
}

type validatedChunk struct {
	index       uint32
	content     string
	contentHash string
	tokenCount  uint32
	headingPath *string
	pageNo      *uint32
	metadata    json.RawMessage
}

type validatedImport struct {
	req         request.KnowledgeImportReq
	chunks      []validatedChunk
	publishedAt *time.Time
	fetchedAt   *time.Time
}

// ImportPublicDocument 幂等导入一份公共文档。
func (s *KnowledgeImportService) ImportPublicDocument(ctx context.Context, req request.KnowledgeImportReq) (*response.KnowledgeImportResult, error) {
	v, err := validateImport(req)
	if err != nil {
		return nil, err
	}
	var out *response.KnowledgeImportResult
	err = s.repo.WithTx(ctx, func(tx *repository.KnowledgeRepo) error {
		doc, err := tx.GetPublicDocumentByKeyForUpdate(ctx, v.req.DocKey)
		if err != nil {
			return err
		}
		if doc == nil {
			created, err := createPublicDocument(ctx, tx, v)
			if err != nil {
				return err
			}
			out = resultOf(created, true)
			return nil
		}
		if doc.ContentHash == v.req.ContentHash {
			// 内容未变：只同步来源元数据，不动版本、切片与审核状态。
			applyMetadata(doc, v)
			doc.UpdatedAt = time.Now().UTC()
			if err := tx.UpdateDocument(ctx, doc); err != nil {
				return err
			}
			out = resultOf(doc, false)
			return nil
		}
		return advanceDocumentVersion(ctx, tx, doc, v, &out)
	})
	if err != nil {
		return nil, normalizeImportError(err)
	}
	return out, nil
}

// GetPublicDocumentStatus 按 doc_key 查询公共文档当前版本与处理状态。
func (s *KnowledgeImportService) GetPublicDocumentStatus(ctx context.Context, docKey string) (*response.KnowledgeDocumentStatus, error) {
	if !knowledgeDocKeyPattern.MatchString(docKey) {
		return nil, errcode.ErrKnowledgeImportInvalid.WithDetail("doc_key 不合法")
	}
	doc, err := s.repo.GetDocumentByKey(ctx, docKey, entity.KnowledgeVisibilityPublic, nil)
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, errcode.ErrKnowledgeDocumentNotFound.WithDetail("doc_key=%s", docKey)
	}
	return &response.KnowledgeDocumentStatus{
		DocumentID:   doc.ID,
		DocKey:       doc.DocKey,
		Title:        doc.Title,
		Version:      doc.Version,
		ChunkCount:   doc.ChunkCount,
		ContentHash:  doc.ContentHash,
		Status:       doc.Status,
		ReviewStatus: doc.ReviewStatus,
		Visibility:   doc.Visibility,
		UpdatedAt:    doc.UpdatedAt,
	}, nil
}

func createPublicDocument(ctx context.Context, tx *repository.KnowledgeRepo, v *validatedImport) (*entity.KnowledgeDocument, error) {
	now := time.Now().UTC()
	doc := &entity.KnowledgeDocument{
		DocKey:       v.req.DocKey,
		Title:        strings.TrimSpace(v.req.Title),
		Category:     strings.TrimSpace(v.req.Category),
		SourceType:   v.req.SourceType,
		SourceName:   trimPtr(v.req.SourceName),
		SourceURL:    trimPtr(v.req.SourceURL),
		Publisher:    trimPtr(v.req.Publisher),
		PublishedAt:  v.publishedAt,
		FetchedAt:    v.fetchedAt,
		License:      trimPtr(v.req.License),
		Language:     v.req.Language,
		ContentHash:  v.req.ContentHash,
		Version:      1,
		Status:       entity.KnowledgeDocumentStatusDraft,
		ReviewStatus: entity.KnowledgeReviewPending,
		Visibility:   entity.KnowledgeVisibilityPublic,
		OwnerUserID:  nil,
		ChunkCount:   uint32(len(v.chunks)),
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := tx.CreateDocument(ctx, doc); err != nil {
		return nil, err
	}
	if err := tx.CreateChunks(ctx, buildChunks(doc.ID, doc.Version, v.chunks)); err != nil {
		return nil, err
	}
	return doc, nil
}

func advanceDocumentVersion(ctx context.Context, tx *repository.KnowledgeRepo, doc *entity.KnowledgeDocument, v *validatedImport, out **response.KnowledgeImportResult) error {
	newVersion := doc.Version + 1
	chunks := buildChunks(doc.ID, newVersion, v.chunks)
	if err := tx.CreateChunks(ctx, chunks); err != nil {
		return err
	}
	now := time.Now().UTC()
	doc.Title = strings.TrimSpace(v.req.Title)
	doc.Category = strings.TrimSpace(v.req.Category)
	doc.SourceType = v.req.SourceType
	doc.SourceName = trimPtr(v.req.SourceName)
	doc.SourceURL = trimPtr(v.req.SourceURL)
	doc.Publisher = trimPtr(v.req.Publisher)
	doc.PublishedAt = v.publishedAt
	doc.FetchedAt = v.fetchedAt
	doc.License = trimPtr(v.req.License)
	doc.Language = v.req.Language
	doc.ContentHash = v.req.ContentHash
	doc.Version = newVersion
	doc.ChunkCount = uint32(len(chunks))
	// 新内容未审核：退回 draft/pending，避免未审核版本被公共索引使用。
	doc.Status = entity.KnowledgeDocumentStatusDraft
	doc.ReviewStatus = entity.KnowledgeReviewPending
	doc.ReviewedBy = nil
	doc.ReviewedAt = nil
	doc.UpdatedAt = now
	if err := tx.UpdateDocument(ctx, doc); err != nil {
		return err
	}
	*out = resultOf(doc, true)
	return nil
}

func buildChunks(documentID uint64, version uint32, input []validatedChunk) []entity.KnowledgeChunk {
	chunks := make([]entity.KnowledgeChunk, 0, len(input))
	for _, c := range input {
		chunks = append(chunks, entity.KnowledgeChunk{
			DocumentID:      documentID,
			DocumentVersion: version,
			ChunkIndex:      c.index,
			Content:         c.content,
			ContentHash:     c.contentHash,
			TokenCount:      c.tokenCount,
			HeadingPath:     c.headingPath,
			PageNo:          c.pageNo,
			Metadata:        c.metadata,
			Status:          entity.KnowledgeChunkStatusActive,
		})
	}
	return chunks
}

func applyMetadata(doc *entity.KnowledgeDocument, v *validatedImport) {
	doc.Title = strings.TrimSpace(v.req.Title)
	doc.Category = strings.TrimSpace(v.req.Category)
	doc.SourceType = v.req.SourceType
	doc.SourceName = trimPtr(v.req.SourceName)
	doc.SourceURL = trimPtr(v.req.SourceURL)
	doc.Publisher = trimPtr(v.req.Publisher)
	doc.PublishedAt = v.publishedAt
	doc.FetchedAt = v.fetchedAt
	doc.License = trimPtr(v.req.License)
	if v.req.Language != "" {
		doc.Language = v.req.Language
	}
}

func resultOf(doc *entity.KnowledgeDocument, createdNewVersion bool) *response.KnowledgeImportResult {
	return &response.KnowledgeImportResult{
		DocumentID:        doc.ID,
		DocKey:            doc.DocKey,
		Version:           doc.Version,
		CreatedNewVersion: createdNewVersion,
		ChunkCount:        doc.ChunkCount,
		ContentHash:       doc.ContentHash,
		Status:            doc.Status,
		ReviewStatus:      doc.ReviewStatus,
		UpdatedAt:         doc.UpdatedAt,
	}
}

func validateImport(req request.KnowledgeImportReq) (*validatedImport, error) {
	bad := func(format string, args ...any) error {
		return errcode.ErrKnowledgeImportInvalid.WithDetail(format, args...)
	}
	req.DocKey = strings.TrimSpace(req.DocKey)
	if !knowledgeDocKeyPattern.MatchString(req.DocKey) {
		return nil, bad("doc_key 只允许字母、数字、点、下划线、连字符且不少于 2 位")
	}
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" || utf8.RuneCountInString(req.Title) > 255 {
		return nil, bad("title 必填且不超过 255 字符")
	}
	req.Category = strings.TrimSpace(req.Category)
	if req.Category == "" || utf8.RuneCountInString(req.Category) > 50 {
		return nil, bad("category 必填且不超过 50 字符")
	}
	switch req.SourceType {
	case "txt", "md", "pdf":
	default:
		return nil, bad("source_type 只支持 txt/md/pdf")
	}
	for name, p := range map[string]*string{
		"source_name": req.SourceName, "source_url": req.SourceURL,
		"publisher": req.Publisher, "license": req.License,
	} {
		if p != nil && utf8.RuneCountInString(*p) > 1000 {
			return nil, bad("%s 超长", name)
		}
	}
	if !knowledgeHex64Pattern.MatchString(req.ContentHash) {
		return nil, bad("content_hash 必须是 64 位小写 SHA-256")
	}
	req.Language = strings.TrimSpace(req.Language)
	if req.Language == "" {
		req.Language = "zh-CN"
	}
	if utf8.RuneCountInString(req.Language) > 20 {
		return nil, bad("language 超长")
	}

	v := &validatedImport{req: req}
	if req.PublishedAt != nil && strings.TrimSpace(*req.PublishedAt) != "" {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(*req.PublishedAt))
		if err != nil {
			return nil, bad("published_at 必须是 YYYY-MM-DD")
		}
		v.publishedAt = &t
	}
	if req.FetchedAt != nil && strings.TrimSpace(*req.FetchedAt) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(*req.FetchedAt))
		if err != nil {
			return nil, bad("fetched_at 必须是 RFC3339")
		}
		t = t.UTC()
		v.fetchedAt = &t
	}

	if len(req.Chunks) == 0 {
		return nil, bad("chunks 不能为空")
	}
	if len(req.Chunks) > knowledgeMaxChunks {
		return nil, bad("chunks 数量超过上限 %d", knowledgeMaxChunks)
	}
	v.chunks = make([]validatedChunk, 0, len(req.Chunks))
	for i, c := range req.Chunks {
		if c.ChunkIndex != uint32(i) {
			return nil, bad("chunk_index 必须从 0 连续递增（第 %d 个为 %d）", i, c.ChunkIndex)
		}
		if strings.TrimSpace(c.Content) == "" {
			return nil, bad("第 %d 个切片内容为空", i)
		}
		if utf8.RuneCountInString(c.Content) > knowledgeMaxChunkRunes {
			return nil, bad("第 %d 个切片超过 %d 字符", i, knowledgeMaxChunkRunes)
		}
		sum := sha256.Sum256([]byte(c.Content))
		actual := hex.EncodeToString(sum[:])
		if c.ContentHash != actual {
			return nil, errcode.ErrKnowledgeChunkHashMismatch.WithDetail("第 %d 个切片 content_hash 与正文不一致", i)
		}
		if c.TokenCount == 0 {
			return nil, bad("第 %d 个切片 token_count 必须大于 0（字符估算值）", i)
		}
		if c.HeadingPath != nil && utf8.RuneCountInString(*c.HeadingPath) > 512 {
			return nil, bad("第 %d 个切片 heading_path 超过 512 字符", i)
		}
		if c.PageNo != nil && *c.PageNo == 0 {
			return nil, bad("第 %d 个切片 page_no 必须从 1 开始", i)
		}
		if err := validateChunkMetadata(c.Metadata); err != nil {
			return nil, bad("第 %d 个切片 metadata 不合法: %v", i, err)
		}
		v.chunks = append(v.chunks, validatedChunk{
			index:       c.ChunkIndex,
			content:     c.Content,
			contentHash: c.ContentHash,
			tokenCount:  c.TokenCount,
			headingPath: trimPtr(c.HeadingPath),
			pageNo:      c.PageNo,
			metadata:    c.Metadata,
		})
	}
	return v, nil
}

func validateChunkMetadata(raw json.RawMessage) error {
	if len(raw) == 0 {
		return nil
	}
	if len(raw) > knowledgeMaxMetadataBytes {
		return fmt.Errorf("超过 %d 字节", knowledgeMaxMetadataBytes)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return fmt.Errorf("必须是 JSON 对象")
	}
	return walkMetadata(obj)
}

func walkMetadata(v any) error {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			if _, banned := knowledgeMetadataBanned[strings.ToLower(k)]; banned {
				return fmt.Errorf("不允许携带路径字段 %q", k)
			}
			if err := walkMetadata(child); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range x {
			if err := walkMetadata(child); err != nil {
				return err
			}
		}
	case string:
		if strings.HasPrefix(x, "/") || strings.Contains(x, "\\") || knowledgeDrivePattern.MatchString(x) {
			return fmt.Errorf("不允许携带绝对路径")
		}
	}
	return nil
}

func trimPtr(p *string) *string {
	if p == nil {
		return nil
	}
	s := strings.TrimSpace(*p)
	if s == "" {
		return nil
	}
	return &s
}

func normalizeImportError(err error) error {
	var e *errcode.Error
	if errors.As(err, &e) {
		return err
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "duplicate entry") || strings.Contains(msg, "error 1062") {
		return errcode.ErrKnowledgeImportConflict.WithDetail("文档或切片已被并发写入: %v", err)
	}
	return err
}
