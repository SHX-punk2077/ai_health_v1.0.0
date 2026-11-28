package repository_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	driver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"ai_health/internal/model/entity"
	"ai_health/internal/repository"
)

// 本文件覆盖知识库 Step 1 的 Repository 契约：
//   - 文档 CRUD 与 doc_key 命名空间唯一（public 与每个 owner 各自命名空间）；
//   - public/private 查询隔离，公共查询永远读不到私有数据；
//   - 文档版本与 chunk 版本关联，旧版本切片不被覆盖；
//   - 索引版本状态机与“同 scope 只允许一个 active”，切换失败旧 active 保留；
//   - 索引产物路径只接受应用内部相对路径；
//   - 数据库 CHECK / 唯一索引 / RESTRICT 外键兜底业务约束。

func knowledgeRepo(t *testing.T) (*repository.KnowledgeRepo, *gorm.DB) {
	t.Helper()
	db := openTestDB(t)
	resetTables(t, db)
	return repository.NewKnowledgeRepo(db), db
}

func ptr[T any](v T) *T { return &v }

func hash64(seed string) string {
	return fmt.Sprintf("%-64s", seed)[:64]
}

func knowledgeDoc(docKey, visibility string, owner *uint64) entity.KnowledgeDocument {
	return entity.KnowledgeDocument{
		DocKey:       docKey,
		Title:        "文档 " + docKey,
		Category:     "nutrition",
		SourceType:   "manual",
		ContentHash:  hash64("doc-" + docKey),
		Version:      1,
		Status:       "active",
		ReviewStatus: "approved",
		Visibility:   visibility,
		OwnerUserID:  owner,
	}
}

func knowledgeChunk(docID uint64, version uint32, index int, status string) entity.KnowledgeChunk {
	content := fmt.Sprintf("切片正文 %d", index)
	return entity.KnowledgeChunk{
		DocumentID:      docID,
		DocumentVersion: version,
		ChunkIndex:      uint32(index),
		Content:         content,
		ContentHash:     hash64(content),
		TokenCount:      uint32(len(content)),
		Status:          status,
	}
}

func mysqlErrCode(err error) uint16 {
	var me *driver.MySQLError
	if errors.As(err, &me) {
		return me.Number
	}
	return 0
}

