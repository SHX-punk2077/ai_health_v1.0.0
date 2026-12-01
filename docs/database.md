# 数据表与 GORM 模型

> **Schema 来源**：按顺序执行 `backend/migrations/*.up.sql`。基础表来自 `000001_init.up.sql`
> （由 `ai_health_mysql8_init.sql` 整理），运动配置与建议历史来自 `000004_sport_recommendation.up.sql`，
> 知识库三表来自 `000005_knowledge_base.up.sql`，运动建议草稿表来自 `000006_sport_recommendation_draft.up.sql`；
> `000007_online_quota_and_answer_source.up.sql` 只新增列（`sys_user.online_deepseek_used`、`ai_message.answer_source`），不建表；
> `000002_seed.up.sql`、`000003_rbac_permissions.up.sql` 是数据迁移，不建表。
> 生产环境禁用 `AutoMigrate`，模型标签只声明既有结构；任何表结构变更必须先写 migration。
> 表结构审查结论与改进建议见 [database-review.md](database-review.md)。

## 1. 19 张应用表与 entity 对应

> **计数口径**：19 张应用表 = `000001` 的 13 张 + `000004` 的 2 张 + `000005` 的 3 张 + `000006` 的 1 张。`000002_seed` 与 `000003_rbac_permissions` 是数据迁移，不新增表。通过 golang-migrate 执行迁移的数据库还会有 `schema_migrations` 元数据表；它不属于 19 张应用表。测试库表数取决于是否由测试流程创建该迁移元数据表，不在此将其计入应用表数。

| # | 表 | entity | 主键 | 软删除 | 关键关联 |
| --- | --- | --- | --- | --- | --- |
| 1 | `sys_user` | [sys_user.go](../backend/internal/model/entity/sys_user.go) | `id` | 是（`deleted_at`） | 角色、档案、记录、OAuth、AI 会话 |
| 2 | `sys_oauth_identity` | [sys_oauth_identity.go](../backend/internal/model/entity/sys_oauth_identity.go) | `id` | 否 | `user_id` → `sys_user.id` |
| 3 | `sys_role` | [sys_role.go](../backend/internal/model/entity/sys_role.go) | `id` | 否 | 用户、菜单（多对多） |
| 4 | `sys_menu` | [sys_menu.go](../backend/internal/model/entity/sys_menu.go) | `id` | 否 | `parent_id` 自关联、角色（多对多） |
| 5 | `sys_user_role` | [sys_user_role.go](../backend/internal/model/entity/sys_user_role.go) | `id` | 否 | 用户-角色关联实体 |
| 6 | `sys_role_menu` | [sys_role_menu.go](../backend/internal/model/entity/sys_role_menu.go) | `id` | 否 | 角色-菜单关联实体 |
| 7 | `health_profile` | [health_profile.go](../backend/internal/model/entity/health_profile.go) | `id` | 否 | `user_id` 唯一，一人一档 |
| 8 | `health_record` | [health_record.go](../backend/internal/model/entity/health_record.go) | `id` | 否 | `user_id` → `sys_user.id` |
| 9 | `sport_type` | [sport_type.go](../backend/internal/model/entity/sport_type.go) | `id` | 否 | 运动建议、疾病注意事项 |
| 10 | `sport_info` | [sport_info.go](../backend/internal/model/entity/sport_info.go) | `id` | 否 | `sport_type_id` → `sport_type.id` |
| 11 | `sport_disease_detail` | [sport_disease_detail.go](../backend/internal/model/entity/sport_disease_detail.go) | `id` | 否 | `sport_type_id` → `sport_type.id` |
| 12 | `ai_conversation` | [ai_conversation.go](../backend/internal/model/entity/ai_conversation.go) | `id` | 是（`deleted_at`） | `user_id` → `sys_user.id`，含消息 |
| 13 | `ai_message` | [ai_message.go](../backend/internal/model/entity/ai_message.go) | `id` | 否 | `conversation_id` → `ai_conversation.id` |
| 14 | `sport_user_config` | [sport_user_config.go](../backend/internal/model/entity/sport_user_config.go) | `id` | 否 | `user_id` 唯一 → `sys_user.id`，一人一份当前运动配置 |
| 15 | `sport_recommendation` | [sport_recommendation.go](../backend/internal/model/entity/sport_recommendation.go) | `id` | 否 | `user_id` → `sys_user.id`；`config_id` → `sport_user_config.id`（SET NULL） |
| 16 | `knowledge_document` | [knowledge_document.go](../backend/internal/model/entity/knowledge_document.go) | `id` | 是（`deleted_at`） | `owner_user_id` / `reviewed_by` → `sys_user.id`，含切片 |
| 17 | `knowledge_chunk` | [knowledge_chunk.go](../backend/internal/model/entity/knowledge_chunk.go) | `id` | 否 | `document_id` → `knowledge_document.id`（RESTRICT） |
| 18 | `knowledge_index_version` | [knowledge_index_version.go](../backend/internal/model/entity/knowledge_index_version.go) | `id` | 否 | `owner_user_id` → `sys_user.id`（RESTRICT） |
| 19 | `sport_recommendation_draft` | [sport_recommendation_draft.go](../backend/internal/model/entity/sport_recommendation_draft.go) | `id` | 否 | `user_id` → `sys_user.id`；确认后关联正式建议 |

