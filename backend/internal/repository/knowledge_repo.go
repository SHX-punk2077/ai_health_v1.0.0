package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"ai_health/internal/model/entity"
)

// 知识库 Repository 只做持久化与数据完整性校验，不做业务权限判断：
//   - 私有范围查询必须显式传入 owner_user_id，公共范围查询永远附加 owner_user_id IS NULL；
//   - 不提供任意 SQL、任意文件读写能力，索引产物只保存应用内部相对路径；
//   - 文档物理删除被外键 RESTRICT 禁止，删除语义统一走软删 + 禁用切片。

var (
	// ErrKnowledgeInvalidVisibility visibility 不是 public/private。
	ErrKnowledgeInvalidVisibility = errors.New("knowledge: visibility 必须是 public 或 private")
	// ErrKnowledgeOwnerMismatch 可见性/索引范围与 owner_user_id 不一致。
	ErrKnowledgeOwnerMismatch = errors.New("knowledge: public 范围必须无 owner，private/user 范围必须显式 owner")
	// ErrKnowledgeInvalidScope 索引 scope 不是 public/user。
	ErrKnowledgeInvalidScope = errors.New("knowledge: scope 必须是 public 或 user")
	// ErrKnowledgeInvalidIndexPath 索引产物路径不是应用内部相对路径。
	ErrKnowledgeInvalidIndexPath = errors.New("knowledge: 索引产物路径必须是应用内部相对路径")
	// ErrKnowledgeIndexVersionNotFound 索引版本不存在。
	ErrKnowledgeIndexVersionNotFound = errors.New("knowledge: 索引版本不存在")
	// ErrKnowledgeIndexVersionNotBuildable 索引版本当前状态不允许该操作。
	ErrKnowledgeIndexVersionNotBuildable = errors.New("knowledge: 索引版本状态不允许该操作")
	// ErrKnowledgeIndexNotReady 索引产物未落库，不能激活。
	ErrKnowledgeIndexNotReady = errors.New("knowledge: 索引产物未就绪，不能激活")
)

const knowledgeChunkBatchSize = 200

// knowledgeDocumentMutableColumns 文档允许被 UpdateDocument 修改的列。
// doc_key 是稳定业务键，创建后不可改；owner_scope 为生成列，不可写。
// 注意：GORM 的 Select 传单个逗号字符串会被当作一个列名，必须传切片。
var knowledgeDocumentMutableColumns = []string{
	"title", "category", "source_type", "source_name", "source_url", "publisher",
	"published_at", "fetched_at", "license", "language", "content_hash", "version",
	"status", "review_status", "reviewed_by", "reviewed_at", "visibility",
	"owner_user_id", "chunk_count", "updated_at",
}

// KnowledgeRepo 知识库文档、切片与索引版本。
type KnowledgeRepo struct {
	db *gorm.DB
}

func NewKnowledgeRepo(db *gorm.DB) *KnowledgeRepo { return &KnowledgeRepo{db: db} }

func (r *KnowledgeRepo) DB() *gorm.DB { return r.db }

// WithTx 在单个事务里执行 fn，fn 拿到的 Repository 绑定该事务。
// 供 Service 组合「写切片 + 推进文档版本」这类必须原子完成的操作；
// 事务内仍复用上面的隔离校验，不会绕过 public/private 约束。
func (r *KnowledgeRepo) WithTx(ctx context.Context, fn func(tx *KnowledgeRepo) error) error {
	if fn == nil {
		return errors.New("knowledge: WithTx 缺少回调")
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(&KnowledgeRepo{db: tx})
	})
}

// ---------- 文档 ----------

// CreateDocument 新增文档。owner_scope 由数据库生成列维护，这里只校验隔离一致性。
func (r *KnowledgeRepo) CreateDocument(ctx context.Context, doc *entity.KnowledgeDocument) error {
	if err := validateVisibilityOwner(doc.Visibility, doc.OwnerUserID); err != nil {
		return err
	}
	return r.db.WithContext(ctx).Create(doc).Error
}

// GetDocumentByID 按主键读取，未找到返回 (nil, nil)。
func (r *KnowledgeRepo) GetDocumentByID(ctx context.Context, id uint64) (*entity.KnowledgeDocument, error) {
	var doc entity.KnowledgeDocument
	err := r.db.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&doc).Error
	if err != nil || doc.ID == 0 {
		return nil, err
	}
	return &doc, nil
}

