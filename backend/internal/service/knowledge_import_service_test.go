package service_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	driver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"ai_health/internal/dto/request"
	"ai_health/internal/model/entity"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/repository"
	"ai_health/internal/service"
)

// 知识导入集成测试只允许跑在独立可丢弃库 ai_health_rag_step2_test（DSN 必须以 _test 结尾）。
// 未设置 AIH_TEST_MYSQL_DSN 时默认跳过，绝不触碰开发库或演示库。
var (
	kbDBOnce sync.Once
	kbDB     *gorm.DB
	kbDBErr  error
)

func openKBTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("AIH_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("未设置 AIH_TEST_MYSQL_DSN，跳过知识导入集成测试")
	}
	kbDBOnce.Do(func() {
		if err := validateDisposableTestDSN(dsn); err != nil {
			kbDBErr = fmt.Errorf("测试库 DSN 未通过安全护栏: %w", err)
			return
		}
		cfg, err := driver.ParseDSN(dsn)
		if err != nil {
			kbDBErr = fmt.Errorf("解析 AIH_TEST_MYSQL_DSN 失败: %w", err)
			return
		}
		if !strings.HasSuffix(cfg.DBName, "_test") {
			kbDBErr = fmt.Errorf("测试库名必须以 _test 结尾，拒绝在 %q 上执行测试", cfg.DBName)
			return
		}
		kbDB, kbDBErr = gorm.Open(mysql.Open(dsn), &gorm.Config{
			SkipDefaultTransaction: true,
			Logger:                 logger.Default.LogMode(logger.Silent),
			NowFunc:                func() time.Time { return time.Now().UTC() },
		})
	})
	if kbDBErr != nil {
		t.Fatalf("连接测试库失败: %v", kbDBErr)
	}
	return kbDB
}

func resetKnowledgeTables(t *testing.T, db *gorm.DB) {
	t.Helper()
	err := db.Connection(func(tx *gorm.DB) error {
		if err := tx.Exec("SET FOREIGN_KEY_CHECKS = 0").Error; err != nil {
			return err
		}
		for _, tb := range []string{"knowledge_chunk", "knowledge_document", "knowledge_index_version"} {
			if err := tx.Exec("TRUNCATE TABLE " + tb).Error; err != nil {
				return err
			}
		}
		return tx.Exec("SET FOREIGN_KEY_CHECKS = 1").Error
	})
	if err != nil {
		t.Fatalf("清理知识库测试表失败: %v", err)
	}
}

func hashOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func ptr[T any](v T) *T { return &v }

func chunkInput(index uint32, content string) request.KnowledgeChunkInput {
	return request.KnowledgeChunkInput{
		ChunkIndex:  index,
		Content:     content,
		ContentHash: hashOf(content),
		TokenCount:  uint32(len([]rune(content))),
	}
}

func kbRequest(docKey string, contents ...string) request.KnowledgeImportReq {
	chunks := make([]request.KnowledgeChunkInput, 0, len(contents))
	for i, c := range contents {
		chunks = append(chunks, chunkInput(uint32(i), c))
	}
	joined := strings.Join(contents, "\n")
	return request.KnowledgeImportReq{
		DocKey:      docKey,
		Title:       "高血压基础知识",
		Category:    "慢性病",
		SourceType:  "txt",
		SourceName:  ptr("某市卫健委"),
		SourceURL:   ptr("https://example.org/health/hypertension"),
		Publisher:   ptr("某市卫生健康委员会"),
		License:     ptr("CC BY 4.0"),
		Language:    "zh-CN",
		ContentHash: hashOf(joined),
		Chunks:      chunks,
	}
}

func newImportService(t *testing.T) (*service.KnowledgeImportService, *repository.KnowledgeRepo, *gorm.DB) {
	t.Helper()
	db := openKBTestDB(t)
	resetKnowledgeTables(t, db)
	repo := repository.NewKnowledgeRepo(db)
	return service.NewKnowledgeImportService(repo), repo, db
}