公共约定写在 [entity.go](../backend/internal/model/entity/entity.go)：每表手写 `TableName()`，每列显式 `column` / `type`，
索引名与外键名照抄 migration。关联字段只用于 `Preload` / `Joins`，新增关联统一 `json:"-"`，避免污染接口响应。

## 2. 数据库字段与 Go 类型映射

### 2.1 标量类型

| MySQL 类型 | Go 类型 | 说明 |
| --- | --- | --- |
| `BIGINT UNSIGNED` | `uint64` | 主键、外键；JSON 输出用 `string` 避免 JS 精度丢失（现有 DTO 约定） |
| `INT UNSIGNED` | `uint32` | 计数、饮水量、token 数 |
| `SMALLINT UNSIGNED` | `uint16` | 血压、心率、时长 |
| `TINYINT UNSIGNED` | `uint8` | 状态、性别、风险等级等枚举 |
| `TINYINT(1)` | `bool` | `sys_menu.is_hidden` / `is_enabled`、`sport_recommendation.seek_medical_attention` 这类真布尔 |
| `DECIMAL(p,s)` | `*decimal.Decimal` | 本项目所有 DECIMAL 列均可空；非空场景用 `decimal.Decimal`，**禁止 float** |
| `DATETIME(3)` | `time.Time` | 非空时间列；毫秒精度；统一 UTC 存取 |
| `DATE` | `*time.Time` | 例如 `health_profile.birth_date` |
| `VARCHAR(n)` | `string` / `*string` | 非空用 `string`，可空用指针 |
| `TEXT` / `MEDIUMTEXT` | `string` / `*string` | 可空文本用指针；注意 MEDIUMTEXT 上限 16MB |
| `JSON` | `json.RawMessage` / `[]uint64` | `sport_user_config.preferred_type_ids` 用 `[]uint64`（GORM `serializer:json`）；建议的 `plan`、`warnings`、`symptom_flags`、`health_snapshot` 用 `json.RawMessage`，不建 JSON 外键 |
| `deleted_at DATETIME(3)` | `gorm.DeletedAt` | 仅 `sys_user`、`ai_conversation`、`knowledge_document` |
| 生成列（`GENERATED ALWAYS ... STORED`） | 普通标量类型 + `gorm:"...;->"` | `knowledge_document.owner_scope`、`knowledge_index_version.active_owner_scope`，只读，由数据库计算 |

### 2.3 历史新增列（000007，仅保留结构）