// ListPublicDocumentsByIDs 按主键批量读取公共文档，用于把检索命中整理成可展示的来源信息。
// 只返回 visibility=public、owner_user_id IS NULL、status=active、review_status=approved 且未软删的文档；
// 不满足条件的 id 直接缺席，调用方必须容忍数量少于请求数。
func (r *KnowledgeRepo) ListPublicDocumentsByIDs(ctx context.Context, ids []uint64) ([]entity.KnowledgeDocument, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) > 100 {
		return nil, fmt.Errorf("ListPublicDocumentsByIDs: 单次最多 100 个 id，收到 %d", len(ids))
	}
	var docs []entity.KnowledgeDocument
	err := r.db.WithContext(ctx).
		Where("visibility = ? AND owner_user_id IS NULL AND status = ? AND review_status = ?",
			"public", "active", "approved").
		Where("id IN ?", ids).
		Order("id ASC").
		Find(&docs).Error
	if err != nil {
		return nil, err
	}
	return docs, nil
}

// GetDocumentByKey 在指定 namespace 内按 doc_key 读取。
// public 只查 owner_user_id IS NULL 的公共文档；private 必须显式 owner_user_id。
// 不同 namespace 可以有相同 doc_key。
func (r *KnowledgeRepo) GetDocumentByKey(ctx context.Context, docKey, visibility string, ownerUserID *uint64) (*entity.KnowledgeDocument, error) {
	q, err := r.scopeDocuments(visibility, ownerUserID)
	if err != nil {
		return nil, err
	}
	var doc entity.KnowledgeDocument
	if err := q.Where("doc_key = ?", docKey).Limit(1).Find(&doc).Error; err != nil {
		return nil, err
	}
	if doc.ID == 0 {
		return nil, nil
	}
	return &doc, nil
}

// GetPublicDocumentByKeyForUpdate 在一个事务内按 doc_key 锁定公共文档行，供导入流程串行化同一文档的版本推进。
// 未找到返回 (nil, nil)。这里只查 visibility=public 且 owner_user_id IS NULL，私有文档永远不会命中。
func (r *KnowledgeRepo) GetPublicDocumentByKeyForUpdate(ctx context.Context, docKey string) (*entity.KnowledgeDocument, error) {
	var doc entity.KnowledgeDocument
	err := r.db.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("visibility = ? AND owner_user_id IS NULL AND doc_key = ?", "public", docKey).
		Limit(1).Find(&doc).Error
	if err != nil || doc.ID == 0 {
		return nil, err
	}
	return &doc, nil
}