func TestKnowledgeImportFirstVersion(t *testing.T) {
	svc, repo, _ := newImportService(t)
	ctx := context.Background()

	heading := "第一章 > 概述"
	req := kbRequest("who-hypertension-001", "高血压是一种常见慢性病。", "成人正常血压低于 120/80 mmHg。", "确诊后应遵医嘱用药。")
	req.Chunks[0].HeadingPath = &heading
	req.Chunks[2].PageNo = ptr(uint32(3))
	req.PublishedAt = ptr("2024-05-01")
	req.FetchedAt = ptr("2026-11-20T08:00:00+08:00")

	out, err := svc.ImportPublicDocument(ctx, req)
	if err != nil {
		t.Fatalf("首次导入失败: %v", err)
	}
	if out.Version != 1 || !out.CreatedNewVersion || out.ChunkCount != 3 {
		t.Fatalf("首版结果不符合预期: %+v", out)
	}
	if out.Status != entity.KnowledgeDocumentStatusDraft || out.ReviewStatus != entity.KnowledgeReviewPending {
		t.Fatalf("新文档必须 draft/pending，实际 %s/%s", out.Status, out.ReviewStatus)
	}

	doc, err := repo.GetDocumentByKey(ctx, req.DocKey, entity.KnowledgeVisibilityPublic, nil)
	if err != nil || doc == nil {
		t.Fatalf("查询公共文档失败: %v", err)
	}
	if doc.OwnerUserID != nil || doc.Visibility != entity.KnowledgeVisibilityPublic {
		t.Fatalf("公共文档 owner 必须为 NULL，实际 %+v", doc.OwnerUserID)
	}
	if doc.Version != 1 || doc.ChunkCount != 3 || doc.ContentHash != req.ContentHash {
		t.Fatalf("文档版本/切片数/正文哈希不一致: %+v", doc)
	}
	if doc.PublishedAt == nil || doc.PublishedAt.Format("2006-01-02") != "2024-05-01" {
		t.Fatalf("published_at 未落库: %+v", doc.PublishedAt)
	}
	if doc.FetchedAt == nil || !doc.FetchedAt.Equal(time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("fetched_at 未按 UTC 落库: %+v", doc.FetchedAt)
	}

	chunks, err := repo.GetChunksByDocumentVersion(ctx, doc.ID, 1)
	if err != nil {
		t.Fatalf("查询切片失败: %v", err)
	}
	if len(chunks) != 3 {
		t.Fatalf("切片数应为 3，实际 %d", len(chunks))
	}
	for i, c := range chunks {
		if c.ChunkIndex != uint32(i) || c.Content != req.Chunks[i].Content {
			t.Fatalf("切片顺序/正文不一致: index=%d content=%q", c.ChunkIndex, c.Content)
		}
		if c.ContentHash != hashOf(c.Content) || c.TokenCount == 0 {
			t.Fatalf("切片哈希/token 估算不合法: %+v", c)
		}
		if c.Status != entity.KnowledgeChunkStatusActive {
			t.Fatalf("切片状态应为 active，实际 %s", c.Status)
		}
	}
	if chunks[0].HeadingPath == nil || *chunks[0].HeadingPath != heading {
		t.Fatalf("heading_path 未保留: %+v", chunks[0].HeadingPath)
	}
	if chunks[2].PageNo == nil || *chunks[2].PageNo != 3 {
		t.Fatalf("page_no 未保留: %+v", chunks[2].PageNo)
	}
}

func TestKnowledgeImportSameContentIsIdempotent(t *testing.T) {
	svc, repo, db := newImportService(t)
	ctx := context.Background()

	req := kbRequest("who-hypertension-002", "第一段医学正文。", "第二段医学正文。")
	first, err := svc.ImportPublicDocument(ctx, req)
	if err != nil {
		t.Fatalf("首次导入失败: %v", err)
	}

	req.Title = "高血压基础知识（修订标题）"
	req.SourceName = ptr("某省疾控中心")
	second, err := svc.ImportPublicDocument(ctx, req)
	if err != nil {
		t.Fatalf("重复导入失败: %v", err)
	}
	if second.Version != 1 || second.CreatedNewVersion {
		t.Fatalf("相同内容不应新建版本: %+v", second)
	}
	if second.DocumentID != first.DocumentID || second.ChunkCount != 2 {
		t.Fatalf("文档 ID/切片数漂移: %+v", second)
	}

	doc, err := repo.GetDocumentByKey(ctx, req.DocKey, entity.KnowledgeVisibilityPublic, nil)
	if err != nil || doc == nil {
		t.Fatalf("查询文档失败: %v", err)
	}
	if doc.Title != req.Title || doc.SourceName == nil || *doc.SourceName != "某省疾控中心" {
		t.Fatalf("元数据未同步: title=%q source=%+v", doc.Title, doc.SourceName)
	}
	var chunkRows int64
	if err := db.Model(&entity.KnowledgeChunk{}).Where("document_id = ?", doc.ID).Count(&chunkRows).Error; err != nil {
		t.Fatalf("统计切片失败: %v", err)
	}
	if chunkRows != 2 {
		t.Fatalf("相同内容不应追加切片，实际 %d 行", chunkRows)
	}
	if doc.Status != entity.KnowledgeDocumentStatusDraft || doc.ReviewStatus != entity.KnowledgeReviewPending {
		t.Fatalf("幂等导入不得改变审核状态: %s/%s", doc.Status, doc.ReviewStatus)
	}
}