| 表.列 | 类型 | 默认/可空 | 用途 |
| --- | --- | --- | --- |
| `sys_user.online_deepseek_used` | `TINYINT UNSIGNED` | `NOT NULL DEFAULT 0` | 历史字段（PHASE30 在线计次）。当前后端已移除在线额度功能，不再读写该列；保留结构以兼容历史数据，不对普通用户序列化 |
| `ai_message.answer_source` | `VARCHAR(20)` | 可空，默认 NULL | 回答来源：当前后端只写 `offline`；历史数据可能为 `online` 或 NULL，前端分别显示“历史回答”/“来源未记录” |

- 两列均只新增，不修改既有主键、索引、历史数据；旧用户自动为 0 次，旧消息为 NULL。
- 当前后端不再产生 `online` 值，也不再用 `online_deepseek_used` 做额度预占；它们不代表当前可用功能。
- `000007` down 仅删除这两列，不触碰其他业务列。

### 2.2 可空、时间与 DECIMAL 细则

- **可空列一律用指针**：`*string`、`*uint8`、`*uint16`、`*uint32`、`*time.Time`、`*decimal.Decimal`。
  非空列不使用指针，避免业务层反复判空。
- **DECIMAL 用 shopspring/decimal**：读写都走字符串/精确十进制，不经过二进制浮点；
  `DECIMAL(5,2)`、`DECIMAL(6,2)`、`DECIMAL(4,2)` 的标度已在列定义中固定。
- **UTC 是唯一存储基准**：`DATETIME(3)` 不带时区，应用写入 UTC，展示层再转 `Asia/Shanghai`。
  `bootstrap.NewDB` 会强制 `parseTime=true`、`loc=UTC`、`time_zone='+00:00'`，即使部署 DSN 误写 `loc=Local`。
- **毫秒精度**：时间标签使用 `type:datetime(3)`；GORM 写入用 `autoCreateTime:milli` / `autoUpdateTime:milli`。
- **扫描 NULL 的注意点**：GORM v1.25 对 `*decimal.Decimal` 的 NULL 扫描，在目标字段已有非 nil 值时可能保留旧值。
  查询请使用新的零值结构体；测试 `TestNullableFields` 已覆盖。
- **JSON 序列化**：`SysUser.PasswordHash` 为 `json:"-"`；所有关联字段为 `json:"-"`。
  `SportInfo.SportType` 保留 `json:"sportType,omitempty"` 供现有 DTO 使用。

## 3. 关联关系

```mermaid
erDiagram
    SYS_USER ||--o{ SYS_OAUTH_IDENTITY : "1:N 第三方身份"
    SYS_USER ||--o{ SYS_USER_ROLE : "1:N 授权"
    SYS_ROLE ||--o{ SYS_USER_ROLE : "1:N 被授权"
    SYS_ROLE ||--o{ SYS_ROLE_MENU : "1:N 授权"
    SYS_MENU ||--o{ SYS_ROLE_MENU : "1:N 被授权"
    SYS_MENU ||--o{ SYS_MENU : "parent_id 自关联"
    SYS_USER ||--o| HEALTH_PROFILE : "1:1 当前档案"
    SYS_USER ||--o{ HEALTH_RECORD : "1:N 测量历史"
    SYS_USER ||--o{ AI_CONVERSATION : "1:N 会话"
    AI_CONVERSATION ||--o{ AI_MESSAGE : "1:N 消息"
    SPORT_TYPE ||--o{ SPORT_INFO : "1:N 运动建议"
    SPORT_TYPE ||--o{ SPORT_DISEASE_DETAIL : "1:N 疾病注意"
    SYS_USER ||--o| SPORT_USER_CONFIG : "1:1 当前运动配置"
    SYS_USER ||--o{ SPORT_RECOMMENDATION : "1:N 建议历史"
    SPORT_USER_CONFIG ||--o{ SPORT_RECOMMENDATION : "1:N 生成来源"
    SYS_USER ||--o{ KNOWLEDGE_DOCUMENT : "1:N 私有文档 owner"
    SYS_USER ||--o{ KNOWLEDGE_DOCUMENT : "1:N 审核人 reviewed_by"
    KNOWLEDGE_DOCUMENT ||--o{ KNOWLEDGE_CHUNK : "1:N 切片（按版本）"
    SYS_USER ||--o{ KNOWLEDGE_INDEX_VERSION : "1:N 用户索引"
```

