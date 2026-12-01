package service_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"ai_health/internal/dto/request"
	"ai_health/internal/model/entity"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/repository"
	"ai_health/internal/service"
)

// Step 3A 索引版本管理集成测试：只使用 AIH_TEST_MYSQL_DSN 指向的一次性测试库，
// 覆盖「构建切片过滤 → 创建版本 → 回写产物 → 激活/失败 → 检索候选校验」全链路。

func newIndexService(t *testing.T) (*service.KnowledgeIndexService, *repository.KnowledgeRepo) {
	t.Helper()
	db := openKBTestDB(t)
	resetKnowledgeTables(t, db)
	repo := repository.NewKnowledgeRepo(db)
	return service.NewKnowledgeIndexService(repo), repo
}

func seedIndexDoc(t *testing.T, repo *repository.KnowledgeRepo, key, status, review string, owner *uint64, chunks int) (*entity.KnowledgeDocument, []entity.KnowledgeChunk) {
	t.Helper()
	ctx := context.Background()
	visibility := entity.KnowledgeVisibilityPublic
	if owner != nil {
		visibility = entity.KnowledgeVisibilityPrivate
		// knowledge_document.owner_user_id 有外键，私有文档必须绑定真实用户。
		username := "idx-owner-" + key
		// sys_user 不在 resetKnowledgeTables 清理范围内，先硬删历史脏数据。
		if err := repo.DB().Unscoped().Where("username = ?", username).Delete(&entity.SysUser{}).Error; err != nil {
			t.Fatalf("清理 owner 用户失败: %v", err)
		}
		u := entity.SysUser{Username: username, Status: 1}
		if err := repo.DB().Create(&u).Error; err != nil {
			t.Fatalf("创建 owner 用户失败: %v", err)
		}
		owner = &u.ID
	}
	doc := &entity.KnowledgeDocument{
		DocKey:       key,
		Title:        "标题 " + key,
		Category:     "慢性病",
		SourceType:   "txt",
		ContentHash:  hashOf(key),
		Version:      1,
		Status:       status,
		ReviewStatus: review,
		Visibility:   visibility,
		OwnerUserID:  owner,
		ChunkCount:   uint32(chunks),
	}
	if err := repo.CreateDocument(ctx, doc); err != nil {
		t.Fatalf("创建文档 %s 失败: %v", key, err)
	}
	list := make([]entity.KnowledgeChunk, 0, chunks)
	for i := 0; i < chunks; i++ {
		body := fmt.Sprintf("%s 的医学切片 %d", key, i)
		list = append(list, entity.KnowledgeChunk{
			DocumentID:      doc.ID,
			DocumentVersion: 1,
			ChunkIndex:      uint32(i),
			Content:         body,
			ContentHash:     hashOf(body),
			TokenCount:      uint32(len([]rune(body))),
			Status:          entity.KnowledgeChunkStatusActive,
		})
	}
	if err := repo.CreateChunks(ctx, list); err != nil {
		t.Fatalf("创建切片失败: %v", err)
	}
	return doc, list
}

func errCode(err error) int {
	var e *errcode.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return 0
}