func TestKnowledgeImportContentChangeKeepsOldVersion(t *testing.T) {
	svc, repo, _ := newImportService(t)
	ctx := context.Background()

	req := kbRequest("who-hypertension-003", "旧版第一段。", "旧版第二段。", "旧版第三段。")
	first, err := svc.ImportPublicDocument(ctx, req)
	if err != nil {
		t.Fatalf("导入旧版失败: %v", err)
	}

	// 模拟审核通过并发布，验证内容变化会退回 pending/draft 且清空审核人。
	oldDoc, err := repo.GetDocumentByKey(ctx, req.DocKey, entity.KnowledgeVisibilityPublic, nil)
	if err != nil || oldDoc == nil {
		t.Fatalf("查询旧版文档失败: %v", err)
	}
	oldDoc.Status = entity.KnowledgeDocumentStatusActive
	oldDoc.ReviewStatus = entity.KnowledgeReviewApproved
	oldDoc.ReviewedAt = ptr(time.Now().UTC())
	if err := repo.UpdateDocument(ctx, oldDoc); err != nil {
		t.Fatalf("更新审核状态失败: %v", err)
	}

	changed := kbRequest("who-hypertension-003", "新版第一段。", "新版第二段。")
	second, err := svc.ImportPublicDocument(ctx, changed)
	if err != nil {
		t.Fatalf("导入新版失败: %v", err)
	}
	if second.Version != 2 || !second.CreatedNewVersion || second.ChunkCount != 2 {
		t.Fatalf("新版结果不符合预期: %+v", second)
	}
	if second.Status != entity.KnowledgeDocumentStatusDraft || second.ReviewStatus != entity.KnowledgeReviewPending {
		t.Fatalf("新版必须重新审核: %s/%s", second.Status, second.ReviewStatus)
	}

	doc, err := repo.GetDocumentByKey(ctx, req.DocKey, entity.KnowledgeVisibilityPublic, nil)
	if err != nil || doc == nil {
		t.Fatalf("查询新版文档失败: %v", err)
	}
	if doc.Version != 2 || doc.ReviewedAt != nil || doc.ReviewedBy != nil {
		t.Fatalf("审核痕迹未清空: %+v", doc)
	}

	oldChunks, err := repo.GetChunksByDocumentVersion(ctx, doc.ID, 1)
	if err != nil {
		t.Fatalf("查询旧版切片失败: %v", err)
	}
	if len(oldChunks) != 3 {
		t.Fatalf("旧版切片必须原样保留，实际 %d", len(oldChunks))
	}
	newChunks, err := repo.GetChunksByDocumentVersion(ctx, doc.ID, 2)
	if err != nil {
		t.Fatalf("查询新版切片失败: %v", err)
	}
	if len(newChunks) != 2 {
		t.Fatalf("新版切片数应为 2，实际 %d", len(newChunks))
	}
	if oldChunks[0].Content != "旧版第一段。" || newChunks[0].Content != "新版第一段。" {
		t.Fatalf("版本切片内容混淆: old=%q new=%q", oldChunks[0].Content, newChunks[0].Content)
	}
	if first.DocumentID != second.DocumentID {
		t.Fatalf("更新版本必须复用同一文档 ID")
	}
}