### 3.1 GORM 关联字段

| 模型字段 | 类型 | GORM 标签要点 |
| --- | --- | --- |
| `SysUser.Roles` | `[]SysRole` | `many2many:sys_user_role` + `joinForeignKey:UserID` / `joinReferences:RoleID` |
| `SysRole.Users` | `[]SysUser` | 同一 join 表的反向多对多 |
| `SysRole.Menus` | `[]SysMenu` | `many2many:sys_role_menu` |
| `SysMenu.Roles` | `[]SysRole` | 同一 join 表的反向多对多 |
| `SysMenu.Children` | `[]*SysMenu` | `foreignKey:ParentID`，自关联；保留 `json:"children,omitempty"` |
| `SysUser.Profile` | `*HealthProfile` | has one，`foreignKey:UserID`，外键 `fk_health_profile_user` |
| `HealthProfile.User` | `*SysUser` | belongs to，`references:ID` |
| `HealthProfile.Records` | `[]HealthRecord` | has many，`foreignKey:UserID;references:UserID;constraint:-`（按用户而非档案关联，避免生成错误的 `health_record.user_id → health_profile.user_id` 外键） |
| `SysUser.OauthIdentities` | `[]SysOauthIdentity` | has many，`fk_oauth_user` |
| `SysUser.HealthRecords` | `[]HealthRecord` | has many，`fk_health_record_user` |
| `SysUser.Conversations` | `[]AIConversation` | has many，`fk_ai_conversation_user` |
| `SportType.Infos` | `[]SportInfo` | has many，`fk_sport_info_type`（RESTRICT） |
| `SportType.DiseaseDetails` | `[]SportDiseaseDetail` | has many，`fk_sport_disease_type`（RESTRICT） |
| `SportUserConfig.User` | `*SysUser` | belongs to，`references:ID`，外键 `fk_sport_user_config_user` |
| `SportRecommendation.User` | `*SysUser` | belongs to，`references:ID`，外键 `fk_sport_recommendation_user` |
| `SportRecommendation.Config` | `*SportUserConfig` | belongs to，`references:ID`，外键 `fk_sport_recommendation_config`（SET NULL） |
| `AIConversation.Messages` | `[]AIMessage` | has many，`fk_ai_message_conversation`；保留 `json:"messages,omitempty"` |
| `AIMessage.Conversation` | `*AIConversation` | belongs to，`references:ID` |
| `KnowledgeDocument.Owner` | `*SysUser` | belongs to，外键 `fk_knowledge_document_owner`（RESTRICT） |
| `KnowledgeDocument.Reviewer` | `*SysUser` | belongs to，外键 `fk_knowledge_document_reviewer`（SET NULL） |
| `KnowledgeChunk.Document` | `*KnowledgeDocument` | belongs to，外键 `fk_knowledge_chunk_document`（RESTRICT） |
| `KnowledgeIndexVersion.Owner` | `*SysUser` | belongs to，外键 `fk_knowledge_index_owner`（RESTRICT） |

关联表必须用 `SetupJoinTable` 注册，禁止 GORM 推导中间表：

```go
entity.SetupJoinTables(db) // 注册 sys_user_role / sys_role_menu 四组多对多
```

### 3.2 外键动作（与 migration 一致）