// ListDocuments 按范围分页列出文档；status 可选过滤。公共列表不会读到任何私有文档。
func (r *KnowledgeRepo) ListDocuments(ctx context.Context, visibility string, ownerUserID *uint64, status *string, offset, limit int) ([]entity.KnowledgeDocument, int64, error) {
	base := func() *gorm.DB {
		q, err := r.scopeDocuments(visibility, ownerUserID)
		if err != nil {
			return nil
		}
		return q
	}
	q := base()
	if q == nil {
		_, err := r.scopeDocuments(visibility, ownerUserID)
		return nil, 0, err
	}
	if status != nil {
		q = q.Where("status = ?", *status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []entity.KnowledgeDocument
	err := q.Order("id DESC").Offset(offset).Limit(limit).Find(&list).Error
	return list, total, err
}

// UpdateDocument 更新文档可变列；doc_key 不可变。
// 修改 visibility/owner_user_id 时必须与调用方传入的隔离语义一致，否则返回错误。
func (r *KnowledgeRepo) UpdateDocument(ctx context.Context, doc *entity.KnowledgeDocument) error {
	if doc.ID == 0 {
		return errors.New("knowledge: 更新文档缺少 id")
	}
	if err := validateVisibilityOwner(doc.Visibility, doc.OwnerUserID); err != nil {
		return err
	}
	return r.db.WithContext(ctx).Model(&entity.KnowledgeDocument{}).
		Where("id = ?", doc.ID).
		Select(knowledgeDocumentMutableColumns).
		Updates(doc).Error
}

// SoftDeleteDocument 软删文档，并在同一事务内把该文档全部切片置为 disabled，
// 使已激活索引中的向量立刻失效（检索回表时会过滤 disabled）。
// 物理删除被 knowledge_chunk.document_id 的 RESTRICT 外键禁止。
func (r *KnowledgeRepo) SoftDeleteDocument(ctx context.Context, id uint64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Where("id = ?", id).Delete(&entity.KnowledgeDocument{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Model(&entity.KnowledgeChunk{}).
			Where("document_id = ? AND status <> ?", id, "disabled").
			Update("status", "disabled").Error
	})
}

// ---------- 切片 ----------

// CreateChunks 批量写入某个文档版本的切片，单事务保证全成或全败。
// 同版本 chunk_index 重复会由唯一索引拒绝；旧版本切片不在此处覆盖。
func (r *KnowledgeRepo) CreateChunks(ctx context.Context, chunks []entity.KnowledgeChunk) error {
	if len(chunks) == 0 {
		return nil
	}
	for i := range chunks {
		c := &chunks[i]
		if c.DocumentID == 0 || c.DocumentVersion == 0 || c.Content == "" || c.ContentHash == "" {
			return fmt.Errorf("knowledge: 第 %d 个切片缺少 document_id/document_version/content/content_hash", i)
		}
		if c.Status == "" {
			c.Status = "active"
		}
		if c.Status != "active" && c.Status != "disabled" {
			return fmt.Errorf("knowledge: 第 %d 个切片 status=%q 非法", i, c.Status)
		}
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.CreateInBatches(chunks, knowledgeChunkBatchSize).Error
	})
}

// GetChunksByDocumentVersion 读取某文档某版本的全部切片，按 chunk_index 升序。
// 不附加 document.status 过滤，调用方可继续读取旧版本切片（索引切换期需要）。
func (r *KnowledgeRepo) GetChunksByDocumentVersion(ctx context.Context, documentID uint64, version uint32) ([]entity.KnowledgeChunk, error) {
	var list []entity.KnowledgeChunk
	err := r.db.WithContext(ctx).
		Where("document_id = ? AND document_version = ?", documentID, version).
		Order("chunk_index ASC").
		Find(&list).Error
	return list, err
}

// GetChunk 按切片 ID 回表，检索命中 FAISS 向量 ID 后使用。
func (r *KnowledgeRepo) GetChunk(ctx context.Context, id uint64) (*entity.KnowledgeChunk, error) {
	var c entity.KnowledgeChunk
	err := r.db.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&c).Error
	if err != nil || c.ID == 0 {
		return nil, err
	}
	return &c, nil
}

// ListCurrentChunksByScope 列出某 scope 当前可索引切片：
//   - 只取 chunk.status=active 且 chunk.document_version = document.version 的切片；
//   - public 额外要求 visibility=public、owner IS NULL、status=active、review_status=approved；
//   - user 必须显式 owner_user_id，且永远附加 visibility=private。
//
// 这是“索引版本使用哪些切片”的查询口径，排序稳定便于构建与校验。
func (r *KnowledgeRepo) ListCurrentChunksByScope(ctx context.Context, scope string, ownerUserID *uint64) ([]entity.KnowledgeChunk, error) {
	if _, err := validateScopeOwner(scope, ownerUserID); err != nil {
		return nil, err
	}
	q := r.db.WithContext(ctx).Model(&entity.KnowledgeChunk{}).
		Joins("JOIN knowledge_document AS d ON d.id = knowledge_chunk.document_id").
		Where("knowledge_chunk.status = ?", "active").
		Where("knowledge_chunk.document_version = d.version").
		Where("d.deleted_at IS NULL")
	if scope == "public" {
		q = q.Where("d.visibility = ? AND d.owner_user_id IS NULL AND d.status = ? AND d.review_status = ?",
			"public", "active", "approved")
	} else {
		q = q.Where("d.visibility = ? AND d.owner_user_id = ?", "private", *ownerUserID)
	}
	var list []entity.KnowledgeChunk
	err := q.Order("knowledge_chunk.document_id ASC, knowledge_chunk.chunk_index ASC").Find(&list).Error
	return list, err
}

// ListCurrentChunksByScopePage 分页版 ListCurrentChunksByScope，按 chunk.id 升序游标翻页。
// 索引构建分页拉取切片，避免一次性把全库切片读进内存；过滤口径与构建完全一致。
func (r *KnowledgeRepo) ListCurrentChunksByScopePage(ctx context.Context, scope string, ownerUserID *uint64, afterID uint64, limit int) ([]entity.KnowledgeChunk, error) {
	if limit <= 0 {
		return nil, errors.New("knowledge: limit 必须大于 0")
	}
	q, err := r.currentChunkScopeQuery(ctx, scope, ownerUserID)
	if err != nil {
		return nil, err
	}
	if afterID > 0 {
		q = q.Where("knowledge_chunk.id > ?", afterID)
	}
	var list []entity.KnowledgeChunk
	err = q.Order("knowledge_chunk.id ASC").Limit(limit).Find(&list).Error
	return list, err
}