func TestKnowledgeIndexBuildChunksOnlyIncludesApprovedCurrentChunks(t *testing.T) {
	svc, repo := newIndexService(t)
	ctx := context.Background()

	okDoc, okChunks := seedIndexDoc(t, repo, "idx-ok", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, nil, 2)
	seedIndexDoc(t, repo, "idx-pending", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewPending, nil, 1)
	seedIndexDoc(t, repo, "idx-draft", entity.KnowledgeDocumentStatusDraft, entity.KnowledgeReviewApproved, nil, 1)
	owner := uint64(1)
	seedIndexDoc(t, repo, "idx-private", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, &owner, 1)
	deletedDoc, _ := seedIndexDoc(t, repo, "idx-deleted", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, nil, 1)
	if err := repo.SoftDeleteDocument(ctx, deletedDoc.ID); err != nil {
		t.Fatalf("软删文档失败: %v", err)
	}
	_, disabledChunks := seedIndexDoc(t, repo, "idx-disabled", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, nil, 1)
	if err := repo.DB().Model(&entity.KnowledgeChunk{}).
		Where("id = ?", disabledChunks[0].ID).Update("status", entity.KnowledgeChunkStatusDisabled).Error; err != nil {
		t.Fatalf("禁用切片失败: %v", err)
	}

	page, err := svc.ListBuildChunks(ctx, "public", 0, 100)
	if err != nil {
		t.Fatalf("拉取构建切片失败: %v", err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("只应返回 2 条 approved + active 切片，实际 %d: %+v", len(page.Items), page.Items)
	}
	for i, item := range page.Items {
		if item.ChunkID != okChunks[i].ID || item.DocumentID != okDoc.ID || item.DocumentVersion != 1 {
			t.Fatalf("第 %d 条切片映射错误: %+v", i, item)
		}
		if item.Content != okChunks[i].Content || item.ContentHash != okChunks[i].ContentHash {
			t.Fatalf("第 %d 条切片正文/哈希不一致", i)
		}
	}
	if page.NextAfterID != 0 {
		t.Fatalf("不足一页时 nextAfterId 应为 0，实际 %d", page.NextAfterID)
	}

	first, err := svc.ListBuildChunks(ctx, "public", 0, 1)
	if err != nil {
		t.Fatalf("分页拉取失败: %v", err)
	}
	if len(first.Items) != 1 || first.NextAfterID != okChunks[0].ID {
		t.Fatalf("第一页应为 1 条并带游标，实际 %+v", first)
	}
	second, err := svc.ListBuildChunks(ctx, "public", first.NextAfterID, 1)
	if err != nil {
		t.Fatalf("第二页拉取失败: %v", err)
	}
	// 游标语义：本页满 limit 就返回下一页游标，末页之后的下一页为空。
	if len(second.Items) != 1 || second.Items[0].ChunkID != okChunks[1].ID || second.NextAfterID != okChunks[1].ID {
		t.Fatalf("第二页结果不符合预期: %+v", second)
	}
	third, err := svc.ListBuildChunks(ctx, "public", second.NextAfterID, 1)
	if err != nil {
		t.Fatalf("末页之后拉取失败: %v", err)
	}
	if len(third.Items) != 0 || third.NextAfterID != 0 {
		t.Fatalf("末页之后应为空且无游标: %+v", third)
	}

	if _, err := svc.ListBuildChunks(ctx, "user", 0, 10); errCode(err) != errcode.ErrKnowledgeImportInvalid.Code {
		t.Fatalf("非 public scope 应返回 70001，实际 %v", err)
	}
}

func TestKnowledgeIndexCreateVersionValidation(t *testing.T) {
	svc, _ := newIndexService(t)
	ctx := context.Background()

	cases := []struct {
		name string
		req  request.KnowledgeIndexVersionCreateReq
	}{
		{"空模型", request.KnowledgeIndexVersionCreateReq{Dimension: 512}},
		{"维度 0", request.KnowledgeIndexVersionCreateReq{EmbeddingModel: "bge-small-zh-v1.5", Dimension: 0}},
		{"维度超限", request.KnowledgeIndexVersionCreateReq{EmbeddingModel: "bge-small-zh-v1.5", Dimension: 5000}},
		{"scope=user", request.KnowledgeIndexVersionCreateReq{Scope: "user", EmbeddingModel: "bge-small-zh-v1.5", Dimension: 512}},
		{"config 非对象", request.KnowledgeIndexVersionCreateReq{EmbeddingModel: "bge-small-zh-v1.5", Dimension: 512, Config: []byte("[1,2]")}},
	}
	for _, tc := range cases {
		if _, err := svc.CreateVersion(ctx, tc.req); errCode(err) != errcode.ErrKnowledgeImportInvalid.Code {
			t.Fatalf("%s: 应返回 70001，实际 %v", tc.name, err)
		}
	}

	info, err := svc.CreateVersion(ctx, request.KnowledgeIndexVersionCreateReq{
		EmbeddingModel: "BAAI/bge-small-zh-v1.5",
		Dimension:      512,
		Config:         []byte("{\"normalize\":true,\"batchSize\":16}"),
	})
	if err != nil {
		t.Fatalf("合法创建失败: %v", err)
	}
	if info.IndexVersionID == 0 || info.Status != "building" || info.Scope != "public" ||
		info.EmbeddingModel != "BAAI/bge-small-zh-v1.5" || info.EmbeddingDimension != 512 {
		t.Fatalf("创建结果不符合预期: %+v", info)
	}
	if _, err := svc.GetActiveVersion(ctx, "public"); errCode(err) != errcode.ErrKnowledgeIndexNotFound.Code {
		t.Fatalf("无 active 索引应返回 70005，实际 %v", err)
	}
}

// buildIndex 按 Step 3B 语义回写双路产物：faiss.index 与 bm25.index 必须同时落库。
func buildIndex(t *testing.T, svc *service.KnowledgeIndexService, versionID uint64, chunkCount uint32) {
	t.Helper()
	info, err := svc.UpdateBuildResult(context.Background(), versionID, request.KnowledgeIndexBuildResultReq{
		ChunkCount: chunkCount,
		FAISSPath:  fmt.Sprintf("public/%d/faiss.index", versionID),
		BM25Path:   fmt.Sprintf("public/%d/bm25.index", versionID),
		Checksum:   hashOf(fmt.Sprintf("index-%d", versionID)),
	})
	if err != nil {
		t.Fatalf("回写构建结果失败: %v", err)
	}
	if info.Status != "building" || info.ChunkCount != chunkCount || info.FAISSPath == "" || info.BM25Path == "" || info.Checksum == "" {
		t.Fatalf("构建结果未落库: %+v", info)
	}
}

func TestKnowledgeIndexLifecycleActivateRetireFail(t *testing.T) {
	svc, repo := newIndexService(t)
	ctx := context.Background()

	v1, err := svc.CreateVersion(ctx, request.KnowledgeIndexVersionCreateReq{EmbeddingModel: "BAAI/bge-small-zh-v1.5", Dimension: 512})
	if err != nil {
		t.Fatalf("创建 v1 失败: %v", err)
	}
	// 未回写产物就激活：必须拒绝，且不能出现 active。
	if _, err := svc.Activate(ctx, v1.IndexVersionID); errCode(err) != errcode.ErrKnowledgeIndexNotReady.Code {
		t.Fatalf("产物未就绪应返回 70007，实际 %v", err)
	}
	// 非法路径 / checksum / 空切片数必须被拒。
	if _, err := svc.UpdateBuildResult(ctx, v1.IndexVersionID, request.KnowledgeIndexBuildResultReq{
		ChunkCount: 1,
		FAISSPath:  "public/999/faiss.index",
		BM25Path:   fmt.Sprintf("public/%d/bm25.index", v1.IndexVersionID),
		Checksum:   hashOf("x"),
	}); errCode(err) != errcode.ErrKnowledgeImportInvalid.Code {
		t.Fatalf("错误路径应返回 70001，实际 %v", err)
	}
	if _, err := svc.UpdateBuildResult(ctx, v1.IndexVersionID, request.KnowledgeIndexBuildResultReq{
		ChunkCount: 0,
		FAISSPath:  fmt.Sprintf("public/%d/faiss.index", v1.IndexVersionID),
		BM25Path:   fmt.Sprintf("public/%d/bm25.index", v1.IndexVersionID),
		Checksum:   hashOf("x"),
	}); errCode(err) != errcode.ErrKnowledgeImportInvalid.Code {
		t.Fatalf("chunk_count=0 应返回 70001，实际 %v", err)
	}
	if _, err := svc.UpdateBuildResult(ctx, v1.IndexVersionID, request.KnowledgeIndexBuildResultReq{
		ChunkCount: 1,
		FAISSPath:  fmt.Sprintf("public/%d/faiss.index", v1.IndexVersionID),
		BM25Path:   fmt.Sprintf("public/%d/bm25.index", v1.IndexVersionID),
		Checksum:   "NOT-A-CHECKSUM",
	}); errCode(err) != errcode.ErrKnowledgeImportInvalid.Code {
		t.Fatalf("非法 checksum 应返回 70001，实际 %v", err)
	}

	buildIndex(t, svc, v1.IndexVersionID, 2)
	active1, err := svc.Activate(ctx, v1.IndexVersionID)
	if err != nil {
		t.Fatalf("激活 v1 失败: %v", err)
	}
	if active1.Status != "active" || active1.BuiltAt == nil {
		t.Fatalf("v1 应为 active 且有 built_at: %+v", active1)
	}

	v2, err := svc.CreateVersion(ctx, request.KnowledgeIndexVersionCreateReq{EmbeddingModel: "BAAI/bge-small-zh-v1.5", Dimension: 512})
	if err != nil {
		t.Fatalf("创建 v2 失败: %v", err)
	}
	buildIndex(t, svc, v2.IndexVersionID, 3)
	if _, err := svc.Activate(ctx, v2.IndexVersionID); err != nil {
		t.Fatalf("激活 v2 失败: %v", err)
	}
	old, err := repo.GetIndexVersion(ctx, v1.IndexVersionID)
	if err != nil || old == nil || old.Status != "retired" {
		t.Fatalf("旧索引应 retired，实际 %+v (%v)", old, err)
	}
	active, err := svc.GetActiveVersion(ctx, "public")
	if err != nil || active.IndexVersionID != v2.IndexVersionID {
		t.Fatalf("active 应为 v2，实际 %+v (%v)", active, err)
	}

	// 唯一索引兜底：绕过 Service 直接写第二个 active 必须被数据库拒绝。
	res := repo.DB().Model(&entity.KnowledgeIndexVersion{}).
		Where("id = ?", v1.IndexVersionID).
		Update("status", "active")
	if res.Error == nil {
		t.Fatalf("同 scope 第二个 active 应被唯一索引拒绝")
	}

	v3, err := svc.CreateVersion(ctx, request.KnowledgeIndexVersionCreateReq{EmbeddingModel: "BAAI/bge-small-zh-v1.5", Dimension: 512})
	if err != nil {
		t.Fatalf("创建 v3 失败: %v", err)
	}
	failed, err := svc.Fail(ctx, v3.IndexVersionID)
	if err != nil || failed.Status != "failed" {
		t.Fatalf("v3 应标记 failed: %+v (%v)", failed, err)
	}
	// 构建失败不影响当前 active；failed 版本也不能再回写产物。
	active, err = svc.GetActiveVersion(ctx, "public")
	if err != nil || active.IndexVersionID != v2.IndexVersionID {
		t.Fatalf("失败后 active 仍应为 v2，实际 %+v (%v)", active, err)
	}
	if _, err := svc.UpdateBuildResult(ctx, v3.IndexVersionID, request.KnowledgeIndexBuildResultReq{
		ChunkCount: 1,
		FAISSPath:  fmt.Sprintf("public/%d/faiss.index", v3.IndexVersionID),
		BM25Path:   fmt.Sprintf("public/%d/bm25.index", v3.IndexVersionID),
		Checksum:   hashOf("v3"),
	}); errCode(err) != errcode.ErrKnowledgeIndexConflict.Code {
		t.Fatalf("failed 版本回写应返回 70006，实际 %v", err)
	}
}

func TestKnowledgeIndexValidateChunksFiltersStaleAndDeleted(t *testing.T) {
	svc, repo := newIndexService(t)
	ctx := context.Background()

	doc, chunks := seedIndexDoc(t, repo, "idx-validate", entity.KnowledgeDocumentStatusActive, entity.KnowledgeReviewApproved, nil, 2)
	refs := []request.KnowledgeChunkRef{
		{ChunkID: chunks[0].ID, DocumentID: doc.ID, DocumentVersion: 1, ContentHash: chunks[0].ContentHash},
		{ChunkID: chunks[1].ID, DocumentID: doc.ID, DocumentVersion: 1, ContentHash: chunks[1].ContentHash},
	}
	out, err := svc.ValidateChunks(ctx, request.KnowledgeChunkValidateReq{Scope: "public", Chunks: refs})
	if err != nil {
		t.Fatalf("校验有效切片失败: %v", err)
	}
	if len(out.Items) != 2 || out.RejectedCount != 0 {
		t.Fatalf("两条切片都有效，实际 %+v", out)
	}
	if out.Items[0].Content != chunks[0].Content || out.Items[0].DocumentVersion != 1 {
		t.Fatalf("返回正文应来自数据库: %+v", out.Items[0])
	}
	// U5：校验响应必须带稳定 docKey，Python/RAG 评测与引用不依赖自增 id。
	if out.Items[0].DocumentKey != "idx-validate" || out.Items[1].DocumentKey != "idx-validate" {
		t.Fatalf("docKey 未正确回填: %+v", out.Items)
	}

	// 内容 Hash 与库内不一致：拒绝。
	refs[0].ContentHash = hashOf("tampered")
	out, err = svc.ValidateChunks(ctx, request.KnowledgeChunkValidateReq{Scope: "public", Chunks: refs})
	if err != nil {
		t.Fatalf("校验失败: %v", err)
	}
	if len(out.Items) != 1 || out.RejectedCount != 1 || out.RejectedIDs[0] != chunks[0].ID {
		t.Fatalf("篡改哈希的切片应被拒绝: %+v", out)
	}

	// 文档版本推进到 2 后，version=1 的旧切片不再是当前可索引切片。
	if err := repo.DB().Model(&entity.KnowledgeDocument{}).Where("id = ?", doc.ID).
		Updates(map[string]any{"version": 2, "content_hash": hashOf("v2")}).Error; err != nil {
		t.Fatalf("推进文档版本失败: %v", err)
	}
	out, err = svc.ValidateChunks(ctx, request.KnowledgeChunkValidateReq{Scope: "public", Chunks: refs})
	if err != nil {
		t.Fatalf("校验失败: %v", err)
	}
	if len(out.Items) != 0 || out.RejectedCount != 2 {
		t.Fatalf("旧版本切片应全部拒绝: %+v", out)
	}

	// 恢复版本后软删文档，检索结果同样失效。
	if err := repo.DB().Model(&entity.KnowledgeDocument{}).Where("id = ?", doc.ID).
		Updates(map[string]any{"version": 1, "content_hash": hashOf("idx-validate")}).Error; err != nil {
		t.Fatalf("恢复文档版本失败: %v", err)
	}
	if err := repo.SoftDeleteDocument(ctx, doc.ID); err != nil {
		t.Fatalf("软删文档失败: %v", err)
	}
	out, err = svc.ValidateChunks(ctx, request.KnowledgeChunkValidateReq{Scope: "public", Chunks: refs})
	if err != nil {
		t.Fatalf("校验失败: %v", err)
	}
	if len(out.Items) != 0 || out.RejectedCount != 2 {
		t.Fatalf("已删除文档的切片应全部拒绝: %+v", out)
	}

	// 重复 ID 与空列表是参数错误。
	if _, err := svc.ValidateChunks(ctx, request.KnowledgeChunkValidateReq{Scope: "public", Chunks: []request.KnowledgeChunkRef{refs[0], refs[0]}}); errCode(err) != errcode.ErrKnowledgeImportInvalid.Code {
		t.Fatalf("重复 chunk_id 应返回 70001，实际 %v", err)
	}
	if _, err := svc.ValidateChunks(ctx, request.KnowledgeChunkValidateReq{Scope: "public"}); errCode(err) != errcode.ErrKnowledgeImportInvalid.Code {
		t.Fatalf("空 chunks 应返回 70001，实际 %v", err)
	}
}

// TestKnowledgeIndexBuildResultRequiresDualArtifacts 覆盖 Step 3B 的双路产物约束：
//
//	a. 只回写 faiss_path、缺 bm25Path 的请求被 Service 拒绝（70001）且不落库；
//	b. bm25Path 形状非法（其它版本、绝对路径、.. 穿越）被拒（70001）；
//	c. 绕过 Service、只用 Repository 回写 faiss_path 的版本也不允许激活（70007）；
//	d. 双路齐全后激活成功、旧 active 转 retired、失败版本不影响 active。
func TestKnowledgeIndexBuildResultRequiresDualArtifacts(t *testing.T) {
	svc, repo := newIndexService(t)
	ctx := context.Background()

	createVersion := func() uint64 {
		t.Helper()
		info, err := svc.CreateVersion(ctx, request.KnowledgeIndexVersionCreateReq{
			EmbeddingModel: "BAAI/bge-small-zh-v1.5",
			Dimension:      512,
		})
		if err != nil {
			t.Fatalf("创建索引版本失败: %v", err)
		}
		return info.IndexVersionID
	}

	// a. 只回写 faiss_path、缺 bm25Path：70001，且任何产物都不应落库。
	v1 := createVersion()
	if _, err := svc.UpdateBuildResult(ctx, v1, request.KnowledgeIndexBuildResultReq{
		ChunkCount: 2,
		FAISSPath:  fmt.Sprintf("public/%d/faiss.index", v1),
		Checksum:   hashOf("v1"),
	}); errCode(err) != errcode.ErrKnowledgeImportInvalid.Code {
		t.Fatalf("缺 bm25Path 应返回 70001，实际 %v", err)
	}
	stored, err := repo.GetIndexVersion(ctx, v1)
	if err != nil || stored == nil {
		t.Fatalf("读取版本失败: %+v (%v)", stored, err)
	}
	if stored.FAISSPath != nil || stored.BM25Path != nil || stored.Checksum != nil {
		t.Fatalf("被拒请求不应落库任何产物: faiss=%v bm25=%v checksum=%v", stored.FAISSPath, stored.BM25Path, stored.Checksum)
	}

	// b. bm25Path 形状非法：指其它版本、绝对路径、.. 穿越、多余空格都返回 70001。
	badBM25Paths := []string{
		"public/999/bm25.index",
		fmt.Sprintf("/public/%d/bm25.index", v1),
		fmt.Sprintf("public/%d/../bm25.index", v1),
		fmt.Sprintf("public/%d/bm25.index ", v1),
	}
	for _, bm25Path := range badBM25Paths {
		if _, err := svc.UpdateBuildResult(ctx, v1, request.KnowledgeIndexBuildResultReq{
			ChunkCount: 2,
			FAISSPath:  fmt.Sprintf("public/%d/faiss.index", v1),
			BM25Path:   bm25Path,
			Checksum:   hashOf("v1"),
		}); errCode(err) != errcode.ErrKnowledgeImportInvalid.Code {
			t.Fatalf("bm25Path=%q 应返回 70001，实际 %v", bm25Path, err)
		}
	}

	// c. 绕过 Service 只用 Repository 回写 FAISS，激活必须被拒（70007）。
	v2 := createVersion()
	if err := repo.UpdateIndexVersionBuildResult(ctx, v2, 2,
		fmt.Sprintf("public/%d/faiss.index", v2), "", hashOf("v2"), nil); err != nil {
		t.Fatalf("直接回写 FAISS 产物失败: %v", err)
	}
	if err := repo.ActivateIndexVersion(ctx, v2); !errors.Is(err, repository.ErrKnowledgeIndexNotReady) {
		t.Fatalf("缺 bm25_path 的版本不应允许激活，期望 ErrKnowledgeIndexNotReady，实际 %v", err)
	}
	if active, err := repo.GetActiveIndexVersion(ctx, "public", nil); err != nil || active != nil {
		t.Fatalf("激活被拒后不应出现 active 版本: %+v (%v)", active, err)
	}

	// d. 双路齐全后激活成功，旧 active 转 retired；失败版本不影响 active。
	v3 := createVersion()
	buildIndex(t, svc, v3, 2)
	if _, err := svc.Activate(ctx, v3); err != nil {
		t.Fatalf("双路齐全后激活 v3 失败: %v", err)
	}
	info, err := svc.GetActiveVersion(ctx, "public")
	if err != nil || info.IndexVersionID != v3 {
		t.Fatalf("active 应为 v3，实际 %+v (%v)", info, err)
	}
	if info.BM25Path != fmt.Sprintf("public/%d/bm25.index", v3) {
		t.Fatalf("active 版本应回传 bm25_path，实际 %+v", info)
	}

	v4 := createVersion()
	buildIndex(t, svc, v4, 3)
	if _, err := svc.Activate(ctx, v4); err != nil {
		t.Fatalf("激活 v4 失败: %v", err)
	}
	if old, err := repo.GetIndexVersion(ctx, v3); err != nil || old == nil || old.Status != "retired" {
		t.Fatalf("旧 active v3 应 retired，实际 %+v (%v)", old, err)
	}

	v5 := createVersion()
	if failed, err := svc.Fail(ctx, v5); err != nil || failed.Status != "failed" {
		t.Fatalf("v5 应标记 failed: %+v (%v)", failed, err)
	}
	info, err = svc.GetActiveVersion(ctx, "public")
	if err != nil || info.IndexVersionID != v4 {
		t.Fatalf("失败版本不应影响 active，期望 v4，实际 %+v (%v)", info, err)
	}

	// Step 3A 遗留的 building 版本（缺 bm25_path）：激活被拒，调用方可标记 failed 后重建。
	v6 := createVersion()
	if err := repo.UpdateIndexVersionBuildResult(ctx, v6, 1,
		fmt.Sprintf("public/%d/faiss.index", v6), "", hashOf("v6"), nil); err != nil {
		t.Fatalf("直接回写 FAISS 产物失败: %v", err)
	}
	if err := repo.ActivateIndexVersion(ctx, v6); !errors.Is(err, repository.ErrKnowledgeIndexNotReady) {
		t.Fatalf("Step 3A 遗留 building 版本应激活被拒，实际 %v", err)
	}
	if failed, err := svc.Fail(ctx, v6); err != nil || failed.Status != "failed" {
		t.Fatalf("激活被拒的遗留版本应可标记 failed: %+v (%v)", failed, err)
	}
	if info, err := svc.GetActiveVersion(ctx, "public"); err != nil || info.IndexVersionID != v4 {
		t.Fatalf("遗留版本失败后 active 仍应为 v4，实际 %+v (%v)", info, err)
	}
}