| 外键 | 动作 |
| --- | --- |
| 用户相关（OAuth、授权、档案、记录、AI 会话） | `ON DELETE CASCADE ON UPDATE CASCADE` |
| `sys_menu.parent_id` | `ON DELETE SET NULL ON UPDATE CASCADE` |
| `sport_info.sport_type_id` / `sport_disease_detail.sport_type_id` | `ON DELETE RESTRICT ON UPDATE CASCADE` |
| `sport_user_config.user_id` / `sport_recommendation.user_id` | `ON DELETE CASCADE ON UPDATE CASCADE` |
| `sport_recommendation.config_id` | `ON DELETE SET NULL ON UPDATE CASCADE` |
| `ai_message.conversation_id` | `ON DELETE CASCADE ON UPDATE CASCADE` |
| `knowledge_document.owner_user_id` / `knowledge_index_version.owner_user_id` | `ON DELETE RESTRICT ON UPDATE RESTRICT` |
| `knowledge_document.reviewed_by` | `ON DELETE SET NULL ON UPDATE CASCADE` |
| `knowledge_chunk.document_id` | `ON DELETE RESTRICT ON UPDATE CASCADE` |

> 软删除（`sys_user`、`ai_conversation`、`knowledge_document`）不会触发数据库级联；只有物理删除才会。
> 知识库的 `owner_user_id` 之所以用 RESTRICT 而不是 CASCADE，是因为 MySQL 不允许 CHECK 约束引用的列
> 带级联动作（Error 3823）：`ck_knowledge_document_owner_visibility` / `ck_knowledge_index_scope_owner`
> 需要读取 owner 列，故用户外键改为 RESTRICT，删除用户前必须先处理其知识库数据。
> 测试 `TestUserSoftDelete` 明确断言了这一点。

## 4. 连接、事务与并发

- **连接**：`bootstrap.NewDB` 使用 GORM MySQL Driver；DSN 从 `AIH_MYSQL_DSN` / `configs/config.yaml` 读取，
  代码不硬编码账号密码。连接池 `MaxOpen=25`、`MaxIdle=10`，`ConnMaxLifetime=1h`、`ConnMaxIdleTime=10m`。
- **超时与检查**：DSN 未配置 `timeout` 时补 5s；启动时 `PingContext` 5s 超时；`CloseDB` 在进程退出时释放连接。
- **日志**：release 用 `Warn`，debug 用 `Info`；慢查询阈值来自 `mysql.slow_threshold`（默认 200ms）。
- **禁止 AutoMigrate**：`NewDB` 不调用 `AutoMigrate`；测试库由 migration 初始化。
- **注册事务**：`UserRepo.CreateWithRole` 在同一事务内创建用户并绑定默认角色；任一步失败整体回滚。
- **AI 消息并发**：`AIRepo.AppendMessage` 先对 `ai_conversation` 行加 `SELECT ... FOR UPDATE`，
  再计算 `MAX(sequence_no)+1` 并插入；`uk_ai_message_conversation_sequence` 是最终唯一性保障。
- **健康档案与历史分开**：`health_profile` 是当前档案，`health_record` 是每次测量快照；
  新增历史记录**不自动**同步档案，业务需要时由 service 显式更新。
- **知识库文档版本与索引切换**：文档 `version` 与切片 `document_version` 一起递增；索引切换用
  `SELECT ... FOR UPDATE` + `uk_knowledge_index_active_scope` 双重保障，详见第 5 节。
- **运动配置一人一份**：`sport_user_config.user_id` 唯一；PUT 为整体替换/upsert，更新白名单不包含
  `id`、`user_id`、`created_at`。`sport_recommendation` 允许一人多条历史，保存生成时的配置快照；
  `config_id` 只用于溯源，配置被删除时置 NULL，不级联删除建议历史。

## 5. 知识库三表（第六阶段 Step 1）

本阶段只落地数据模型与 Repository，不包含 RAG 检索、Embedding、Agent。表定义见
[000005_knowledge_base.up.sql](../backend/migrations/000005_knowledge_base.up.sql)，实体见
[knowledge_document.go](../backend/internal/model/entity/knowledge_document.go)、
[knowledge_chunk.go](../backend/internal/model/entity/knowledge_chunk.go)、
[knowledge_index_version.go](../backend/internal/model/entity/knowledge_index_version.go)，
持久化入口是 [knowledge_repo.go](../backend/internal/repository/knowledge_repo.go)。

