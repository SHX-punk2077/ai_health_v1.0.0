-- 000005_knowledge_base.up.sql
-- 第六阶段 Step 1：知识库数据模型（文档 / 切片 / 索引版本）。
-- 只新增三张表与约束，不修改 000001-000004，不写入任何业务数据。
--
-- 设计要点：
--   1. 文档内容不可变：更新文档时 version+1 并写入新版本切片，旧版本切片原样保留，
--      因此切换索引期间旧索引仍可回表读取旧切片。
--   2. doc_key 只在同一 namespace 内唯一：公共文档为 0，私有文档为 owner_user_id，
--      由生成列 owner_scope 表达，避免不同用户的同名文档互相冲突。
--   3. 同一 scope（public 或某个 user）最多一个 active 索引版本，由生成列
--      active_owner_scope + 唯一索引保证；NULL 不参与唯一性，building/failed/retired
--      可以并存。
--   4. 切片只存原始文本与元数据，向量由应用侧 FAISS/BM25 维护，不入 MySQL。
--   5. chunk.document_id 使用 RESTRICT，禁止物理删除仍有切片的文档；
--      应用层软删文档时需在同一事务内把切片置为 disabled。

CREATE TABLE knowledge_document (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '文档ID',
  doc_key VARCHAR(128) NOT NULL COMMENT '业务文档键，仅在同一 owner_scope 内唯一',
  title VARCHAR(255) NOT NULL COMMENT '文档标题',
  category VARCHAR(50) NOT NULL COMMENT '分类：disease/exercise/nutrition/guide 等',
  source_type VARCHAR(30) NOT NULL COMMENT '来源类型：manual/guideline/website/book 等',
  source_name VARCHAR(200) DEFAULT NULL COMMENT '来源名称或机构',
  source_url VARCHAR(1000) DEFAULT NULL COMMENT '来源链接，可为空',
  publisher VARCHAR(200) DEFAULT NULL COMMENT '出版方/发布机构',
  published_at DATE DEFAULT NULL COMMENT '来源发布时间',
  fetched_at DATETIME(3) DEFAULT NULL COMMENT '抓取或录入时间',
  license VARCHAR(100) DEFAULT NULL COMMENT '许可协议标识',
  language VARCHAR(20) NOT NULL DEFAULT 'zh-CN' COMMENT '内容语言',
  content_hash CHAR(64) NOT NULL COMMENT '当前版本原始内容 SHA-256',
  version INT UNSIGNED NOT NULL DEFAULT 1 COMMENT '文档当前版本号，内容不可变，更新时递增',
  status VARCHAR(20) NOT NULL DEFAULT 'draft' COMMENT '状态：draft/active/archived/failed',
  review_status VARCHAR(20) NOT NULL DEFAULT 'pending' COMMENT '审核状态：pending/approved/rejected',
  reviewed_by BIGINT UNSIGNED DEFAULT NULL COMMENT '审核人用户ID，权限由 Service 控制',
  reviewed_at DATETIME(3) DEFAULT NULL COMMENT '审核时间',
  visibility VARCHAR(20) NOT NULL COMMENT '可见性：public（公共知识库）/private（用户私有）',
  owner_user_id BIGINT UNSIGNED DEFAULT NULL COMMENT '私有文档归属用户；公共文档必须为 NULL',
  owner_scope BIGINT UNSIGNED GENERATED ALWAYS AS (IFNULL(owner_user_id, 0)) STORED NOT NULL COMMENT '命名空间：公共为0，私有为 owner_user_id',
  chunk_count INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '当前版本切片数量（由应用维护）',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '创建时间',
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3) COMMENT '更新时间',
  deleted_at DATETIME(3) DEFAULT NULL COMMENT '软删时间；软删时同事务禁用切片',
  PRIMARY KEY (id),
  UNIQUE KEY uk_knowledge_document_key_owner (doc_key, owner_scope),
  KEY idx_knowledge_document_owner (owner_user_id, id),
  KEY idx_knowledge_document_visibility_status (visibility, status, review_status),
  KEY idx_knowledge_document_reviewed_by (reviewed_by),
  CONSTRAINT fk_knowledge_document_owner FOREIGN KEY (owner_user_id) REFERENCES sys_user(id)
    ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT fk_knowledge_document_reviewer FOREIGN KEY (reviewed_by) REFERENCES sys_user(id)
    ON DELETE SET NULL ON UPDATE CASCADE,
  CONSTRAINT ck_knowledge_document_visibility CHECK (visibility IN ('public','private')),
  CONSTRAINT ck_knowledge_document_owner_visibility CHECK ((visibility = 'public' AND owner_user_id IS NULL) OR (visibility = 'private' AND owner_user_id IS NOT NULL)),
  CONSTRAINT ck_knowledge_document_status CHECK (status IN ('draft','active','archived','failed')),
  CONSTRAINT ck_knowledge_document_review_status CHECK (review_status IN ('pending','approved','rejected'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC
COMMENT='知识库文档主表，public 仅 approved+active 可进入公共索引';

CREATE TABLE knowledge_chunk (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '切片ID，同时作为 FAISS 外部向量ID',
  document_id BIGINT UNSIGNED NOT NULL COMMENT '所属文档ID',
  document_version INT UNSIGNED NOT NULL COMMENT '切片所属文档版本，与写入时的 document.version 一致',
  chunk_index INT UNSIGNED NOT NULL COMMENT '同一文档版本内的切片序号，从0开始',
  content MEDIUMTEXT NOT NULL COMMENT '切片原始文本，检索命中后回表读取',
  content_hash CHAR(64) NOT NULL COMMENT '切片文本 SHA-256',
  token_count INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '估算 token 数',
  heading_path VARCHAR(512) DEFAULT NULL COMMENT '标题层级路径，如 第一章 > 第一节',
  page_no INT UNSIGNED DEFAULT NULL COMMENT '来源页码，可为空',
  metadata JSON DEFAULT NULL COMMENT '切片附加元数据（不含向量）',
  status VARCHAR(20) NOT NULL DEFAULT 'active' COMMENT '状态：active/disabled；disabled 立即退出检索',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '创建时间',
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3) COMMENT '更新时间',
  PRIMARY KEY (id),
  UNIQUE KEY uk_knowledge_chunk_doc_version_index (document_id, document_version, chunk_index),
  CONSTRAINT fk_knowledge_chunk_document FOREIGN KEY (document_id) REFERENCES knowledge_document(id)
    ON DELETE RESTRICT ON UPDATE CASCADE,
  CONSTRAINT ck_knowledge_chunk_status CHECK (status IN ('active','disabled'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC
COMMENT='知识库切片，按文档版本不可变保存原始文本';

CREATE TABLE knowledge_index_version (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '索引版本ID',
  scope VARCHAR(20) NOT NULL COMMENT '索引范围：public（公共索引）/user（用户私有索引）',
  owner_user_id BIGINT UNSIGNED DEFAULT NULL COMMENT 'user 范围必须非空；public 必须为 NULL',
  embedding_model VARCHAR(100) NOT NULL COMMENT 'Embedding 模型标识',
  embedding_dimension SMALLINT UNSIGNED NOT NULL COMMENT '向量维度',
  chunk_count INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '本次索引包含的切片数量',
  faiss_path VARCHAR(255) DEFAULT NULL COMMENT '应用内部相对路径，禁止外部传入绝对路径',
  bm25_path VARCHAR(255) DEFAULT NULL COMMENT '应用内部相对路径，禁止外部传入绝对路径',
  config JSON DEFAULT NULL COMMENT '构建参数快照（切片器版本、topK、分词器等）',
  checksum CHAR(64) DEFAULT NULL COMMENT '索引产物校验和（含 id_map），用于一致性核验',
  status VARCHAR(20) NOT NULL DEFAULT 'building' COMMENT '状态：building/active/retired/failed',
  active_owner_scope BIGINT UNSIGNED GENERATED ALWAYS AS (IF(status = 'active', IFNULL(owner_user_id, 0), NULL)) STORED COMMENT '仅 active 时取值，用于唯一约束',
  built_at DATETIME(3) DEFAULT NULL COMMENT '构建完成/激活时间',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '创建时间',
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3) COMMENT '更新时间',
  PRIMARY KEY (id),
  UNIQUE KEY uk_knowledge_index_active_scope (scope, active_owner_scope),
  KEY idx_knowledge_index_owner (owner_user_id),
  CONSTRAINT fk_knowledge_index_owner FOREIGN KEY (owner_user_id) REFERENCES sys_user(id)
    ON DELETE RESTRICT ON UPDATE RESTRICT,
  CONSTRAINT ck_knowledge_index_scope CHECK (scope IN ('public','user')),
  CONSTRAINT ck_knowledge_index_scope_owner CHECK ((scope = 'public' AND owner_user_id IS NULL) OR (scope = 'user' AND owner_user_id IS NOT NULL)),
  CONSTRAINT ck_knowledge_index_status CHECK (status IN ('building','active','retired','failed')),
  CONSTRAINT ck_knowledge_index_dimension CHECK (embedding_dimension > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC
COMMENT='知识库向量索引版本，同一 scope 至多一个 active';

-- 回滚见 000005_knowledge_base.down.sql，按外键依赖倒序删除。