// ValidateCurrentChunks 回表校验检索命中的切片是否仍然有效。
// 复用索引构建同一套过滤口径（active/当前版本/未删除/public+approved），
// 因此已下线、已删除或版本过期的切片不会出现在返回结果里。
func (r *KnowledgeRepo) ValidateCurrentChunks(ctx context.Context, scope string, ownerUserID *uint64, ids []uint64) ([]entity.KnowledgeChunk, error) {
	q, err := r.currentChunkScopeQuery(ctx, scope, ownerUserID)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	var list []entity.KnowledgeChunk
	err = q.Where("knowledge_chunk.id IN ?", ids).Order("knowledge_chunk.id ASC").Find(&list).Error
	return list, err
}

// DocumentKeysByIDs 批量读取文档 id → doc_key 映射。
// 只用于把检索/引用结果关联到稳定业务键（评测与可观测），不参与可见性或权限判断：
// 调用方必须先通过 ValidateCurrentChunks 等口径确认切片仍有效，再补充 doc_key。
func (r *KnowledgeRepo) DocumentKeysByIDs(ctx context.Context, ids []uint64) (map[uint64]string, error) {
	keys := make(map[uint64]string, len(ids))
	if len(ids) == 0 {
		return keys, nil
	}
	var rows []struct {
		ID     uint64
		DocKey string
	}
	err := r.db.WithContext(ctx).
		Model(&entity.KnowledgeDocument{}).
		Select("id, doc_key").
		Where("id IN ?", ids).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		keys[row.ID] = row.DocKey
	}
	return keys, nil
}

// currentChunkScopeQuery 构造「某 scope 当前可索引切片」查询，两个入口共用，避免口径漂移。
func (r *KnowledgeRepo) currentChunkScopeQuery(ctx context.Context, scope string, ownerUserID *uint64) (*gorm.DB, error) {
	if _, err := validateScopeOwner(scope, ownerUserID); err != nil {
		return nil, err
	}
	q := r.db.WithContext(ctx).Model(&entity.KnowledgeChunk{}).
		Joins("JOIN knowledge_document AS d ON d.id = knowledge_chunk.document_id").
		Where("knowledge_chunk.status = ?", "active").
		Where("knowledge_chunk.document_version = d.version").
		Where("d.deleted_at IS NULL")
	if scope == "public" {
		return q.Where("d.visibility = ? AND d.owner_user_id IS NULL AND d.status = ? AND d.review_status = ?",
			"public", "active", "approved"), nil
	}
	return q.Where("d.visibility = ? AND d.owner_user_id = ?", "private", *ownerUserID), nil
}

// ---------- 索引版本 ----------

// CreateIndexVersion 创建 building 状态的索引版本，供应用侧构建产物。
// 只接受应用内部相对路径；同一 scope 的 active 唯一性由数据库唯一索引兜底。
func (r *KnowledgeRepo) CreateIndexVersion(ctx context.Context, v *entity.KnowledgeIndexVersion) error {
	if _, err := validateScopeOwner(v.Scope, v.OwnerUserID); err != nil {
		return err
	}
	if v.EmbeddingModel == "" {
		return errors.New("knowledge: embedding_model 不能为空")
	}
	if v.EmbeddingDimension == 0 {
		return errors.New("knowledge: embedding_dimension 必须大于 0")
	}
	if v.Status == "" {
		v.Status = "building"
	}
	if v.Status != "building" {
		return fmt.Errorf("%w: 新建索引版本状态只能是 building", ErrKnowledgeIndexVersionNotBuildable)
	}
	if err := validateArtifactPath(v.FAISSPath); err != nil {
		return err
	}
	if err := validateArtifactPath(v.BM25Path); err != nil {
		return err
	}
	return r.db.WithContext(ctx).Create(v).Error
}

// GetIndexVersion 按主键读取索引版本，未找到返回 (nil, nil)。
func (r *KnowledgeRepo) GetIndexVersion(ctx context.Context, id uint64) (*entity.KnowledgeIndexVersion, error) {
	var v entity.KnowledgeIndexVersion
	err := r.db.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&v).Error
	if err != nil || v.ID == 0 {
		return nil, err
	}
	return &v, nil
}