### 5.1 表职责

| 表 | 职责 | 不存什么 |
| --- | --- | --- |
| `knowledge_document` | 文档元数据：业务键、标题、分类、来源（来源名/URL/发布者/发布时间）、许可、语言、内容哈希、内容版本、发布状态、审核状态、可见性与归属、切片计数 | 正文、向量 |
| `knowledge_chunk` | 某文档某版本的切片原始文本与定位信息（`chunk_index`、`heading_path`、`page_no`、`metadata`、token 数、内容哈希、切片状态） | 向量、模型名 |
| `knowledge_index_version` | 一次索引构建的产物元数据：scope、embedding 模型/维度、切片数、FAISS/BM25 相对路径、配置快照、校验和、状态、构建时间 | 向量本体、逐条切片成员 |

关键字段语义：

- `knowledge_document.doc_key`：来源侧稳定业务键（如 `who-2024-hypertension`），**不是全局唯一**，
  只在同一可见性命名空间内唯一；`version` 是内容版本，更新正文时 +1 并写入新版本切片，旧版本切片保留。
- `knowledge_document.visibility` + `owner_user_id`：`public` 必须 `owner_user_id IS NULL`；
  `private` 必须非 NULL。`review_status=approved` 且 `status=active` 的公共文档才允许进公共索引；
  `reviewed_by` / `reviewed_at` 记录审核人与时间，审核权限由后续 Service 控制。
- `knowledge_chunk.document_version`：切片所属内容版本，必须等于写入时的 `knowledge_document.version`；
  `(document_id, document_version, chunk_index)` 唯一，保证同版本内切片序号不重复、不同版本互不覆盖。
- `knowledge_chunk.status`：`active` / `disabled`。文档软删或内容下线时置 `disabled`，
  检索回表看到 disabled 即丢弃命中，无需重建索引也能立即失效。
- `knowledge_index_version.scope`：`public`（公共索引，owner 为 NULL）或 `user`（用户私有索引，owner 非空）。
  `status`：`building` → `active` → `retired`，构建失败为 `failed`；`built_at` 是切换成功时间。

### 5.2 隔离约束（数据库 + Repository 双层）

| 约束 | 实现 |
| --- | --- |
| public 文档 owner 必须 NULL，private 必须非 NULL | Repository `validateVisibilityOwner` 先拒绝；数据库 `ck_knowledge_document_owner_visibility` 兜底（绕过 Repository 直写得到 3819） |
| `doc_key` 命名空间唯一 | 生成列 `owner_scope = IFNULL(owner_user_id, 0) STORED` + `uk_knowledge_document_key_owner(doc_key, owner_scope)`：公共命名空间为 0，每个用户各自一个命名空间 |
| 公共查询不得读私有 | `scopeDocuments` 对 public 永远附加 `visibility='public' AND owner_user_id IS NULL`；`GetDocumentByKey` / `ListDocuments` 复用该口径 |
| 私有查询必须显式 owner | `validateVisibilityOwner` 对 private 强制 `ownerUserID != nil`，否则返回 `ErrKnowledgeOwnerMismatch` |
| 索引 scope 与 owner 一致 | `validateScopeOwner` + `ck_knowledge_index_scope_owner` |
| 同一 scope 只允许一个 active | 生成列 `active_owner_scope = IF(status='active', IFNULL(owner_user_id,0), NULL) STORED` + `uk_knowledge_index_active_scope(scope, active_owner_scope)`（NULL 不参与唯一，故 building/retired/failed 可并存） |

Repository **不做业务权限判断**：它只保证「public 读不到 private、private 必须指定 owner」，
至于「哪个用户能看哪个私有文档」由后续 Service 决定。

### 5.3 版本一致性与索引切换

1. **文档版本 ↔ 切片版本**：写新内容时先把 `knowledge_document.version` +1，再用同一
   `document_version` 批量写切片；旧版本切片原样保留。`GetChunksByDocumentVersion(documentID, version)`
   可读取任意历史版本，索引切换期间旧 active 索引仍能回表读到旧文本。