func TestKnowledgeDocumentCRUDAndNamespaceIsolation(t *testing.T) {
	repo, db := knowledgeRepo(t)
	ctx := context.Background()

	alice := mustUser(t, db, "kb-alice")
	bob := mustUser(t, db, "kb-bob")

	pub := knowledgeDoc("kb-001", "public", nil)
	if err := repo.CreateDocument(ctx, &pub); err != nil {
		t.Fatalf("创建公共文档失败: %v", err)
	}
	privA := knowledgeDoc("kb-001", "private", &alice.ID)
	if err := repo.CreateDocument(ctx, &privA); err != nil {
		t.Fatalf("创建 alice 私有文档失败: %v", err)
	}
	privB := knowledgeDoc("kb-001", "private", &bob.ID)
	if err := repo.CreateDocument(ctx, &privB); err != nil {
		t.Fatalf("创建 bob 私有文档失败: %v", err)
	}

	// 同 doc_key 在三个命名空间共存；各自查询只能命中自己的文档。
	cases := []struct {
		name       string
		visibility string
		owner      *uint64
		wantID     uint64
	}{
		{"public", "public", nil, pub.ID},
		{"alice", "private", &alice.ID, privA.ID},
		{"bob", "private", &bob.ID, privB.ID},
	}
	for _, tc := range cases {
		got, err := repo.GetDocumentByKey(ctx, "kb-001", tc.visibility, tc.owner)
		if err != nil {
			t.Fatalf("%s 查询失败: %v", tc.name, err)
		}
		if got == nil || got.ID != tc.wantID {
			t.Fatalf("%s 查询命中 %v, want id=%d", tc.name, got, tc.wantID)
		}
	}

	// 同一命名空间重复 doc_key 必须被唯一索引拒绝。
	dup := knowledgeDoc("kb-001", "public", nil)
	if err := repo.CreateDocument(ctx, &dup); mysqlErrCode(err) != 1062 {
		t.Fatalf("重复 doc_key 错误码 = %d (%v), want 1062", mysqlErrCode(err), err)
	}

	// 隔离校验：public 带 owner、private 无 owner、visibility 非法都应被拒绝。
	if err := repo.CreateDocument(ctx, ptr(knowledgeDoc("kb-bad", "public", &alice.ID))); !errors.Is(err, repository.ErrKnowledgeOwnerMismatch) {
		t.Fatalf("public 带 owner 错误 = %v, want ErrKnowledgeOwnerMismatch", err)
	}
	if err := repo.CreateDocument(ctx, ptr(knowledgeDoc("kb-bad", "private", nil))); !errors.Is(err, repository.ErrKnowledgeOwnerMismatch) {
		t.Fatalf("private 缺 owner 错误 = %v, want ErrKnowledgeOwnerMismatch", err)
	}
	if err := repo.CreateDocument(ctx, ptr(knowledgeDoc("kb-bad", "shared", nil))); !errors.Is(err, repository.ErrKnowledgeInvalidVisibility) {
		t.Fatalf("非法 visibility 错误 = %v, want ErrKnowledgeInvalidVisibility", err)
	}

	// 公共列表不会读到私有文档。
	list, total, err := repo.ListDocuments(ctx, "public", nil, nil, 0, 10)
	if err != nil {
		t.Fatalf("公共列表失败: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].ID != pub.ID {
		t.Fatalf("公共列表 = %d 条 (total=%d), want 仅公共文档 id=%d", len(list), total, pub.ID)
	}
	// 私有列表必须显式 owner，且只返回该 owner 的文档。
	listA, totalA, err := repo.ListDocuments(ctx, "private", &alice.ID, nil, 0, 10)
	if err != nil {
		t.Fatalf("alice 列表失败: %v", err)
	}
	if totalA != 1 || len(listA) != 1 || listA[0].ID != privA.ID {
		t.Fatalf("alice 列表 = %d 条 (total=%d), want 仅 id=%d", len(listA), totalA, privA.ID)
	}
	if _, _, err := repo.ListDocuments(ctx, "private", nil, nil, 0, 10); err == nil {
		t.Fatal("私有列表缺少 owner 时应报错")
	}

	// UpdateDocument 更新可变列，doc_key 不可变。
	update := privA
	update.Title = "更新后的标题"
	update.Version = 2
	update.DocKey = "kb-hacked"
	if err := repo.UpdateDocument(ctx, &update); err != nil {
		t.Fatalf("更新文档失败: %v", err)
	}
	reloaded, err := repo.GetDocumentByID(ctx, privA.ID)
	if err != nil || reloaded == nil {
		t.Fatalf("更新后读取失败: %v", err)
	}
	if reloaded.Title != "更新后的标题" || reloaded.Version != 2 {
		t.Fatalf("更新未生效: title=%q version=%d", reloaded.Title, reloaded.Version)
	}
	if reloaded.DocKey != "kb-001" {
		t.Fatalf("doc_key 被改写为 %q, 应保持 kb-001", reloaded.DocKey)
	}

	// 软删文档后按 ID 读不到，且关联切片被置为 disabled。
	chunks := []entity.KnowledgeChunk{knowledgeChunk(pub.ID, 1, 0, "active"), knowledgeChunk(pub.ID, 1, 1, "active")}
	if err := repo.CreateChunks(ctx, chunks); err != nil {
		t.Fatalf("写入切片失败: %v", err)
	}
	if err := repo.SoftDeleteDocument(ctx, pub.ID); err != nil {
		t.Fatalf("软删文档失败: %v", err)
	}
	if got, err := repo.GetDocumentByID(ctx, pub.ID); err != nil || got != nil {
		t.Fatalf("软删后读取 = %v, %v; want nil, nil", got, err)
	}
	disabled, err := repo.GetChunksByDocumentVersion(ctx, pub.ID, 1)
	if err != nil {
		t.Fatalf("软删后读取切片失败: %v", err)
	}
	if len(disabled) != 2 {
		t.Fatalf("软删后切片数 = %d, want 2（保留文本，仅失效）", len(disabled))
	}
	for _, c := range disabled {
		if c.Status != "disabled" {
			t.Fatalf("软删后切片 %d 状态 = %q, want disabled", c.ID, c.Status)
		}
	}
	if err := repo.SoftDeleteDocument(ctx, pub.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("重复软删错误 = %v, want gorm.ErrRecordNotFound", err)
	}
}

func TestKnowledgeChunkVersioningAndScopeQuery(t *testing.T) {
	repo, db := knowledgeRepo(t)
	ctx := context.Background()

	alice := mustUser(t, db, "kb-chunk-alice")
	bob := mustUser(t, db, "kb-chunk-bob")

	pub := knowledgeDoc("kb-v", "public", nil)
	if err := repo.CreateDocument(ctx, &pub); err != nil {
		t.Fatalf("创建公共文档失败: %v", err)
	}
	v1 := []entity.KnowledgeChunk{knowledgeChunk(pub.ID, 1, 0, ""), knowledgeChunk(pub.ID, 1, 1, "")}
	if err := repo.CreateChunks(ctx, v1); err != nil {
		t.Fatalf("写入 v1 切片失败: %v", err)
	}
	// status 为空时由 Repository 补 active。
	stored, err := repo.GetChunksByDocumentVersion(ctx, pub.ID, 1)
	if err != nil || len(stored) != 2 {
		t.Fatalf("读取 v1 切片 = %d, %v; want 2", len(stored), err)
	}
	for _, c := range stored {
		if c.Status != "active" {
			t.Fatalf("默认 status = %q, want active", c.Status)
		}
	}

	// 同版本重复 chunk_index 被唯一索引拒绝。
	dup := []entity.KnowledgeChunk{knowledgeChunk(pub.ID, 1, 1, "active")}
	if err := repo.CreateChunks(ctx, dup); mysqlErrCode(err) != 1062 {
		t.Fatalf("重复 chunk_index 错误码 = %d (%v), want 1062", mysqlErrCode(err), err)
	}
	// 缺少必填字段的切片在写库前被拒绝。
	bad := []entity.KnowledgeChunk{{DocumentID: pub.ID, DocumentVersion: 1, ChunkIndex: 9}}
	if err := repo.CreateChunks(ctx, bad); err == nil {
		t.Fatal("缺少 content/content_hash 的切片应报错")
	}

	// 文档升级到 v2 后写入新切片，旧版本原样保留（索引切换期仍需回表读旧文本）。
	pub.Version = 2
	if err := repo.UpdateDocument(ctx, &pub); err != nil {
		t.Fatalf("文档升级 v2 失败: %v", err)
	}
	v2 := []entity.KnowledgeChunk{knowledgeChunk(pub.ID, 2, 0, "active"), knowledgeChunk(pub.ID, 2, 1, "active"), knowledgeChunk(pub.ID, 2, 2, "active")}
	if err := repo.CreateChunks(ctx, v2); err != nil {
		t.Fatalf("写入 v2 切片失败: %v", err)
	}
	oldChunks, err := repo.GetChunksByDocumentVersion(ctx, pub.ID, 1)
	if err != nil || len(oldChunks) != 2 {
		t.Fatalf("v2 写入后 v1 切片 = %d, %v; want 2（不被覆盖）", len(oldChunks), err)
	}

	// public scope 只取当前版本、active 且已审核通过的公共文档切片。
	current, err := repo.ListCurrentChunksByScope(ctx, "public", nil)
	if err != nil {
		t.Fatalf("public scope 查询失败: %v", err)
	}
	if len(current) != 3 {
		t.Fatalf("public scope 当前切片 = %d, want 3（仅 v2）", len(current))
	}
	for _, c := range current {
		if c.DocumentVersion != 2 {
			t.Fatalf("public scope 混入旧版本切片 %d (v%d)", c.ID, c.DocumentVersion)
		}
	}

	// 审核未通过 / 非 active 的公共文档不进入公共索引口径。
	pending := knowledgeDoc("kb-pending", "public", nil)
	pending.ReviewStatus = "pending"
	if err := repo.CreateDocument(ctx, &pending); err != nil {
		t.Fatalf("创建待审核文档失败: %v", err)
	}
	if err := repo.CreateChunks(ctx, []entity.KnowledgeChunk{knowledgeChunk(pending.ID, 1, 0, "active")}); err != nil {
		t.Fatalf("写入待审核切片失败: %v", err)
	}
	current, err = repo.ListCurrentChunksByScope(ctx, "public", nil)
	if err != nil || len(current) != 3 {
		t.Fatalf("待审核文档进入公共口径: %d 条, %v; want 3", len(current), err)
	}

	// 私有文档切片绝不进入公共 scope，且用户 scope 只看自己的私有文档。
	privA := knowledgeDoc("kb-v", "private", &alice.ID)
	privB := knowledgeDoc("kb-v", "private", &bob.ID)
	if err := repo.CreateDocument(ctx, &privA); err != nil {
		t.Fatalf("创建 alice 私有文档失败: %v", err)
	}
	if err := repo.CreateDocument(ctx, &privB); err != nil {
		t.Fatalf("创建 bob 私有文档失败: %v", err)
	}
	if err := repo.CreateChunks(ctx, []entity.KnowledgeChunk{
		knowledgeChunk(privA.ID, 1, 0, "active"),
		knowledgeChunk(privB.ID, 1, 0, "active"),
	}); err != nil {
		t.Fatalf("写入私有切片失败: %v", err)
	}
	if current, err = repo.ListCurrentChunksByScope(ctx, "public", nil); err != nil || len(current) != 3 {
		t.Fatalf("私有切片泄露到公共口径: %d 条, %v; want 3", len(current), err)
	}
	currentA, err := repo.ListCurrentChunksByScope(ctx, "user", &alice.ID)
	if err != nil {
		t.Fatalf("alice scope 查询失败: %v", err)
	}
	if len(currentA) != 1 || currentA[0].DocumentID != privA.ID {
		t.Fatalf("alice scope 切片 = %d, want 仅自己 1 条", len(currentA))
	}
	if _, err := repo.ListCurrentChunksByScope(ctx, "user", nil); err == nil {
		t.Fatal("user scope 缺少 owner 时应报错")
	}
	if _, err := repo.ListCurrentChunksByScope(ctx, "public", &alice.ID); !errors.Is(err, repository.ErrKnowledgeOwnerMismatch) {
		t.Fatalf("public scope 带 owner 错误 = %v, want ErrKnowledgeOwnerMismatch", err)
	}

	// 软删文档后其切片立即退出索引口径（即使文本仍在库里）。
	if err := repo.SoftDeleteDocument(ctx, pub.ID); err != nil {
		t.Fatalf("软删公共文档失败: %v", err)
	}
	if current, err = repo.ListCurrentChunksByScope(ctx, "public", nil); err != nil || len(current) != 0 {
		t.Fatalf("软删后公共口径 = %d 条, %v; want 0", len(current), err)
	}
}

func TestKnowledgeIndexVersionLifecycleAndConcurrency(t *testing.T) {
	repo, db := knowledgeRepo(t)
	ctx := context.Background()
	alice := mustUser(t, db, "kb-index-alice")

	newVersion := func(faiss string) *entity.KnowledgeIndexVersion {
		return &entity.KnowledgeIndexVersion{
			Scope:              "public",
			EmbeddingModel:     "mock-embedding",
			EmbeddingDimension: 768,
			FAISSPath:          ptr(faiss),
			BM25Path:           ptr("kb/bm25/" + strings.ReplaceAll(faiss, "/", "_")),
			Checksum:           ptr(hash64(faiss)),
		}
	}

	v1 := newVersion("kb/faiss/v1.faiss")
	if err := repo.CreateIndexVersion(ctx, v1); err != nil {
		t.Fatalf("创建 v1 索引版本失败: %v", err)
	}
	if v1.Status != "building" {
		t.Fatalf("新建状态 = %q, want building", v1.Status)
	}
	if err := repo.ActivateIndexVersion(ctx, v1.ID); err != nil {
		t.Fatalf("激活 v1 失败: %v", err)
	}
	active, err := repo.GetActiveIndexVersion(ctx, "public", nil)
	if err != nil || active == nil || active.ID != v1.ID {
		t.Fatalf("v1 激活后 active = %v, %v", active, err)
	}
	if active.BuiltAt == nil {
		t.Fatal("激活后 built_at 未写入")
	}

	// 切换到 v2：旧 active 变 retired，新版本变 active。
	v2 := newVersion("kb/faiss/v2.faiss")
	if err := repo.CreateIndexVersion(ctx, v2); err != nil {
		t.Fatalf("创建 v2 索引版本失败: %v", err)
	}
	if err := repo.UpdateIndexVersionBuildResult(ctx, v2.ID, 12, "kb/faiss/v2.faiss", "kb/bm25/v2.bm25", hash64("v2"), nil); err != nil {
		t.Fatalf("写入 v2 构建结果失败: %v", err)
	}
	if err := repo.ActivateIndexVersion(ctx, v2.ID); err != nil {
		t.Fatalf("切换到 v2 失败: %v", err)
	}
	active, err = repo.GetActiveIndexVersion(ctx, "public", nil)
	if err != nil || active == nil || active.ID != v2.ID {
		t.Fatalf("切换后 active = %v, %v; want v2", active, err)
	}
	old, err := repo.GetIndexVersion(ctx, v1.ID)
	if err != nil || old == nil || old.Status != "retired" {
		t.Fatalf("旧版本状态 = %v, %v; want retired", old, err)
	}

	// 产物未就绪（缺路径）不能切换；现有 active 保持不变。
	v3 := &entity.KnowledgeIndexVersion{Scope: "public", EmbeddingModel: "mock-embedding", EmbeddingDimension: 768}
	if err := repo.CreateIndexVersion(ctx, v3); err != nil {
		t.Fatalf("创建 v3 索引版本失败: %v", err)
	}
	if err := repo.ActivateIndexVersion(ctx, v3.ID); !errors.Is(err, repository.ErrKnowledgeIndexNotReady) {
		t.Fatalf("未就绪激活错误 = %v, want ErrKnowledgeIndexNotReady", err)
	}
	if active, _ = repo.GetActiveIndexVersion(ctx, "public", nil); active == nil || active.ID != v2.ID {
		t.Fatalf("切换失败后 active = %v, want 保持 v2", active)
	}
	// 非 building 版本不能再激活。
	if err := repo.ActivateIndexVersion(ctx, v1.ID); !errors.Is(err, repository.ErrKnowledgeIndexVersionNotBuildable) {
		t.Fatalf("激活 retired 版本错误 = %v, want ErrKnowledgeIndexVersionNotBuildable", err)
	}
	if err := repo.ActivateIndexVersion(ctx, 999999); !errors.Is(err, repository.ErrKnowledgeIndexVersionNotFound) {
		t.Fatalf("激活不存在版本错误 = %v, want ErrKnowledgeIndexVersionNotFound", err)
	}

	// 数据库唯一索引兜底：绕过 Repository 直接写第二个 active 必须 1062。
	raw := newVersion("kb/faiss/raw.faiss")
	raw.Status = "active"
	if err := db.Create(raw).Error; mysqlErrCode(err) != 1062 {
		t.Fatalf("直接写第二个 active 错误码 = %d (%v), want 1062", mysqlErrCode(err), err)
	}

	// FailIndexVersion 幂等且绝不改写 active/retired。
	if err := repo.FailIndexVersion(ctx, v3.ID); err != nil {
		t.Fatalf("标记 v3 failed 失败: %v", err)
	}
	if err := repo.FailIndexVersion(ctx, v3.ID); err != nil {
		t.Fatalf("重复标记 v3 failed 应幂等: %v", err)
	}
	if err := repo.FailIndexVersion(ctx, v2.ID); !errors.Is(err, repository.ErrKnowledgeIndexVersionNotBuildable) {
		t.Fatalf("标记 active 版本 failed 错误 = %v, want ErrKnowledgeIndexVersionNotBuildable", err)
	}
	if active, _ = repo.GetActiveIndexVersion(ctx, "public", nil); active == nil || active.ID != v2.ID {
		t.Fatalf("失败标记后 active 被改写: %v", active)
	}

	// 不同 scope 的 active 互不影响；user scope 隔离到 owner。
	userV := &entity.KnowledgeIndexVersion{
		Scope:              "user",
		OwnerUserID:        &alice.ID,
		EmbeddingModel:     "mock-embedding",
		EmbeddingDimension: 768,
		FAISSPath:          ptr("kb/faiss/user-alice.faiss"),
		BM25Path:           ptr("kb/bm25/user-alice.bm25"),
		Checksum:           ptr(hash64("user-alice")),
	}
	if err := repo.CreateIndexVersion(ctx, userV); err != nil {
		t.Fatalf("创建用户索引版本失败: %v", err)
	}
	if err := repo.ActivateIndexVersion(ctx, userV.ID); err != nil {
		t.Fatalf("激活用户索引版本失败: %v", err)
	}
	if active, _ = repo.GetActiveIndexVersion(ctx, "user", &alice.ID); active == nil || active.ID != userV.ID {
		t.Fatalf("用户 scope active = %v, want %d", active, userV.ID)
	}
	if active, _ = repo.GetActiveIndexVersion(ctx, "public", nil); active == nil || active.ID != v2.ID {
		t.Fatalf("用户索引激活影响了公共 active: %v", active)
	}
	if _, err := repo.GetActiveIndexVersion(ctx, "user", nil); err == nil {
		t.Fatal("user scope 缺少 owner 时应报错")
	}

	// 并发切换：同一 scope 的并发激活由行锁串行化，结束后有且只有一个 active。
	versions := make([]*entity.KnowledgeIndexVersion, 4)
	for i := range versions {
		versions[i] = newVersion(fmt.Sprintf("kb/faiss/concurrent-%d.faiss", i))
		if err := repo.CreateIndexVersion(ctx, versions[i]); err != nil {
			t.Fatalf("创建并发版本 %d 失败: %v", i, err)
		}
	}
	var wg sync.WaitGroup
	errs := make([]error, len(versions))
	for i, v := range versions {
		wg.Add(1)
		go func(i int, id uint64) {
			defer wg.Done()
			errs[i] = repo.ActivateIndexVersion(ctx, id)
		}(i, v.ID)
	}
	wg.Wait()

	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
		}
	}
	if succeeded == 0 {
		t.Fatalf("并发切换全部失败: %v", errs)
	}
	var actives int64
	if err := db.Model(&entity.KnowledgeIndexVersion{}).
		Where("scope = ? AND status = ?", "public", "active").Count(&actives).Error; err != nil {
		t.Fatalf("统计 active 失败: %v", err)
	}
	if actives != 1 {
		t.Fatalf("并发切换后 active 数量 = %d, want 1", actives)
	}
}