func TestKnowledgeImportRejectsChunkHashMismatch(t *testing.T) {
	svc, repo, _ := newImportService(t)
	ctx := context.Background()

	req := kbRequest("who-hypertension-004", "正常切片正文。")
	req.Chunks[0].ContentHash = hashOf("被篡改的正文")
	_, err := svc.ImportPublicDocument(ctx, req)
	if !errors.Is(err, errcode.ErrKnowledgeChunkHashMismatch) {
		t.Fatalf("期望 70004，实际 %v", err)
	}
	doc, err := repo.GetDocumentByKey(ctx, req.DocKey, entity.KnowledgeVisibilityPublic, nil)
	if err != nil {
		t.Fatalf("查询文档失败: %v", err)
	}
	if doc != nil {
		t.Fatalf("校验失败不得写入文档: %+v", doc)
	}
}

func TestKnowledgeImportRejectsMetadataPath(t *testing.T) {
	svc, repo, _ := newImportService(t)
	ctx := context.Background()

	cases := []json.RawMessage{
		json.RawMessage(`{"path":"/etc/passwd"}`),
		json.RawMessage(`{"source":{"file":"D:\\data\\a.txt"}}`),
		json.RawMessage(`{"note":"C:/secret/a.txt"}`),
	}
	for i, meta := range cases {
		req := kbRequest(fmt.Sprintf("who-meta-bad-%d", i), "正文。")
		req.Chunks[0].Metadata = meta
		if _, err := svc.ImportPublicDocument(ctx, req); !errors.Is(err, errcode.ErrKnowledgeImportInvalid) {
			t.Fatalf("metadata %s 应被拒绝为 70001，实际 %v", string(meta), err)
		}
		if doc, _ := repo.GetDocumentByKey(ctx, req.DocKey, entity.KnowledgeVisibilityPublic, nil); doc != nil {
			t.Fatalf("metadata %s 被拒绝后不得落库", string(meta))
		}
	}
}

func TestKnowledgeImportRejectsInvalidParams(t *testing.T) {
	svc, _, _ := newImportService(t)
	ctx := context.Background()

	base := func() request.KnowledgeImportReq {
		return kbRequest("who-validation-001", "合法正文。")
	}
	cases := []struct {
		name string
		mod  func(*request.KnowledgeImportReq)
	}{
		{"非法 doc_key", func(r *request.KnowledgeImportReq) { r.DocKey = "../etc/passwd" }},
		{"空标题", func(r *request.KnowledgeImportReq) { r.Title = "  " }},
		{"超长标题", func(r *request.KnowledgeImportReq) { r.Title = strings.Repeat("标", 256) }},
		{"不支持来源类型", func(r *request.KnowledgeImportReq) { r.SourceType = "docx" }},
		{"非法正文哈希", func(r *request.KnowledgeImportReq) { r.ContentHash = "abc" }},
		{"非法发布日期", func(r *request.KnowledgeImportReq) { r.PublishedAt = ptr("2024/05/01") }},
		{"空切片数组", func(r *request.KnowledgeImportReq) { r.Chunks = nil }},
		{"切片下标不连续", func(r *request.KnowledgeImportReq) { r.Chunks[0].ChunkIndex = 2 }},
		{"空切片正文", func(r *request.KnowledgeImportReq) { r.Chunks[0].Content = "   " }},
		{"token 数为零", func(r *request.KnowledgeImportReq) { r.Chunks[0].TokenCount = 0 }},
		{"页码为零", func(r *request.KnowledgeImportReq) { r.Chunks[0].PageNo = ptr(uint32(0)) }},
		{"metadata 过大", func(r *request.KnowledgeImportReq) {
			r.Chunks[0].Metadata = json.RawMessage(`{"k":"` + strings.Repeat("x", 4096) + `"}`)
		}},
		{"metadata 非对象", func(r *request.KnowledgeImportReq) {
			r.Chunks[0].Metadata = json.RawMessage(`["a"]`)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := base()
			tc.mod(&req)
			if _, err := svc.ImportPublicDocument(ctx, req); !errors.Is(err, errcode.ErrKnowledgeImportInvalid) {
				t.Fatalf("期望 70001，实际 %v", err)
			}
		})
	}
}