2. **active 索引使用了哪些切片**：构建时用 `ListCurrentChunksByScope(scope, owner)` 取
   `chunk.status=active AND chunk.document_version=document.version`（公共还要
   `visibility=public/owner IS NULL/status=active/review_status=approved`）的切片集合；
   索引版本只记录 `chunk_count` 与 `checksum` 作为该集合的摘要，不逐条保存成员。
3. **FAISS 向量 ID ↔ chunk ID**：FAISS 用 `IndexIDMap2`，外部向量 ID 直接写 `knowledge_chunk.id`，
   `id_map.json` 随索引产物保存；检索命中后 `GetChunk(id)` 回表，再校验 `chunk.status=active`、
   文档未软删、`chunk.document_version=document.version`，不满足即丢弃。这样无需额外映射表，
   且 MySQL 自增 ID 稳定、可直接作为 `int64` 写入 FAISS。
4. **删除文档**：只允许软删。`SoftDeleteDocument` 在**同一事务**内软删文档并把该文档全部切片置
   `disabled`，已激活索引中的向量立即退出检索口径；`knowledge_chunk.document_id` 的
   `ON DELETE RESTRICT` 外键禁止物理删除，避免 active 索引引用悬空切片。
5. **重建失败**：构建中的版本保持 `building`，失败时 `FailIndexVersion` 置 `failed`（幂等，
   不改写 active/retired）；旧 active 索引继续服务。
6. **切换并发安全**：`ActivateIndexVersion` 在事务内
   `SELECT ... FOR UPDATE` 锁目标版本 → 校验仍为 building 且产物就绪 → 行锁同 scope 其它 active →
   先置 retired 再置目标 active（避免唯一键瞬时冲突）→ 任一步失败整体回滚，旧 active 保留。
   行锁把同 scope 并发切换串行化；`uk_knowledge_index_active_scope` 是最后一道兜底
   （绕过 Repository 直接写入第二个 active 会得到 1062）。
7. **产物路径**：`faiss_path` / `bm25_path` 只接受应用内部相对路径（如 `kb/faiss/v3.faiss`）；
   Repository 拒绝绝对路径、盘符、反斜杠与 `..` 逃逸，用户无法指定任意文件路径。

### 5.4 为什么本阶段不建「索引 ↔ 切片」映射表

需求可由「scope + 当前版本切片口径 + checksum」表达：构建时口径唯一确定成员集合，checksum 固化内容；
单机单进程、毕业设计规模下不需要按索引版本逐条审计成员。新增映射表
（`knowledge_index_chunk(index_version_id, chunk_id)`）的成本是每版本 O(chunks) 行写入、
重建频繁时写放大，以及额外的清理与一致性维护。若后续需要精确成员审计、增量构建或按版本回溯，
再以新 migration 增加该表并在 `checksum` 之外记录成员明细；本阶段不擅自扩大设计范围。
## 6. 测试

测试使用**独立测试库**，库名必须以 `_test` 结尾；测试会按 migration 文件名顺序执行全部
`*.up.sql`，删除并重建 19 张应用表，**绝不能**把 `AIH_TEST_MYSQL_DSN` 指向开发库
（`ai_health_test` 可能留有第五阶段浏览器联调演示数据，本地验证建议另建一次性库）。

```bash
# Linux / macOS
export AIH_TEST_MYSQL_DSN='root:your_password@tcp(127.0.0.1:3306)/ai_health_test?charset=utf8mb4&parseTime=True&loc=UTC'
# Windows PowerShell
# $env:AIH_TEST_MYSQL_DSN='root:your_password@tcp(127.0.0.1:3306)/ai_health_test?charset=utf8mb4&parseTime=True&loc=UTC'

cd backend
go test ./internal/model/entity -count=1 -v
```