// GetActiveIndexVersion 读取某 scope 当前 active 索引版本，未找到返回 (nil, nil)。
// public 只查 owner IS NULL；user 必须显式 owner_user_id。
func (r *KnowledgeRepo) GetActiveIndexVersion(ctx context.Context, scope string, ownerUserID *uint64) (*entity.KnowledgeIndexVersion, error) {
	if _, err := validateScopeOwner(scope, ownerUserID); err != nil {
		return nil, err
	}
	q := r.db.WithContext(ctx).Where("scope = ? AND status = ?", scope, "active")
	if scope == "public" {
		q = q.Where("owner_user_id IS NULL")
	} else {
		q = q.Where("owner_user_id = ?", *ownerUserID)
	}
	var v entity.KnowledgeIndexVersion
	if err := q.Limit(1).Find(&v).Error; err != nil {
		return nil, err
	}
	if v.ID == 0 {
		return nil, nil
	}
	return &v, nil
}

// ListIndexVersions 按 scope 分页列出索引版本（含 retired/failed），按 id 倒序。
func (r *KnowledgeRepo) ListIndexVersions(ctx context.Context, scope string, ownerUserID *uint64, offset, limit int) ([]entity.KnowledgeIndexVersion, int64, error) {
	if _, err := validateScopeOwner(scope, ownerUserID); err != nil {
		return nil, 0, err
	}
	q := r.db.WithContext(ctx).Model(&entity.KnowledgeIndexVersion{}).Where("scope = ?", scope)
	if scope == "public" {
		q = q.Where("owner_user_id IS NULL")
	} else {
		q = q.Where("owner_user_id = ?", *ownerUserID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []entity.KnowledgeIndexVersion
	err := q.Order("id DESC").Offset(offset).Limit(limit).Find(&list).Error
	return list, total, err
}

// UpdateIndexVersionBuildResult 写入构建产物元数据，仅允许 building 状态。
// 空路径/空 checksum 存 NULL；路径必须是应用内部相对路径。
func (r *KnowledgeRepo) UpdateIndexVersionBuildResult(ctx context.Context, id uint64, chunkCount uint32, faissPath, bm25Path, checksum string, config json.RawMessage) error {
	if err := validateArtifactPath(&faissPath); err != nil {
		return err
	}
	if err := validateArtifactPath(&bm25Path); err != nil {
		return err
	}
	updates := map[string]any{
		"chunk_count": chunkCount,
		"faiss_path":  nullableString(faissPath),
		"bm25_path":   nullableString(bm25Path),
		"checksum":    nullableString(checksum),
		"updated_at":  time.Now().UTC(),
	}
	if len(config) > 0 {
		updates["config"] = config
	}
	res := r.db.WithContext(ctx).Model(&entity.KnowledgeIndexVersion{}).
		Where("id = ? AND status = ?", id, "building").
		Updates(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrKnowledgeIndexVersionNotBuildable
	}
	return nil
}

// ActivateIndexVersion 把 building 版本切换为 active：
//  1. 行锁读取目标版本，校验仍为 building 且产物已就绪；
//  2. 行锁读取同 scope 的 active 版本并置为 retired（先退旧，再激活新，避免唯一键冲突）；
//  3. 条件更新目标为 active，built_at 记为切换时间；
//  4. 任一步失败整体回滚，旧 active 保持可用。
//
// 同一 scope 的并发激活被行锁串行化；数据库唯一索引 uk_knowledge_index_active_scope
// 作为最后一道兜底，绕过本方法直接写 active 会得到 1062。
func (r *KnowledgeRepo) ActivateIndexVersion(ctx context.Context, id uint64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var target entity.KnowledgeIndexVersion
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", id).Limit(1).Find(&target).Error; err != nil {
			return err
		}
		if target.ID == 0 {
			return ErrKnowledgeIndexVersionNotFound
		}
		if target.Status != "building" {
			return fmt.Errorf("%w: 当前状态 %s", ErrKnowledgeIndexVersionNotBuildable, target.Status)
		}
		// Step 3B：新版本必须是完整混合索引（faiss.index + bm25.index + checksum）才允许激活。
		// Step 3A 遗留的 active/retired 版本不会被再次激活，因此不受这一收紧影响；
		// 若存在 Step 3A 遗留的 building 版本（缺 bm25_path），激活会被拒并返回
		// ErrKnowledgeIndexNotReady，由调用方标记 failed 后按新流程重建。
		if target.FAISSPath == nil || *target.FAISSPath == "" ||
			target.BM25Path == nil || *target.BM25Path == "" ||
			target.Checksum == nil || *target.Checksum == "" {
			return ErrKnowledgeIndexNotReady
		}

		lockActive := func() *gorm.DB {
			q := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("scope = ? AND status = ? AND id <> ?", target.Scope, "active", target.ID)
			if target.OwnerUserID == nil {
				return q.Where("owner_user_id IS NULL")
			}
			return q.Where("owner_user_id = ?", *target.OwnerUserID)
		}
		var actives []entity.KnowledgeIndexVersion
		if err := lockActive().Find(&actives).Error; err != nil {
			return err
		}
		if len(actives) > 1 {
			return fmt.Errorf("knowledge: scope %s 存在 %d 个 active 索引版本，数据异常", target.Scope, len(actives))
		}
		now := time.Now().UTC()
		for i := range actives {
			if err := tx.Model(&entity.KnowledgeIndexVersion{}).
				Where("id = ? AND status = ?", actives[i].ID, "active").
				Updates(map[string]any{"status": "retired", "updated_at": now}).Error; err != nil {
				return err
			}
		}

		res := tx.Model(&entity.KnowledgeIndexVersion{}).
			Where("id = ? AND status = ?", target.ID, "building").
			Updates(map[string]any{"status": "active", "built_at": now, "updated_at": now})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrKnowledgeIndexVersionNotBuildable
		}
		return nil
	})
}