func TestKnowledgeImportRollbackOnChunkConflict(t *testing.T) {
	svc, repo, _ := newImportService(t)
	ctx := context.Background()

	req := kbRequest("who-hypertension-005", "旧版第一段。", "旧版第二段。")
	first, err := svc.ImportPublicDocument(ctx, req)
	if err != nil {
		t.Fatalf("导入旧版失败: %v", err)
	}
	doc, err := repo.GetDocumentByKey(ctx, req.DocKey, entity.KnowledgeVisibilityPublic, nil)
	if err != nil || doc == nil {
		t.Fatalf("查询文档失败: %v", err)
	}

	// 预置一条 v2 切片，制造新版本写入时的唯一键冲突，验证整体事务回滚。
	conflict := entity.KnowledgeChunk{
		DocumentID:      doc.ID,
		DocumentVersion: 2,
		ChunkIndex:      0,
		Content:         "人为预置的冲突切片。",
		ContentHash:     hashOf("人为预置的冲突切片。"),
		TokenCount:      9,
		Status:          entity.KnowledgeChunkStatusActive,
	}
	if err := repo.CreateChunks(ctx, []entity.KnowledgeChunk{conflict}); err != nil {
		t.Fatalf("预置冲突切片失败: %v", err)
	}

	changed := kbRequest("who-hypertension-005", "新版第一段。", "新版第二段。")
	if _, err := svc.ImportPublicDocument(ctx, changed); err == nil {
		t.Fatalf("新版本切片冲突时应返回错误")
	}

	after, err := repo.GetDocumentByKey(ctx, req.DocKey, entity.KnowledgeVisibilityPublic, nil)
	if err != nil || after == nil {
		t.Fatalf("查询文档失败: %v", err)
	}
	if after.Version != 1 || after.ContentHash != first.ContentHash || after.ChunkCount != 2 {
		t.Fatalf("事务失败后文档版本被推进: %+v", after)
	}
	v1, err := repo.GetChunksByDocumentVersion(ctx, doc.ID, 1)
	if err != nil || len(v1) != 2 {
		t.Fatalf("旧版切片被破坏: len=%d err=%v", len(v1), err)
	}
	v2, err := repo.GetChunksByDocumentVersion(ctx, doc.ID, 2)
	if err != nil {
		t.Fatalf("查询 v2 失败: %v", err)
	}
	if len(v2) != 1 || v2[0].Content != conflict.Content {
		t.Fatalf("失败事务不应新增 v2 切片，实际 %+v", v2)
	}
}

func TestKnowledgeImportStatusAndIsolation(t *testing.T) {
	svc, repo, db := newImportService(t)
	ctx := context.Background()

	req := kbRequest("who-status-001", "状态查询正文。")
	if _, err := svc.ImportPublicDocument(ctx, req); err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	status, err := svc.GetPublicDocumentStatus(ctx, req.DocKey)
	if err != nil {
		t.Fatalf("查询状态失败: %v", err)
	}
	if status.DocKey != req.DocKey || status.Visibility != entity.KnowledgeVisibilityPublic || status.Version != 1 {
		t.Fatalf("状态结果异常: %+v", status)
	}
	if _, err := svc.GetPublicDocumentStatus(ctx, "who-not-exists"); !errors.Is(err, errcode.ErrKnowledgeDocumentNotFound) {
		t.Fatalf("不存在文档应返回 70002，实际 %v", err)
	}
	if _, err := svc.GetPublicDocumentStatus(ctx, "../bad"); !errors.Is(err, errcode.ErrKnowledgeImportInvalid) {
		t.Fatalf("非法 doc_key 应返回 70001，实际 %v", err)
	}

	// 公共文档不得被显式 owner 的私有查询读到。
	owner := uint64(42)
	if doc, err := repo.GetDocumentByKey(ctx, req.DocKey, entity.KnowledgeVisibilityPrivate, &owner); err != nil || doc != nil {
		t.Fatalf("私有查询不应读到公共文档: doc=%+v err=%v", doc, err)
	}
	var privateRows int64
	if err := db.Model(&entity.KnowledgeDocument{}).Where("visibility = ?", entity.KnowledgeVisibilityPrivate).Count(&privateRows).Error; err != nil {
		t.Fatalf("统计私有文档失败: %v", err)
	}
	if privateRows != 0 {
		t.Fatalf("内部导入不得写入私有文档，实际 %d 行", privateRows)
	}
}