func TestKnowledgeIndexArtifactPathAndDatabaseGuards(t *testing.T) {
	repo, db := knowledgeRepo(t)
	ctx := context.Background()
	alice := mustUser(t, db, "kb-guard-alice")

	base := func() *entity.KnowledgeIndexVersion {
		return &entity.KnowledgeIndexVersion{
			Scope:              "public",
			EmbeddingModel:     "mock-embedding",
			EmbeddingDimension: 768,
			FAISSPath:          ptr("kb/faiss/a.faiss"),
			BM25Path:           ptr("kb/bm25/a.bm25"),
			Checksum:           ptr(hash64("a")),
		}
	}

	// 绝对路径、盘符、反斜杠、.. 逃逸一律拒绝，避免用户指定任意文件路径。
	for _, path := range []string{"/etc/passwd", "C:\\kb\\a.faiss", "..\\kb\\a.faiss", "../kb/a.faiss", "../a.faiss"} {
		v := base()
		v.FAISSPath = ptr(path)
		if err := repo.CreateIndexVersion(ctx, v); !errors.Is(err, repository.ErrKnowledgeInvalidIndexPath) {
			t.Fatalf("路径 %q 错误 = %v, want ErrKnowledgeInvalidIndexPath", path, err)
		}
	}
	// 构建结果写入同样校验路径。
	v := base()
	if err := repo.CreateIndexVersion(ctx, v); err != nil {
		t.Fatalf("创建索引版本失败: %v", err)
	}
	if err := repo.UpdateIndexVersionBuildResult(ctx, v.ID, 1, "C:\\x.faiss", "kb/bm25/a.bm25", hash64("x"), nil); !errors.Is(err, repository.ErrKnowledgeInvalidIndexPath) {
		t.Fatalf("构建结果非法路径错误 = %v, want ErrKnowledgeInvalidIndexPath", err)
	}
	// 只有 building 版本能写构建结果：先激活再写入应被拒绝。
	if err := repo.ActivateIndexVersion(ctx, v.ID); err != nil {
		t.Fatalf("激活失败: %v", err)
	}
	if err := repo.UpdateIndexVersionBuildResult(ctx, v.ID, 1, "kb/faiss/a.faiss", "kb/bm25/a.bm25", hash64("a"), nil); !errors.Is(err, repository.ErrKnowledgeIndexVersionNotBuildable) {
		t.Fatalf("active 版本写构建结果错误 = %v, want ErrKnowledgeIndexVersionNotBuildable", err)
	}
	// 新建索引版本只允许 building。
	forced := base()
	forced.Status = "active"
	if err := repo.CreateIndexVersion(ctx, forced); !errors.Is(err, repository.ErrKnowledgeIndexVersionNotBuildable) {
		t.Fatalf("强制 active 新建错误 = %v, want ErrKnowledgeIndexVersionNotBuildable", err)
	}
	// embedding_dimension 必须 > 0（Repository 与 CHECK 双重兜底）。
	zeroDim := base()
	zeroDim.EmbeddingDimension = 0
	if err := repo.CreateIndexVersion(ctx, zeroDim); err == nil {
		t.Fatal("embedding_dimension=0 应报错")
	}

	// 数据库 CHECK 兜底：public 文档带 owner 无法直接写入。
	badDoc := knowledgeDoc("kb-check", "public", &alice.ID)
	if err := db.Create(&badDoc).Error; mysqlErrCode(err) != 3819 {
		t.Fatalf("public+owner 直接写入错误码 = %d (%v), want 3819", mysqlErrCode(err), err)
	}
	// 数据库 CHECK 兜底：非法 visibility 直接写入被拒绝。
	badVisibility := knowledgeDoc("kb-check2", "public", nil)
	badVisibility.Visibility = "shared"
	if err := db.Create(&badVisibility).Error; mysqlErrCode(err) != 3819 {
		t.Fatalf("非法 visibility 直接写入错误码 = %d (%v), want 3819", mysqlErrCode(err), err)
	}

	// RESTRICT 外键兜底：仍有切片时不允许物理删除文档。
	doc := knowledgeDoc("kb-restrict", "public", nil)
	if err := repo.CreateDocument(ctx, &doc); err != nil {
		t.Fatalf("创建文档失败: %v", err)
	}
	if err := repo.CreateChunks(ctx, []entity.KnowledgeChunk{knowledgeChunk(doc.ID, 1, 0, "active")}); err != nil {
		t.Fatalf("创建切片失败: %v", err)
	}
	if err := db.Exec("DELETE FROM knowledge_document WHERE id = ?", doc.ID).Error; mysqlErrCode(err) != 1451 {
		t.Fatalf("物理删除带切片文档错误码 = %d (%v), want 1451", mysqlErrCode(err), err)
	}
}