// FailIndexVersion 把构建失败的版本标记为 failed，幂等；active/retired 永不被改写，
// 因此构建失败不影响当前 active 索引继续服务。
func (r *KnowledgeRepo) FailIndexVersion(ctx context.Context, id uint64) error {
	res := r.db.WithContext(ctx).Model(&entity.KnowledgeIndexVersion{}).
		Where("id = ? AND status IN ?", id, []string{"building", "failed"}).
		Updates(map[string]any{"status": "failed", "updated_at": time.Now().UTC()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("%w: 只能把 building/failed 版本置为 failed", ErrKnowledgeIndexVersionNotBuildable)
	}
	return nil
}

// ---------- 内部校验 ----------

func (r *KnowledgeRepo) scopeDocuments(visibility string, ownerUserID *uint64) (*gorm.DB, error) {
	if err := validateVisibilityOwner(visibility, ownerUserID); err != nil {
		return nil, err
	}
	q := r.db.Model(&entity.KnowledgeDocument{})
	if visibility == "public" {
		return q.Where("visibility = ? AND owner_user_id IS NULL", "public"), nil
	}
	return q.Where("visibility = ? AND owner_user_id = ?", "private", *ownerUserID), nil
}

func validateVisibilityOwner(visibility string, ownerUserID *uint64) error {
	switch visibility {
	case "public":
		if ownerUserID != nil {
			return fmt.Errorf("%w: public 文档 owner_user_id 必须为 NULL", ErrKnowledgeOwnerMismatch)
		}
	case "private":
		if ownerUserID == nil {
			return fmt.Errorf("%w: private 文档必须显式 owner_user_id", ErrKnowledgeOwnerMismatch)
		}
	default:
		return fmt.Errorf("%w: %q", ErrKnowledgeInvalidVisibility, visibility)
	}
	return nil
}

func validateScopeOwner(scope string, ownerUserID *uint64) (string, error) {
	switch scope {
	case "public":
		if ownerUserID != nil {
			return "", fmt.Errorf("%w: public 索引 owner_user_id 必须为 NULL", ErrKnowledgeOwnerMismatch)
		}
	case "user":
		if ownerUserID == nil {
			return "", fmt.Errorf("%w: user 索引必须显式 owner_user_id", ErrKnowledgeOwnerMismatch)
		}
	default:
		return "", fmt.Errorf("%w: %q", ErrKnowledgeInvalidScope, scope)
	}
	return scope, nil
}

// validateArtifactPath 拒绝绝对路径、盘符、反斜杠与 .. 逃逸，只接受应用内部相对路径。
func validateArtifactPath(p *string) error {
	if p == nil || *p == "" {
		return nil
	}
	v := *p
	if strings.ContainsAny(v, "\\:") || strings.HasPrefix(v, "/") {
		return fmt.Errorf("%w: %q", ErrKnowledgeInvalidIndexPath, v)
	}
	clean := path.Clean(v)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return fmt.Errorf("%w: %q", ErrKnowledgeInvalidIndexPath, v)
	}
	return nil
}

func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}