| 验收点 | 测试 |
| --- | --- |
| 19 表字段/索引/外键/CHECK 与 migration 一致 | `TestGORMEntitySchemaMatchesMigration`（离线，合并解析全部 `*.up.sql`） |
| 数据库恰好 19 张应用表、无额外中间表 | `TestDatabaseHasOnlyModelTables` |
| 运动迁移 down 后重新 up | `TestSportMigrationDownAndUp` |
| 知识库迁移 down 后重新 up（表/唯一索引/生成列/CHECK 恢复） | `TestKnowledgeMigrationDownAndUp` |
| 知识库文档 CRUD 与 doc_key 命名空间唯一 | `TestKnowledgeDocumentCRUDAndNamespaceIsolation` |
| 切片版本关联、public/private 索引口径 | `TestKnowledgeChunkVersioningAndScopeQuery` |
| 索引版本状态机、切换与并发 active 唯一 | `TestKnowledgeIndexVersionLifecycleAndConcurrency` |
| 索引产物路径拒绝与数据库 CHECK/RESTRICT 兜底 | `TestKnowledgeIndexArtifactPathAndDatabaseGuards` |
| FAISS 外部 ID = chunk.id 回表 | `TestKnowledgeChunkIDIsRetrievalKey` |
| DECIMAL 全部使用 decimal.Decimal | `TestDecimalFieldsUseDecimalType` |
| 软删除只用于两张表 | `TestSoftDeleteOnlyOnDesignedTables` |
| Model 增查 | `TestModelCreateAndQuery` |
| User-Role 多对多 | `TestUserRoleManyToMany` |
| Role-Menu 多对多 | `TestRoleMenuManyToMany` |
| 用户软删除 | `TestUserSoftDelete` |
| HealthProfile 一对一 | `TestHealthProfileOneToOne` |
| HealthRecord 一对多 | `TestHealthRecordOneToMany` |
| DECIMAL 精度 | `TestDecimalPrecision` |
| NULL 读写 | `TestNullableFields` |
| AIConversation-AIMessage | `TestAIConversationMessages` |
| 外键约束 | `TestForeignKeyConstraints` |
| 多对多增查删 | `TestManyToManyAssociationLifecycle` |
| 注册事务回滚 | `TestCreateWithRoleTransaction` |
| AI 消息并发序号 | `TestAppendMessageSequenceConcurrent` |
| DSN UTC/超时归一化 | `TestNormalizeDSNForcesUTCAndTimeout` |

> `schema_consistency_test.go` 按文件名顺序合并解析 migrations 中的 `CREATE TABLE`，逐表比较列顺序、类型、
> 非空、默认值、自增、索引（唯一性与排序）、外键名与级联动作；改表后该测试会先失败，提醒同步模型与 migration。
> `testdb_test.go` 同样按 `000001 → 000005` 的顺序重建 schema，避免只执行基础 migration 而漏掉新表。
> `schema_consistency_test.go` 同时比较 CHECK 约束名称与表达式，新增/修改 CHECK 会直接失败。

## 7. 本地运行

```bash
# 1) 建库并执行迁移（二选一）
#    A. 项目 compose（会启动 MySQL/Redis 并执行 migrate）
docker compose -f deploy/docker-compose.yml up -d mysql redis migrate

#    B. 已有 MySQL：先建库，再用 migrate CLI
mysql -uroot -p -e 'CREATE DATABASE IF NOT EXISTS ai_health CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;'
migrate -path backend/migrations -database 'mysql://root:your_password@tcp(127.0.0.1:3306)/ai_health?multiStatements=true' up

# 2) 注入敏感配置（configs/config.yaml 中的 dsn/secret 默认为空）
export AIH_MYSQL_DSN='root:your_password@tcp(127.0.0.1:3306)/ai_health?charset=utf8mb4&parseTime=True&loc=UTC'
export AIH_JWT_SECRET='please-change-me-to-at-least-32-bytes'
# 可选：AI 默认 mock，无需密钥；接真实模型见 README

# 3) 启动
cd backend && go run ./cmd/api
```