func TestKnowledgeChunkIDIsRetrievalKey(t *testing.T) {
	repo, _ := knowledgeRepo(t)
	ctx := context.Background()

	doc := knowledgeDoc("kb-faiss", "public", nil)
	if err := repo.CreateDocument(ctx, &doc); err != nil {
		t.Fatalf("创建文档失败: %v", err)
	}
	chunks := []entity.KnowledgeChunk{knowledgeChunk(doc.ID, 1, 0, "active"), knowledgeChunk(doc.ID, 1, 1, "active")}
	if err := repo.CreateChunks(ctx, chunks); err != nil {
		t.Fatalf("创建切片失败: %v", err)
	}
	// FAISS IndexIDMap2 的外部 ID 直接存 knowledge_chunk.id，命中后按该 ID 回表。
	for _, want := range chunks {
		got, err := repo.GetChunk(ctx, want.ID)
		if err != nil || got == nil {
			t.Fatalf("按 chunk.id=%d 回表失败: %v", want.ID, err)
		}
		if got.ID != want.ID || got.DocumentID != doc.ID || got.DocumentVersion != 1 || got.Content != want.Content {
			t.Fatalf("回表结果不匹配: %+v", got)
		}
	}
	if got, err := repo.GetChunk(ctx, 999999); err != nil || got != nil {
		t.Fatalf("不存在的 chunk 回表 = %v, %v; want nil, nil", got, err)
	}
}
