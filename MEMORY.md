# 项目记忆：ai_health

> 供后续会话快速恢复上下文。只记录稳定事实、关键决策、验证方式与踩坑；真实密码、临时状态不写。
> 最后更新：2026-11-22

## 1. 项目基线

- 工作目录：D:\GoLand_workspace\Projects\ai_health
- Go module：ai_health（backend/go.mod，Go 1.27.4）
- 分层：router → handler → service → repository → MySQL
- entity 只做表映射，禁止 import dto；出入参走 internal/dto
- schema 唯一来源：backend/migrations（生产禁止 AutoMigrate）
- 远程：origin https://github.com/SHX-punk2077/ai_health.git，分支 main
- 约定：每完成一个重要模块提交并推送

18 张表：

sys_user、sys_oauth_identity、sys_role、sys_menu、sys_user_role、sys_role_menu、
health_profile、health_record、sport_type、sport_info、sport_disease_detail、
ai_conversation、ai_message、sport_user_config、sport_recommendation、
knowledge_document、knowledge_chunk、knowledge_index_version

## 2. 数据模型层（已完成）

- 18 个 entity 均在 backend/internal/model/entity/，每表手写 TableName()，每列显式 column/type。
- 类型映射：BIGINT UNSIGNED→uint64；INT UNSIGNED→uint32；SMALLINT UNSIGNED→uint16；
  TINYINT UNSIGNED→uint8；TINYINT(1) 真布尔→bool；DECIMAL→*decimal.Decimal（禁止 float）；
  DATETIME(3)→time.Time；DATE→*time.Time；TEXT/MEDIUMTEXT→string；可空列→指针；
  JSON→json.RawMessage（建议快照）或 []uint64（serializer:json，运动偏好）。
- created_at/updated_at：type:datetime(3);not null;autoCreateTime:milli/autoUpdateTime:milli。
- 软删除仅 sys_user、ai_conversation、knowledge_document 使用 gorm.DeletedAt；其他表没有 deleted_at。
- 索引名、唯一索引、外键名与 ON DELETE/UPDATE 全部照抄 migration；关联字段新增一律 json:"-"。

关联：

- User 1-N OAuthIdentity / HealthRecord / AIConversation
- User 1-1 HealthProfile；HealthProfile 1-N HealthRecord（按 user_id 关联，不引入 profile_id）
- User N-N Role，Role N-N Menu，Menu 自关联 Children
- SportType 1-N SportInfo / SportDiseaseDetail
- User 1-1 SportUserConfig（user_id 唯一）；User 1-N SportRecommendation；SportUserConfig 1-N SportRecommendation（config_id 删除时 SET NULL）
- AIConversation 1-N AIMessage

RBAC 关联表：

- 四组 many2many：SysUser.Roles、SysRole.Users、SysRole.Menus、SysMenu.Roles
- 通过 backend/internal/model/entity/joins.go 的 SetupJoinTables 注册
- join 表实体独立：SysUserRole、SysRoleMenu，均带 belongs-to
- 多对多标签使用 constraint:-，禁止 GORM 自建中间表

连接与事务：

- backend/internal/bootstrap/db.go：GORM MySQL Driver、UTC NowFunc、连接池、Ping、CloseDB
- DSN 由 AIH_MYSQL_DSN 注入；normalizeDSN 强制 parseTime、UTC、timeout、time_zone='+00:00'
- 启动不执行 AutoMigrate
- 注册建用户 + 绑默认角色在 CreateWithRole 同一事务
- AI 消息 AppendMessage 用会话行锁 + MAX(sequence_no)+1 保证会话内唯一

## 3. 关键步骤（2026-11-21）

1. 审查 backend/migrations/000001_init.up.sql（283 行、13 表、索引/外键/注释），未改 DDL。
2. 制定类型映射表与关联图，确认 GORM v1.25.12 的标签解析行为。
3. 重写 13 个 entity，补齐 belongs-to / has-one / has-many / many2many。
4. 新增 joins.go，用 SetupJoinTables 注册 4 组 RBAC 关联。
5. 补齐 bootstrap 连接层、DSN 归一化、CloseDB、连接池与日志级别。
6. 修复业务侧：注册事务、AI 消息并发序号、is_hidden/is_enabled 布尔化、来源/角色常量。
7. 增加离线 schema 一致性测试：列顺序/类型/非空/默认值/主键/自增/索引/外键逐表比对，13/13 PASS。
8. 增加真实 MySQL 集成测试：CRUD、软删/级联、一对一/一对多、DECIMAL 精度、NULL、
   多对多生命周期、外键 1452/1451、并发序号、注册事务。
9. 增加契约测试：DECIMAL 全部 decimal.Decimal、软删仅两张表、测试库恰好 13 张表无额外中间表。
10. 更新 README、docs/database.md、docs/database-review.md；gofmt/vet/test 全通过并推送。

## 4. 验证方式

本地依赖：MySQL 8 root @127.0.0.1:3306（密码只写在本机 backend/.tmp/local-credentials.md，该目录已被 .gitignore 忽略）；Redis 无密码 @127.0.0.1:6379。
独立测试库 ai_health_test 按 migrations 建 15 张表。开发库 ai_health_dev 仍停留在 13 张业务表：
第五阶段步骤 1 明确禁止在开发库执行 Migration，000004 尚未应用，需后续单独授权刷新。

```powershell
cd D:\GoLand_workspace\Projects\ai_health\backend
$G='C:\Users\32951\go-toolchain\go'; $env:GOROOT=$G; $env:PATH="$G\bin;"+$env:PATH
$env:AIH_TEST_MYSQL_DSN='root:<password>@tcp(127.0.0.1:3306)/ai_health_test?charset=utf8mb4&parseTime=True&loc=UTC&timeout=5s'
gofmt -l ./internal ./cmd
go build ./...
go vet ./...
go test ./... -count=1 -p 1
```

注意：测试包之间会共用 ai_health_test，必须 `-p 1` 串行执行，否则 entity 测试重建表会打断其它包的用例。

- 测试库必须独立为 ai_health_test；测试会按 000001→000004 顺序执行全部 up.sql 并重建 15 张表。
- 离线 schema 测试不需要数据库：TestGORMEntitySchemaMatchesMigration。
- 18 个顶层测试通过；entity 包约 7.6s，bootstrap/config 各约 0.8s/0.4s。
- 测试库表清单必须恰好 15 张，不能出现 GORM 自动生成的中间表。

## 5. 踩坑与决策

- GORM v1.25.12 的 *decimal.Decimal 扫描 NULL 时，如果目标字段已有非 nil 值会保留旧值；
  查询 NULL 列要用新的零值结构体。
- has-many 关系会把子表外键带回父 Model；schema 测试只比较 c.Schema.Table == parsed.Table 的本表外键。
- 关联字段不能直接出现在 API JSON；新增关联统一 json:"-"，保留 SportInfo.SportType 等既有字段。
- RBAC 必须用 SetupJoinTable 指向 sys_user_role / sys_role_menu；不要依赖 GORM 默认命名。
- health_record 没有 profile_id，按 user_id 与 health_profile 关联；HealthProfile.Records 用
  foreignKey:UserID;references:UserID;constraint:-，避免生成错误外键。
- 本地开发库凭据只记录在 gitignore 内的 backend/.tmp/local-credentials.md；MEMORY.md / docs / configs 一律用
  `<password>` 占位，真实值通过 AIH_MYSQL_DSN 注入，禁止进入任何会提交到远端的文件。
- 本机 Go 工具链若出现 Temp 写入失败，检查工具链目录的完整性级别；当前用 Medium IL 的
  Go 1.27.4 工具链构建，D:\go 原目录保留未动。
- 已确认 AutoMigrate 实际调用为 0，只有注释；生产 schema 只由 migration 演进。
- GORM 的 `default:1` 字段（sys_role.status、sys_menu.is_enabled、sys_user.status）在 Create 时会把零值回填成默认值。
  创建禁用角色 / 禁用菜单 / 禁用用户必须在 Create **之前**记录意图，再在事务内显式 UPDATE 回 0/false；
  不要在 Create 之后判断结构体字段，字段已被 GORM 改写。

## 6. 提交记录

- f10b567 feat(model): 完成 13 张表的 GORM 模型与一致性测试
- ac94d53 test(model): 补充 DECIMAL、软删与表集合契约测试
- defb821 feat(auth): implement authentication and user access control

## 7. RBAC（2026-11-21 已完成）

路由（统一 /api/v1，全部走 JWT）：

- /roles：GET role:list、GET /:id role:list、POST role:create、PUT /:id role:update、
  DELETE /:id role:delete、GET /:id/menus role:list、PUT /:id/menus role:assign。
- /menus：GET /tree menu:list、GET /my 仅登录、GET "" menu:list、GET /:id menu:list、
  POST menu:create、PUT /:id menu:update、DELETE /:id menu:delete。
- /users：GET /:id/roles user:list、PUT /:id/roles role:assign；其余管理接口见 docs/api.md。
- 运动模块路径统一为 /api/v1/sport/*（原 /api/v1/sports/* 已移除，旧路径 404）。

实现要点：

- service/role_service.go：角色 CRUD、角色菜单授权；roleCode 正则 `^[a-z][a-z0-9_]{2,49}$`；
  super_admin 不能重复创建 / 禁用 / 删除；user 内置角色不可删除；角色被活跃用户引用时拒绝删除，
  只剩软删用户时先清理其 sys_user_role 历史绑定再删除角色。
- service/menu_service.go：菜单 CRUD、树组装、父级与环校验；按钮必须有 permission；
  禁用父级级联禁用后代（父级禁用时子级不能单独启用）；删除有子节点的菜单拒绝；
  菜单变更后按 menu→role→user 失效权限缓存，级联禁用时覆盖根与全部后代关联的角色。
- service/user_service.go：管理端用户 CRUD / 启停 / 重置密码 / 角色分配；资料接口忽略 roleIds/status；
  只有 super_admin 能授予或撤销 super_admin；禁止删除/禁用自己；保留至少一个启用 super_admin。
- middleware/auth.go：JWTAuth 写 CtxUID/CtxRoles/CtxPerms；RequirePerm 服务端校验，
  super_admin 的 `*` 通配符放行；Redis 白名单不可用时当前降级为只验签名（已知风险）。
- repository：RoleRepo 增加 Search/ExistsCode/ListByIDs/CountUsers/UserIDs/DeleteUnused/
  CreateWithMenus/UpdateWithMenus；MenuRepo 增加 ExistsName/CountChildren/CountByIDs/RoleIDs/
  SetEnabled/UpdateWithDescendants；UserRepo 增加 RoleIDs/CreateWithRoles/CodesByUsers 批量角色。
- migrations/000003_rbac_permissions.up.sql：补 6 个按钮权限
  role:create/update/delete、menu:create/update/delete（id 18–23），授权 super_admin 与 admin；
  down 成对删除。未改表结构。

测试：

- backend/internal/service/rbac_service_test.go：角色列表/筛选/删除保护、角色创建与禁用、
  菜单树/父级/环/级联禁用、我的菜单过滤按钮、授权缓存失效、禁用菜单不计权限、
  用户角色分配保护、管理端用户 CRUD、事务回滚。
- backend/internal/router/authz_test.go：真实 JWT + RBAC 中间件，覆盖 401/403、管理员权限、
  super_admin `*`、禁用角色/菜单、/sport 新路径 200 与旧路径 404。
- 全量 `go test ./... -count=1 -p 1` 全绿；gofmt 无输出、go vet 通过。

## 8. 测试环境安全约定

- Redis 自动化测试固定使用 **DB 15** 并 FlushDB。DB 15 必须专用于测试，
  不得与其他程序 / 开发会话共用；生产与开发不得使用 DB 15。
- 测试库必须使用 `ai_health_test`，DSN 的库名必须以 `_test` 结尾，测试会 TRUNCATE 15 张表。
- 测试包共用同一 MySQL / Redis，必须 `-p 1` 串行执行。

文档入口：

- README.md
- docs/database.md：字段映射、ER 图、关联、连接/事务、测试矩阵
- docs/database-review.md：SQL 审查发现（P1/P2），未修改 DDL

## 9. 健康模块（2026-11-21 已完成）

路由（全部仅需登录，不需要 RBAC 权限位，数据按 JWT uid 隔离）：

- GET/POST/PUT /api/v1/health/profile
- GET/POST /api/v1/health/records、GET/DELETE /api/v1/health/records/:id
- GET /api/v1/health/trends；GET /api/v1/health/trend 为旧路径别名

实现要点：

- repository/health_repo.go：RecordFilter 的 EndAt 为开区间；ListRecords 走 user_id + measured_at；
  趋势在 MySQL 内 GROUP BY + AVG + COUNT，支持 day/week/month，week 从周一开始；
  11 个指标列白名单，禁止把外部 metric 直接拼 SQL；记录删除是物理删除。
- service/health_service.go：POST 档案严格创建，重复/并发由 uk_health_profile_user_id 兜底为 40003；
  PUT 为部分更新，update map 永不包含 user_id；文本/日期/DECIMAL 空串清 NULL；
  记录不要求先有档案，也不自动同步档案（档案是当前快照，记录可能补录历史，避免覆盖丢字段）；
  measuredAt 支持 RFC3339/两种无时区格式，无时区按 UTC，未来时间拒绝；source 只允许
  manual/device/import/ai；趋势默认最近 90 天，含首尾最多 366 个自然日，空数据返回 []。
- DTO：health_profile 与 health_record 的请求结构分离，档案独有字段绝不进入记录请求；
  DECIMAL 入参用字符串、响应用两位小数字符串，禁止 float64；Profile/Record 都是显式 DTO，不嵌 entity。
- 错误码：40001 测量时间在未来、40002 档案不存在、40003 档案已存在、40004 记录不存在、
  40005 日期格式、40006 指标非法、40007 粒度非法、40008 范围非法、40009 测量时间格式、40010 数值非法。
- 原有单表 CRUD 不引入事务；节点五为“锁记录→合并另一侧血压→校验→更新”增加了事务 + `SELECT ... FOR UPDATE`（见第 11 节）。

测试：

- backend/internal/service/health_service_test.go：档案 CRUD/并发唯一/隔离、记录 CRUD/分页/
  时间范围/指标过滤/NULL/DECIMAL/越权、measuredAt 校验、趋势 day/week/month/limit/空集合/范围边界。
- backend/internal/router/health_http_test.go：真实 JWT + Gin 全链路，覆盖 401/40002/40003/40004/
  40005/40006、userId 被忽略、pageSize 收敛、跨用户隔离、趋势空集合、坏 JSON/坏令牌。
- 全量 go test ./... -count=1 -p 1 通过；gofmt 无输出、go vet 通过。

## 10. 第四阶段增量优化（2026-11-21）

本次在原有健康模块上增量补齐，不新增 Migration、不修改历史 Migration / Entity / 表结构；
工作区仍未提交，未经用户确认不 commit。

新增接口（均为 JWT 当前用户，数据隔离不依赖管理员角色）：

- `PUT /api/v1/health/records/:id`：健康记录部分更新。
- `GET /api/v1/health/summary`：首页健康概览。

记录更新语义：

- `model/request/health.go` 的 `RecordUpdateReq` 使用 `pkg/optional.Optional[T]` 三态：
  字段未出现 / 显式 null 均保持原值，具体值才写入。
- DECIMAL 与文本（remark、sleepQuality、foodPreferences）传空串清 NULL；整数/枚举显式 null
  保持原值，当前没有清空整数/枚举的语义。
- `id、userId、user_id、createdAt、created_at、source` 为受保护字段，出现即 10001，不静默忽略。
- 空对象 10001；不存在或非本人记录统一 40004；更新后重查返回完整 Record。
- Repository 的 `UpdateRecord` 始终带 `id + user_id`，并二次拒绝受保护列。
- 更新在事务内先 `SELECT ... FOR UPDATE`（条件含 id + user_id），锁后重新读取并合并库中另一侧
  血压再校验；不同侧并发不会产生非法组合。没有版本号/乐观锁，同字段最后写入者生效；
  不同字段用列级更新，不会互相覆盖未提交字段。

健康指标校验与提醒：

- 规则集中在 `backend/internal/service/health_rule.go`，Handler 不写阈值。
- 工程硬范围（不是医学正常范围）：身高 30.00–250.00cm、体重 2.00–500.00kg、
  血糖 0.50–50.00mmol/L、总胆固醇 1.00–30.00mmol/L、视力 0.00–20.00、
  睡眠 0.00–24.00h、收缩压 40–300、舒张压 20–200、心率 20–300bpm、
  饮水 0–20000ml、年龄 0–150、枚举 0/1/2、sleepQuality≤30 字符、remark≤500 字符。
- 血压必须收缩压大于舒张压；记录/档案只改一侧时，用数据库已有另一侧合并后校验。
- 可疑数据允许保存，创建/更新记录响应可带 `warnings`（omitempty），查询历史不回放。
- 提醒阈值：收缩压≥140 或舒张压≥90/偏低、血糖>7.00 或<3.90、心率>100 或<60、
  睡眠>10 或<4、体重与 measured_at 顺序前一条有效体重比（≤7 天且≥2kg 或≥5%）。
- 血糖文案明确当前没有空腹/餐后场景，不输出确定性医学判断；所有提醒均声明不构成诊断。

健康汇总：

- 每指标独立取 `measured_at DESC, id DESC` 的最新“非 NULL 且在工程范围内”值；0、负数等历史
  脏值跳过，继续向更早记录找。最新记录缺某指标也会继续向更早记录找。
- 最新测量值只来自 health_record；无数据返回 null，不补 0。
- `lastMeasuredAt` 是最近一条记录的 measured_at；`measuredAt` / `sources` 只标记记录来源指标。
- BMI 优先记录身高/体重，缺失一侧才用档案补缺；档案值也必须落在工程范围且 >0，
  两侧都有效且 >0 才计算；`bmiSource` 为 record / record+profile / profile。
- Repository 用 1 次 UNION ALL 多指标查询 + 档案查询 + 最近测量时间查询，不逐指标发 SQL。

演示数据：

- `backend/cmd/seed` + `backend/internal/seed`，默认 dry-run，必须 `-yes` 才写库；
  DSN 只读 `AIH_SEED_MYSQL_DSN`，库名必须以 `_dev` / `_demo` 结尾，拒绝 `test`、`prod`；
  主机只允许 localhost/127.0.0.1/::1 或本机 Unix socket，拒绝远程主机、Docker 服务名和 0.0.0.0。
- `Apply` 内部再次校验 dialector 为 MySQL、DSN 规则，并要求 `SELECT DATABASE()` 等于 DSN 库名；
  不能只靠 `Run` 前置检查绕过。`_test` 只允许测试内部 `apply(..., allowTest=true)`。
- 演示用户所有权标记是 Seed 独占的 `demo_seed` 角色：禁用、无菜单、无权限；用户必须恰好只有该角色。
  同名普通用户（user 角色）或带 admin 等额外角色一律拒绝且不修改任何内容；旧版只绑 user 的演示用户
  需要人工清理后重建，不能靠用户名直接接管。
- 只 upsert `demo_user_a/b/c` 三个用户；事务内只清理/重建这三人的 profile 和 record，不 TRUNCATE。
- 相同 `-anchor` + `-random-seed` 生成相同逻辑数据（档案内容/记录数/时间/值/来源）；
  用户 created_at、自增 ID 不保证逐字节相同。A 92 条、B 11 条、C 24 条，合计 127 条。
- 演示密码只在 `docs/seed.md` 说明，仅限本地开发；不要把演示数据写入测试库或生产库。

隐私加固：

- `bootstrap.NewDB` 使用 `newDBLogger`，设置 GORM `ParameterizedQueries: true`；
  应用日志 SQL 只输出占位符，不展开健康数值（测试：`bootstrap/db_log_test.go`）。
- 访问日志仍只记 requestId/method/path/status/cost/ip/uid；新增
  `middleware/logger_test.go` 断言健康请求体、query、备注、token 不进入日志。
- `response.Fail` 只输出 code/message/requestId；错误 Detail 不入响应。
- 管理员没有健康数据旁路；健康模块不使用 Redis；AI 仍是 stub，未读取健康数据。
- 风险与原则见 `docs/health-privacy.md`：当前没有字段级加密、软删除、完整审计或备份保留策略；
  后续 AI 必须通过受控上下文组装层按最小必要读取，禁止把完整档案/全部记录直接传给第三方模型。

测试与文档：

- 新增 `pkg/optional`、记录更新、规则校验、汇总、seed、参数化日志、访问日志测试；
  原有健康模块测试继续通过。
- 节点五新增：记录更新并发/血压原子性/补录排序、Repository 事务回滚与锁归属、
  汇总脏值回退、Seed Apply 集成测试与 Host/实际库校验、10004/DB 错误不泄露。
- 文档：`docs/api.md` 已补 PUT/summary、错误码、warnings、工程范围、事务+行锁的并发语义、
  汇总对历史脏值的过滤；`docs/seed.md` 重写 demo_seed 所有权、Host 白名单、实际库校验；
  `docs/health-privacy.md` 新增；README 与 docs/README 增加入口。
- 全量 `gofmt -l ./internal ./cmd` 无输出、`go vet ./...` 通过、
  `go test ./... -count=1 -p 1` 全绿（测试库 ai_health_test，Redis DB15）。
- 本机 Go 工具链若再次出现写临时目录 Access denied，可使用 gitignored 的
  `.tmp/go-copy/go.exe` / `gofmt.exe` 并设置 `GOROOT` 与原工具链一致、`GOCACHE` 指向 `.tmp/gocache`。

## 11. 节点五修复（2026-11-21）

针对节点四只读审查提出的 P1/P2 做增量修复；没有新增 Migration，没有修改 Entity 或历史 Migration，
表结构不变，工作区仍未 commit。

P1-1 血压跨字段校验竞态：

- `repository/health_repo.go` 新增 `Transaction(ctx, fn)`、`LockRecord(ctx, uid, id)`、
  `LockProfile(ctx, uid)`；锁使用 `clause.Locking{Strength: "UPDATE"}`，
  记录锁条件同时包含 `id` 和 `user_id`，档案锁条件包含 `user_id`。
- `service/health_service.go` 的 `UpdateRecord` / `UpdateProfile` 把“锁定→重新读取→
  合并另一侧血压→校验→白名单更新→重查”全部放进同一事务；失败回滚，不留下半更新。
- 解析请求仍发生在锁后，保证跨用户更新先返回 40004，而不是先暴露参数错误。
- 测试：`health_record_update_test.go` 的并发不同值、血压原子性、补录排序；
  `repository/health_tx_test.go` 验证事务回滚与锁归属。
- 同字段仍无版本号/乐观锁，最后写入者生效。

P1-2 Seed 演示用户识别：

- 所有权标记改为 Seed 独占的 `demo_seed` 角色：创建时显式写 `status=0`，无菜单、无权限；
  已存在角色必须保持禁用、名称/描述匹配且无菜单，否则拒绝。
- 新用户只绑 `demo_seed`，不再绑 `user`；已存在用户必须恰好只有这一个角色。
  同名普通用户或带 admin 等额外角色直接拒绝，拒绝发生在修改密码/昵称/状态/健康数据之前。
- 旧版只绑 `user` 的演示用户会被视为非演示用户，需要人工清理后重建。
- 该方案不需要新增 `is_demo` 字段或 Migration。

P1-3 Seed Apply 集成测试：

- 新增 `backend/internal/seed/seed_db_test.go`，在 `ai_health_test` 上验证首次创建、
  二次幂等、普通用户完全不变、同名普通用户拒绝、演示用户带额外角色拒绝、
  中途数据库错误整体回滚、公开 Apply 拒绝测试库。

P2-1 汇总脏值：

- `repository.LatestMetrics` 增加 `MetricRange`；每个指标 SQL 在 `IS NOT NULL` 后
  加工程范围过滤，0/负数等历史脏值不会成为最新值。
- 档案补缺身高/体重也校验工程范围；BMI 必须身高、体重均在范围内且 >0 才计算。
- 测试覆盖最新 0/负数回退历史、档案补缺、最新缺体重回退更早体重、全无效返回 null。

P2-2 Seed 主机/实际库校验：

- 只允许 localhost/127.0.0.1/::1 或本机 Unix socket；拒绝远程主机、Docker 服务名、
  `host.docker.internal`、0.0.0.0 和公网地址。
- `Apply` 内部重新检查 MySQL dialector、DSN 规则和 `SELECT DATABASE()`；
  公开入口拒绝 `_test`，测试内部通过 `apply(..., true)` 使用测试库。
- 文档已同步，不再声称只检查“库名或 DSN”。

P2-3 演示年龄/生日：

- `seed/data.go` 用 `birthDateForAge(anchor, age)` 生成 A（34 岁）、B（42 岁）的生日，
  消除固定生日与年龄矛盾；新增一致性测试。

P2-4 测试缺口：

- 同时更新收缩/舒张压成功、不同值并发最后写入者、最新缺体重回退历史、历史补录排序与 warning；
- `response.Fail` 和 HTTP 10004 均验证不泄露 SQL、表名、地址、数据库内部错误；
- Seed 事务回滚集成测试。

P2-5 并发文档：

- `docs/api.md` 明确“事务 + SELECT ... FOR UPDATE、锁后合并校验、失败回滚”，
  不再写“并发请求可能基于旧值判断、调用方需接受竞态”；同字段仍最后写入者生效，无乐观锁。

验证：`gofmt -l ./internal ./cmd` 无输出、`go vet ./...` 通过、
`go test ./... -count=1 -p 1` 全绿（测试库 `ai_health_test`，Redis DB15）。

## 12. 第五阶段步骤 1：运动配置与公共字典（2026-11-22）

新增表（Migration 000004，未改 000001–000003）：

- `sport_user_config`：`user_id` 唯一（`uk_sport_user_config_user`）、goal、experience、
  weekly_target(1–7)、session_minutes(10–120)、preferred_type_ids JSON、limitations、created_at/updated_at；
  FK `fk_sport_user_config_user` CASCADE。
- `sport_recommendation`：user_id、config_id（SET NULL）、配置快照、risk_level（0 unknown/1 low/2 medium/3 high）、
  seek_medical_attention、summary、plan JSON NOT NULL、warnings/symptom_flags/health_snapshot JSON NULL、
  rule_version、generated_at、created_at；索引 `(user_id, generated_at DESC, id DESC)` 与 `config_id`。
  建议历史一人多条；本批只建表，不实现生成算法。

接口与语义：

- `GET /api/v1/sport/config`：只按 JWT uid 查询；未配置返回 `code=0, data=null`。
- `PUT /api/v1/sport/config`：整体替换/upsert，同一用户始终一行；必填 goal/experience/weeklyTarget/sessionMinutes；
  preferredTypeIds 最多 5 个、去重、必须启用，否则 50003；limitations 空白写 NULL。
  出现 `id`/`userId`/`user_id`/`createdAt`/`created_at`/`updatedAt`/`updated_at` 任意一个即 10001。
  Handler 只绑定/取 uid/调 Service；Repository 更新的白名单不含 user_id、created_at。
- 公共字典只读：`GET /types`（启用项，Redis 缓存 1h）、`GET /infos`（启用项，typeCode 分页）、
  `GET /diseases`（diseaseName/typeCode/riskLevel 分页）。管理端 POST/PUT 仍 10003。
- 配置不进 Redis；未实现运动建议生成、recommendations 接口、AI/RAG。

测试基础设施：

- schema 测试合并解析 migrations 全部 `*.up.sql`，期望 15 表；testdb 按文件顺序重建 15 表。
- service/repository/router/seed 的清库清单均加入两张新表。
- 新增 service 配置与字典测试、HTTP 配置/隔离/保护字段/字典测试、000004 down→up 测试。
- 回归：`gofmt -l ./internal ./cmd` 无输出、`go vet ./...` 通过、
  `go test ./... -count=1 -p 1` 全绿（`ai_health_test`，Redis DB15）。

开发库说明：本批禁止在 `ai_health_dev` 执行 Migration/Seed，000004 尚未应用；需要单独授权刷新。

## 13. 第五阶段步骤 2：健康数据读取与风险评估框架（2026-11-22）

新增文件（未改表结构、未改历史 Migration）：

- `backend/internal/service/sport_risk.go`：`SportRiskService`（`sportRepo` + `healthRepo`），
  `Analyze(ctx, uid, SportRiskInput)` 只使用 JWT 用户 ID。
- `backend/internal/service/sport_risk_service_test.go`：12 个分析场景 + uid=0。

数据读取：

- 复用 `HealthRepo.GetProfile` / `LatestMeasuredAt` / `ListRecords`，不复制健康工程范围校验；
  指标集合与范围直接复用 `summaryMetricNames` / `summaryMetricRanges` / `metricWithinRange` / `healthMetricMeta`。
- 分析窗口 90 天（与趋势默认窗口一致），窗口内记录上限 500；超过 90 天未测量视为过期，
  不作为“当前值”。
- 每个指标独立取 measured_at DESC, id DESC 的第一条非 NULL 且在工程范围内的值；
  最新无效值会回退到更早的有效值；档案身高/体重只在记录缺失时补缺并标记 source=profile。
- 快照只保存实际使用的指标（metric/name/value/unit/measuredAt/source）与 BMI，
  不保存完整档案、完整记录或病史。

数据质量：

- 编码：config_missing / profile_missing / record_missing / metric_expired /
  metric_out_of_range / no_usable_metric / body_metric_incomplete / recent_metric_missing / symptom_unknown。
- Status：unknown 分级 → insufficient；有 issue → partial；否则 ok。

风险框架（ruleVersion=sport-risk-v1）：

- high：用户明确报告高风险症状（chest_pain/chest_tightness/dyspnea/syncope/severe_dizziness/palpitation
  及中文别名），seekMedicalAttention=true；优先级最高。
- unknown：未识别症状、无配置、无任何可用指标、身高体重不全、无记录来源指标。
- low：仅表示未命中已配置规则，不代表健康正常或适合运动。
- medium 已定义但本批没有规则产生；未写入任何医学数值阈值，BMI 只展示不参与分级。
- warnings：symptom_high_risk(critical) / limitation_recorded / data_insufficient /
  not_medical_advice（始终追加）。不输出健康数值到日志。

本批不写 sport_recommendation、不新增 HTTP 接口、不改 app.go 接线（留步骤 3）。

验证：`gofmt -l ./internal ./cmd` 无输出、`go vet ./...` 通过、
`go test ./... -count=1 -p 1` 全绿（`ai_health_test`，Redis DB15）。

## 14. 第五阶段步骤 3：运动建议生成、保存与历史查询（2026-11-22）

新增/修改文件（未改表结构、未改历史 Migration）：

- 新增 `service/sport_advice.go`：生成流程、计划模板、历史查询与响应组装。
- `service/sport_service.go` 增加 `risk *SportRiskService`，构造改为 `NewSportService(repo, store, risk)`。
- `service/sport_risk.go` 的 `SportAnalysis` 增加 `Config *entity.SportUserConfig`（`json:"-"`），
  供生成流程复用同一份配置快照，避免二次读取和配置漂移。
- `repository/sport_repo.go` 新增 `CreateRecommendation`、`ListRecommendations`（摘要列，
  不含 plan/health_snapshot）、`GetRecommendation`（id + user_id）；全部带 user_id 条件。
- `dto/request/sport.go`：`SportRecommendationCreateReq` 只接受 `symptomFlags`，保护字段出现即 10001；
  `SportRecommendationQuery` 复用分页。
- `dto/response/sport.go`：`SportPlanItem`、`SportRecommendationWarning`、
  `SportRecommendationMetric`、`SportRecommendationSnapshot`、`SportRecommendation`、
  `SportRecommendationSummary`；生成响应不含 `userId`。
- `handler/sport_handler.go` 增加 3 个方法；`router/v1_sport.go` 注册
  `POST/GET /recommendations`、`GET /recommendations/:id`（仅 auth，无管理员权限位）。
- `bootstrap/app.go` 装配 `NewSportRiskService(sportRepo, healthRepo)` 并注入 `SportService`。
- `errcode`：`50002 ErrSportRecommendationNotFound`、`50004 ErrSportTemplateUnavailable`。

生成语义：

- 流程固定：校验症状白名单 → `SportRiskService.Analyze` → 按风险等级决定计划 → 保存快照；
  `SportService` 不重复实现健康读取、工程范围或风险判断。
- `symptomFlags`：nil 表示未填写，保存 NULL、响应 null；显式 `[]` 表示明确无相关症状，保存 `[]`；
  白名单 6 个英文标记及 6 个中文别名；未知标记/空串/超过 10 个 → 10001，不生成不保存。
- high/medium/unknown 一律 `plan=[]`；high 附 critical 提示与 `seekMedicalAttention=true`；
  medium 只返回说明；unknown 返回数据不足原因，不得转 low。
- low 生成 1 条保守计划：偏好类型 → 目标推荐类型 → 首个启用类型；时长/频率不超过配置，
  none 最多 20 分钟/3 天，beginner 最多 30 分钟/4 天；强度最高中等；限制原文进入 precautions；
  数据质量 issues 进入 warnings；额外附 `plan_general_advice`。
- `rule_version` 为 `sport-risk-v1+sport-plan-v1`（风险评估 + 计划模板）。

保存与历史：

- 有配置时 high/medium/unknown/low 都保存，`saved=true`；保存失败返回 10004，不返回伪造成功。
- 无运动配置时不落库：表字段 NOT NULL，不能编造配置快照；返回 `saved=false`、`id=null`，
  这是当前阶段明确限制，后续如需保存需先评审表结构。
- 健康快照只含本次实际使用的 7 个指标与 BMI/来源；不存完整档案、病史、过敏史、身份信息。
- 列表只返回摘要，排序 `generated_at DESC, id DESC`，不含 plan/warnings/snapshot；
  详情必须 id + user_id，不存在或他人统一 50002；历史不可修改；个人建议不缓存。

测试：

- 新增 `service/sport_advice_service_test.go`（15 个场景：正常保存、无配置、无健康数据、high、
  low 配置约束、限制入注意事项、非法症状、nil/[] 区分、快照最小化、隔离、分页排序、详情一致、
  不存在、保存失败、uid=0）。
- 新增 `service/sport_advice_internal_test.go`：medium 空计划分支与 tinyint 往返。
- 新增 `router/sport_advice_http_test.go`：生成/列表/详情、401/20002、保护字段、非法症状、
  high/unknown、跨用户 50002、保存失败 10004 且不泄露 SQL/表名/地址。
- `router/router_test.go` 契约表加入 3 条 recommendations 路由。

验证：`gofmt -l ./internal ./cmd` 无输出、`go vet ./...` 通过、
`go test ./... -count=1 -p 1` 全绿（`ai_health_test`，Redis DB15）；未操作开发库、未 Seed、未 commit。

## 15. 第五阶段步骤 4：运动管理前端页面与业务联调（2026-11-22）

新增前端模块（未改后端、表结构、Migration、Seed、演示账号）：

- `types/sport.ts`、`api/sport.ts`、`utils/sport.ts`；
- `components/sport/`：RiskBadge、RiskNotice（high 用 `role=alert` 红色就医警示）、
  SymptomPicker（未填写/明确无症状/有症状三态）、RecommendationView（未保存提示、warnings、
  仅 low 展示计划、快照来源标注、免责声明）；
- `views/sport/`：Home、Config、Advice、History、AdviceDetail、Library；
- `scripts/sport-utils.test.ts`：纯逻辑回归 10 项，Node 直接执行，未引入 Vitest/Playwright。
- 修改 `router/index.ts`（6 条 `/sport` 子路由）、`layouts/DefaultLayout.vue`（侧栏入口、
  `/sport/*` 高亮归一、移动端抽屉、刷新补拉 user）、`views/dashboard/DashboardView.vue`（入口与响应式卡片）。

页面语义：

- 首页并行读取配置/最近建议/类型；配置读取失败不伪装“未设置”，避免误覆盖。
- 配置页整体 PUT 完整 6 字段，不含保护字段；最多 5 个偏好；加载失败禁用保存；限制 500 字。
- 生成页：`unspecified` 提交 `{}`、`none` 提交 `{symptomFlags:[]}`、`present` 至少一项；
  `saved=false` 明确提示不入历史；high 只警告不成功；不本地推算风险。
- unknown/low/medium/high 仅 low 且 plan 非空展示计划；medium 目前后端无触发规则，仅前端类型覆盖。
- 详情只展示生成时快照；source=profile 标“健康档案信息”，说明档案 updatedAt 不是近期测量。

联调与验证：

- 使用隔离演示后端 `127.0.0.1:18080`，MySQL `ai_health_test`、Redis DB15；前端 `5173`；
  未连接/未写入 `ai_health_dev`。
- 浏览器 CDP 检查 23 项全 true、consoleErrors=[]；截图 12 张在 `backend/.tmp/step4-shots/`。
- 配置 UI 保存实测 weeklyTarget 3→4→3；历史构造 11 条后第 1 页 10 行、第 2 页 1 行。
- `npm run type-check`、`npm run build` 均 exit 0；纯逻辑测试 10 项 PASS。
- 报告：`backend/.tmp/phase5-step4-report.md`。

Git：main HEAD ca4f22e；24 tracked modified、19 untracked entries；`diff --stat` +1369/-71；
`git diff --check` exit 0；未 commit/reset/checkout/clean/stash。

## 16. 第六阶段 Step 1：知识库数据模型与基础设施（2026-11-22）

范围：只做三表、Entity、Repository、测试基础设施与文档；不含 RAG 检索/Embedding/LLM/Agent，
未新增任何 API（docs/api.md 无变更），未接入 bootstrap/Service。

Migration：

- `backend/migrations/000005_knowledge_base.up.sql` / `.down.sql`（down 顺序 chunk→index_version→document）。
- `knowledge_document`：doc_key、title、category、source_type/name/url、publisher、published_at、fetched_at、
  license、language、content_hash、version、status、review_status、reviewed_by/at、visibility、
  owner_user_id、生成列 owner_scope、chunk_count、created_at/updated_at/deleted_at。
- `knowledge_chunk`：document_id、document_version、chunk_index、content(MEDIUMTEXT)、content_hash、
  token_count、heading_path、page_no、metadata JSON、status、created_at/updated_at；向量不入 MySQL。
- `knowledge_index_version`：scope、owner_user_id、embedding_model/dimension、chunk_count、
  faiss_path、bm25_path、config JSON、checksum、status、生成列 active_owner_scope、built_at、时间戳。

关键约束（数据库兜底 + Repository 先校验）：

- `uk_knowledge_document_key_owner(doc_key, owner_scope)`：owner_scope=IFNULL(owner_user_id,0)，
  doc_key 只在 public/每个 owner 自己的命名空间内唯一。
- `uk_knowledge_chunk_doc_version_index(document_id, document_version, chunk_index)`：同版本序号唯一，
  不同版本互不覆盖。
- `uk_knowledge_index_active_scope(scope, active_owner_scope)`：active_owner_scope 仅 active 行非 NULL，
  同 scope 只能一个 active；building/retired/failed 可并存。
- CHECK：visibility 域、public/private 与 owner 一致、doc status 域、review_status 域、chunk status 域、
  index scope 域与 owner 一致、index status 域、embedding_dimension>0。约束名 `ck_knowledge_*`。
- 外键：doc.owner_user_id 与 index.owner_user_id 为 `RESTRICT/RESTRICT`（MySQL 不允许 CHECK 列带级联动作，
  否则 Error 3823），doc.reviewed_by 为 `SET NULL/CASCADE`，chunk.document_id 为 `RESTRICT/CASCADE`。
- 文档物理删除被 RESTRICT 禁止；软删事务内同时把该文档全部 chunk 置 disabled，立即退出检索口径。

代码：

- 实体：`knowledge_document.go`、`knowledge_chunk.go`、`knowledge_index_version.go`；
  生成列用 `gorm:"...;->"`；belongs-to 关联带 constraint 名；JSON 用 json.RawMessage + serializer:json。
- `repository/knowledge_repo.go`：CreateDocument/GetDocumentByID/GetDocumentByKey/ListDocuments/
  UpdateDocument（列白名单，doc_key 不可变）/SoftDeleteDocument、CreateChunks/GetChunksByDocumentVersion/
  GetChunk/ListCurrentChunksByScope、CreateIndexVersion/GetIndexVersion/GetActiveIndexVersion/
  ListIndexVersions/UpdateIndexVersionBuildResult/ActivateIndexVersion/FailIndexVersion。
- sentinel：ErrKnowledgeInvalidVisibility/ErrKnowledgeOwnerMismatch/ErrKnowledgeInvalidScope/
  ErrKnowledgeInvalidIndexPath/ErrKnowledgeIndexVersionNotFound/ErrKnowledgeIndexVersionNotBuildable/
  ErrKnowledgeIndexNotReady。
- `ListCurrentChunksByScope`：chunk.status=active、chunk.document_version=d.version、文档未软删；
  public 还要 visibility=public/owner IS NULL/status=active/review_status=approved；user 强制 private+owner。
- `ActivateIndexVersion`：事务内 SELECT target FOR UPDATE → building 且产物就绪 → 行锁同 scope active →
  先 retired 旧 active → 条件更新目标 active+built_at；失败回滚，旧 active 保留；唯一索引兜底 1062。
- `FailIndexVersion` 只改 building/failed，幂等，永不动 active/retired。
- 路径校验：faiss_path/bm25_path 只接受应用内部相对路径，拒绝绝对路径、盘符、反斜杠、`..` 逃逸。

版本与索引一致性方案：

- 文档 version 递增后写新版本 chunk，旧版本保留；`GetChunksByDocumentVersion` 可读历史版本。
- 索引版本只记录 chunk_count+checksum 摘要，不建“索引↔chunk”映射表；构建时口径由
  ListCurrentChunksByScope 唯一确定。理由与新增映射表成本写入 docs/database.md 第 5.4 节。
- FAISS 用 IndexIDMap2，外部向量 ID = knowledge_chunk.id；id_map.json 存外部 ID；
  命中后 GetChunk(id) 回表并校验 chunk.status/文档未删/版本一致。

测试基础设施：

- entity/testdb_test.go testTables 15→18；schema_consistency_test.go allSchemaModels 15→18，
  并新增 CHECK 解析与比较（sqlTable.checks、compareChecks、normalizeCheckExpr、checkRE）。
- model_contract_test.go 软删白名单加入 knowledge_document。
- 新增 `entity/knowledge_migration_test.go`：000005 down→三表消失→up→表/唯一索引/生成列/CHECK 恢复，
  t.Cleanup 兜底。
- 新增 `repository/knowledge_repo_test.go`：文档 CRUD 与命名空间唯一、public/private 隔离、
  版本↔chunk、active 唯一与并发切换、切换失败旧 active 保留、路径拒绝、CHECK/RESTRICT 兜底、
  chunk.id 回表。repo_test.go allTables 15→18。

验证：

- `go build ./...` 通过；`gofmt` 无残留。
- `go test ./internal/model/entity -count=1`、`go test ./internal/repository -count=1`、
  `go test ./... -p 1 -count=1` 全绿（使用一次性库 `ai_health_kb_step1_test`）。
- 踩坑：GORM `Select("a,b,c")` 单个逗号字符串会被当成一个列名（只有 updated_at 生效），
  必须传 []string；MySQL CHECK 列不能带 ON DELETE/UPDATE 级联动作（3823）。
- 数据库安全：未连接/未写入 ai_health、ai_health_dev、ai_health_test；未执行正式 Migration、未 Seed、
  未清理任何演示数据；Git 未 commit/reset/checkout/clean/stash。

## 17. 第六阶段 Step 2：RAG Sidecar 与知识导入接口（2026-11-22）

范围：`.txt/.md/.pdf` 的「解析 → 清洗 → 规则分块 → Hash → Go 内部接口持久化」；
不含 Embedding/FAISS/BM25/Rerank、爬虫、OCR、Word/Excel，不做 Step 3。验收报告 `docs/phase6-step2-report.md`。

Python Sidecar（`rag/`，venv Python 3.12.10）：

- 结构：`app/main.py`、`app/config.py`（Settings）、`app/api/routes.py`、`app/parsers/{base,text,markdown,pdf}.py`、
  `app/cleaners/cleaner.py`、`app/chunkers/chunker.py`、`app/services/pipeline.py`、`app/clients/go_client.py`、
  `app/models/{document,schemas}.py`、`app/utils/{errors,hashing}.py`、`tests/`（Step 2 时 55 用例，Step 3A 后 86 用例）。
- 接口：`GET /health`（无鉴权）、`POST /internal/v1/documents/{parse,chunk,process}`；除 health 外均校验 `X-Internal-Token`。
- 鉴权：`hmac.compare_digest`；未配置令牌直接 `AUTH_FAILED`（fail-closed），不回显、不落日志。
- 体积：`_read_upload` 只读 `limit+1` 字节即判超限，避免整包入内存；默认上限 10MB。
- 分块：按 `(heading_path, page_no)` 分组，句末标点 → 次级标点 → 硬切；700 字符 / 80 重叠；`tokenCount` 为字符数
  估算并标 `tokenCountMethod=chars-estimate`。
- Hash 分层：`rawContentHash` 排查用；`cleanContentHash`（= 文档 `documentContentHash`）才决定是否新建版本，
  改页眉页码不产生新版本。
- 错误码：AUTH_FAILED(401)/INVALID_PARAM(400)/FILE_TOO_LARGE(413)/UNSUPPORTED_FORMAT(415)/
  EMPTY_FILE|INVALID_TEXT_ENCODING|PDF_PARSE_FAILED|PDF_NO_TEXT|NO_CONTENT(422)/PERSIST_FAILED(502)/INTERNAL_ERROR(500)。

Go 侧（`backend/`）：

- `internal/router/v1_internal.go` 注册 `/internal/v1/knowledge`（`prefixInternalKnowledge`，router.go:51 调用），
  组上挂 `middleware.InternalAuth(token)` + `middleware.BodyLimit(32<<20)`；不挂 JWT、不在 `/api/v1` 下。
- `knowledge_internal_handler.go`：ImportDocument、DocumentStatus；`knowledge_import_service.go`：校验 +
  单事务 + 版本推进；DTO `internal/dto/{request,response}/knowledge_internal.go`；`config.go` 支持 `AIH_INTERNAL_TOKEN`。
- 版本语义：按 `doc_key` 定位 → 比 `content_hash` → 相同直接返回当前版本（不写切片）；不同则 version+1、
  写新版本切片、旧切片保留、`review_status` 重置 pending；失败整体回滚。
- 公共库字段由 Go 强制：`visibility=public`、`owner_user_id=NULL`、`status=draft`、`review_status=pending`。
- 令牌比较用 `crypto/subtle.ConstantTimeCompare`（先比长度，不短路泄漏长度信息）；令牌空 → 401「内部接口未配置访问令牌」。

联调（真实 HTTP + MySQL，26/26 通过）：

- 一次性库 `ai_health_rag_step2_test`（migrate 到 version=5 dirty=false）+ Go 测试库 `ai_health_rag_step2_go_test`。
- 覆盖：健康检查、无/错令牌 401、`.docx` 415、空文件 422、GBK 422、非法 doc_key/published_at 400、
  首版 v1/2 片、重复导入幂等（createdNewVersion=false 同 hash）、改动后 v2/3 片、status 字段一致、
  2598 片 → 400 切片上限、10485761 字节 → 413。
- 库内核对：`knowledge_document` version=2 chunk_count=3 review_status=pending visibility=public status=draft；
  `knowledge_chunk` 5 行（v1 2 + v2 3），token_count==字符数，同内容跨版本 hash 相同，v1 切片保留；
  `knowledge_index_version` 0 行。
- 踩坑：Go 测试 helper 强制测试库名以 `_test` 结尾（`ai_health_rag_step2_gotest` 被拒，报「测试库名必须以 _test 结尾」）。
- 门禁：pytest 55 dots exit 0、`ruff check` 通过；`gofmt -l` 无输出、`go vet ./...` exit 0、
  `go test ./... -count=1 -p 1` 全绿。

安全与边界：

- 未连接/未写入 ai_health、ai_health_dev、ai_health_test、ai_health_kb_step1_test；未 Seed；未执行 Step 3。
- 未 commit；联调脚本/临时配置/令牌只存在于 `.tmp/` 与进程环境变量，仓库与报告都不含令牌明文。
- 已知限制：无索引（index_version 0 行）、PDF 只在单测覆盖、token_count 是字符数估算、单文件单请求、无限流。
## 18. 第六阶段 Step 3A：Embedding 与 FAISS 向量索引（已完成，未提交）

- 报告：`docs/phase6-step3a-report.md`（19 节，含 12 条真实查询结果与耗时）。HEAD 从 a2658013 前进到 ef7859d，但只来自任务台账记账提交（仅改 ledger/），Step 3A 代码未 commit。
- Embedding：BAAI/bge-small-zh-v1.5（ONNX，Qdrant 版，512 维，MIT，模型 94,781,076 B，
  sha256 1294EA4B6331115A353D81F96B85E8C8D7FDCC284453D5B2FAB5B016230AAD38），CPU/onnxruntime；
  文件放 `rag/data/models/bge-small-zh-v1.5`（gitignore），代码里 `EmbeddingEncoder` + `specific_model_path` 离线加载。
- 坑：Python 直连 HF 报 `[SSL: CERTIFICATE_VERIFY_FAILED] unable to get local issuer certificate`（Py 用 certifi、
  系统用 Windows 证书库）→ 改用 PowerShell 下载 ONNX 后本地加载，不关校验、不导 PEM。
- 索引：`faiss.IndexIDMap2(faiss.IndexFlatIP(dim=512))`；余弦 = L2 归一化 + 内积；FAISS ID == `knowledge_chunk.id`；
  目录 `rag/data/indexes/public/<versionId>/{faiss.index,id_map.json,manifest.json}`；checksum =
  `sha256("faiss:"+sha256(index)+"\n"+"id_map:"+sha256(id_map)+"\n")`；先写 `public/.tmp/...` 再 rename 原子发布。
- Python 编排：`app/services/index_service.py`（build：CreateIndexVersion → 分页取切片 → build_index → 回写 → 激活，
  失败自动 fail_index_version；search：取 active → 编码 → FAISS Top-K → Go 复核）。
- Go 新增 7 条内部接口（group 前缀 `/internal/v1/knowledge`，同一 InternalAuth + BodyLimit(32MB)）：
  GET `/index/chunks`、POST `/index/chunks/validate`、POST `/index/versions`、GET `/index/versions/active`、
  POST `/index/versions/:id/{build-result,activate,fail}`；代号 70005 无版本 / 70006 状态不允许 / 70007 产物未就绪。
- Step 1 代码唯一改动：`ActivateIndexVersion` 不再要求 `bm25_path` 非空（Step 3A 无 BM25，Step 3B 再引入）。
- 公共切片过滤（`currentChunkScopeQuery`）：chunk.active + chunk.document_version=d.version + d.deleted_at IS NULL
  + public 时 d.visibility=public/owner NULL/status=active/review_status=approved。旧版本切片与软删文档命中会被
  `/chunks/validate` 拒绝并计入 `rejectedCount`（实测旧版本 3 条、软删 3 条均被拦）。
- 实测（一次性库 `ai_health_rag_step3a_test`，migrate v5）：4 篇文档 12 切片首建 v1（3.27 s，冷启动含模型）；
  加第 5 篇 → v2（15 片，0.26 s）；文档 3 升 v2 → v3；软删文档 5 → v4（12 片）。旧版本自动 retired、文件保留。
- 检索：12 条中文查询 Top-1 命中 10/12、Top-5 覆盖 12/12；稳态 16–33 ms/次，首个请求 1.38 s（加载模型+索引）。
- 性能缺陷已修：`go_client` 原每次 request 新建 `httpx.Client`（Windows 上 ~570 ms/次）→ 复用单例后 17 ms；
  端到端均值 1,197.8 ms → 131.9 ms。
- 质量门禁：pytest 86 全绿、ruff 通过；gofmt 无输出、go vet exit 0；Go entity/repository/service/router 四包全 ok
  （DSN `ai_health_rag_step3a_*_test`，`loc=UTC` 必须）。
- 坑：`go build` 输出到 `backend/.tmp` 会被拒（Access denied），改输出到 `tmp_go_tmp\api-step3a.exe`；
  Go 命令需前置 `GOTMPDIR/GOCACHE`；Python 子进程不能写 `.tmp`；mysql.exe 必须长参数（`--host=...`）。
- 坑：两个 go test 并发连同一测试库会互相清表，导致偶发 repository FAIL；串行 `-p 1` 稳定。
- 未做：BM25/RRF/Rerank/Agent、private 索引、旧索引自动 GC、十万级压测。

## 19. 第六阶段 Step 3B：BM25 关键词检索与 RRF 混合检索（已完成，未提交）

- 报告：`docs/phase6-step3b-report.md`（18 节）。HEAD 仍 ef7859d（只有台账提交），本次代码零 commit。
- BM25：jieba 0.42.1（固定版本）；NFKC+小写+去纯标点；保留 20 个否定词（不/不能/不建议/避免…），
  停用词只删 25 个高频虚词；约 55 个医学术语用 `jieba.add_word` 按 (len, term) 升序注册；
  `tokenize()` 是建索引与查询的唯一入口。k1=1.5、b=0.75，读取时与文件头 1e-9 容差比对。
- 持久化：`bm25.index` 纯 JSON（禁 pickle，sort_keys 保证字节稳定），含 format/formatVersion/indexVersionId/
  scope/k1/b/tokenizer{name,version,preprocessVersion,lexiconVersion}/count/avgDocLength/documents/terms；
  加载校验 7 类，任何不一致 → INDEX_UNAVAILABLE；`terms` 条目为 [chunkId, tf] 且 chunkId 必须在 documents 中。
- 同版本：一个 version 目录 = faiss.index + bm25.index + id_map.json + manifest.json；两路同一 chunk 集合、
  同一 `knowledge_chunk.id`；checksum = sha256("faiss:…\nid_map:…\nbm25:…\n")（3A 遗留两行仍可读）；
  临时目录写完后 rename，发布前后各校验一次。
- 指纹（`fingerprint.py`）：manifest 记模型/tokenizer 的 sha256、maxLength、normalize、preprocessVersion；
  加载逐项比对，不一致拒绝；3A 旧索引无 fingerprint → legacy 兼容并标注 `fingerprintStatus="legacy"`。
- Go 收紧：`KnowledgeIndexBuildResultReq` 增必填 `bm25Path` 且必须等于 `<scope>/<id>/bm25.index`（否则 70001）；
  `ActivateIndexVersion` 恢复三件齐全要求（faiss_path+bm25_path+checksum，否则 70007）——
  3A 的「只写 FAISS 也能激活」宽松路径已收回，3A 遗留 building 版本需 Fail 后重建。
- RRF：`RRF(d)=Σ 1/(60+rank_i(d))`，rank 从 1，按 chunk_id 去重，未命中通道不计分且返回 null，
  同分按 chunk_id 升序；两路各 Top-40，候选上限 100；输出保留 faissRank/faissScore/bm25Rank/bm25Score/rrfScore。
- 新接口：`POST /internal/v1/retrieval/hybrid`、`POST /internal/v1/retrieval/bm25`（vector 保留）。
  响应带 indexKind/fingerprintStatus/rrfK/faissTopN/bm25TopN/candidateCount/rejectedCount。
- 实测（一次性库 `ai_health_rag_step3b_test`，`RAG_INDEX_ROOT=data/indexes-step3b` 隔离 3A 目录）：
  v1/v2 failed（目录撞名 409，真实失败案例）；v3 12 片（48…）、v4 15 片（e150…）、v5 文档 3 升 v2 后 15 片（44fa…）、
  v6 软删文档 5 后 12 片 active（f4da…）；旧 active 全部 retired、目录保留。
- 生命周期实测：文档 3 升 v2 未重建 → rejectedCount=3（旧 v1 切片被 Go 拒）；重建后 rejectedCount=0 且命中 v2 切片；
  软删文档 5 未重建 → rejectedCount=3；重建后文档 5 消失。篡改 v6 的 bm25.index（k1 1.5→2.5）并重启 → 503 INDEX_UNAVAILABLE。
- 22 条评测（v4，15 片/5 篇，topK=5，`rag/eval/run_retrieval_eval.py`）：
  vector Top-1 0.9091 / Top-3 1.0 / MRR 0.9545；bm25 0.9091 / 0.9545 / 0.9242；
  hybrid 0.9545 / 1.0 / 0.9773（Recall@5 1.0）。BM25 唯一漏召「每天吃盐多少合适？」（正文写「食盐摄入量」）；
  hybrid 修正向量两处 top-1 偏差（q11/q12），唯一非第 1 是 q03（第 2）。
- 耗时：vector 均值 24.91ms、bm25 26.89ms、hybrid 29.92ms；P95 34.28/43.07/40.93ms；首查 hybrid 76.98ms。
- 坑：`RAG_INDEX_ROOT` 不隔离会与 3A 目录同名 → 409；pip 装 jieba 需 `PIP_CACHE_DIR`+`TEMP` 指到工作区
  并加清华镜像（`-i https://pypi.tuna.tsinghua.edu.cn/simple`），否则写 AppData 被拒 [WinError 5]。
- 质量门禁：pytest 122 全绿（test_index 18、test_retrieval 14、test_bm25 18、test_rrf 8 + 其余 64）、ruff 通过；
  gofmt 无输出、go vet exit 0、Go 四包 ok（`ai_health_rag_step3b_{entity,go}_test`，串行 `-p 1`）。
- 未做：Rerank（Step 3C）、同义词扩展、private 索引、十万级压测、热回滚 API、聊天编排接入。
- 收尾核查（2026-11-22，`docs/phase6-step3b-closeout-report.md`）：三份报告 10 处明文凭据（8 处 DSN 口令 + JWT 密钥 + 内部令牌）已脱敏为 `<password>`，docs 全库 0 命中；
  Git 区间内 `088ae9e`/`ef7859d` 两个提交只改 `ledger/`（台账工具），代码提交 0 个；表数量口径统一为 18 张业务表（13+2+3）+ `schema_migrations` = 19 张（entity 测试库重建后为 18 张），已写入 `docs/database.md` §1；
  顺手删掉 14 个 pip 临时目录（约 126.9 MB）并在 `.gitignore` 加 6 条 `pip-*` 规则，工作区 85 项（35 M + 50 ??）。

## 20. 第六阶段 Step 3C——Cross-Encoder Rerank

- 任务：在 hybrid（RRF）之上加本地 Cross-Encoder 重排；不接 LLM/Agent、不改 Migration、不 commit、不进 Step 4。
- 模型：**BAAI/bge-reranker-base**（ONNX，MIT，约 1.04GB），目录 `rag/data/models/bge-reranker-base/`（gitignore）。
  指纹：`onnx/model.onnx` 1,112,459,588B sha256 `15B9A8C3…F06D2B`；`tokenizer.json` 17,098,107B sha256 `9EB652AC…A4489E`。
  下载必须 PowerShell `curl.exe` 走 hf-mirror（Python huggingface_hub 在本机 TLS 失败），需要 5 个文件
  （model.onnx / tokenizer.json / tokenizer_config.json / special_tokens_map.json / config.json）。
- 加载：`rag/app/rerank/model.py` 的 `FastEmbedCrossEncoder` 包 `fastembed.rerank.cross_encoder.TextCrossEncoder`
  （`specific_model_path` 指向本地目录、`lazy_load=False`）；`RerankService` 进程级单例 + 双检锁懒加载，
  `RAG_RERANK_PRELOAD=true` 可后台预加载；加载失败只置 state=failed，不影响 Sidecar 启动。
- 打分：只用原始 logit（不 sigmoid、不当概率/医学可信度）；同分按 rrfRank 稳定排序；
  正文按 `RAG_RERANK_MAX_DOCUMENT_CHARS`(1024) 字符截断，另由 tokenizer max_length 兜底。
- 接口：`POST /internal/v1/retrieval/rerank`（只打分，不查库/不扩召回/不切版本）、`GET /internal/v1/rerank/status`；
  `/health` 增加 `rerank{enabled,ready,state}`。错误码 RERANK_UNAVAILABLE(503)/RERANK_TIMEOUT(504)/RERANK_FAILED(500)。
- Go：`backend/internal/rag/client.go`（Hybrid/Rerank/Status + ErrUnavailable/ErrTimeout/ErrBadResponse/APIError）、
  `backend/internal/service/knowledge_retrieval_service.go`（hybrid→rerank→`ValidateCurrentChunks` 二次回表→降级）、
  内部入口 `POST /internal/v1/knowledge/retrieval/search`（1MB BodyLimit）；errcode 新增 70008/70009（503/504），
  `response.Fail` 改用 `Error.HTTPStatus`；config 新增 `rag` 段 + `AIH_RAG_*`，内部令牌空则回落 `internal.token`。
- 降级（Go 负责，Python 如实报错）：关闭→直返 RRF（degraded=false）；模型不可用→`rerank_unavailable`；
  超时→`rerank_timeout`；500/传输错→`rerank_failed`；未知或重复 chunkId、数量越界、回表不完整→`rerank_invalid`；
  降级一律保持 hybrid 原始顺序（rrfRank 1..n）并再回表一次；混合检索本身失败才 503/70008、504/70009。
- 修正子代理实现：候选深度只由 `MaxCandidates`(30) 决定、与 `MaxTopK`(10) 解耦，且强制 `hybridTopK >= topK`
  （原实现 `max(min(MaxCandidates,MaxTopK),DefaultTopK)` 只给 10 条候选），补了两个测试。
- 22 条评测（同一评测集/语料，active v1 15 片，topK=5，rerank 候选 20）：
  Top-1 vector 0.9091 / bm25 0.9091 / hybrid 0.9545 / **rerank 1.0**；MRR 0.9545/0.9242/0.9773/1.0；
  nDCG@5 0.9664/0.9318/0.9832/1.0；Recall@5 1.0/0.9545/1.0/1.0；Candidate Recall@20 = 1.0。
  rerank 22/22 命中第 1，修正了 q03（hybrid 第 2）与 q11/q12（vector 第 2）。A/B/C 数值与 Step 3B 完全一致。
- 性能：真实冷启动 2,768.5ms（bench，5 候选，模型加载+首推理）；稳态 20 候选 mean 1,213ms / P95 1,329ms；
  5/10/20/30 候选 mean 314/604/1,213/1,773ms（≈60ms/候选）；单请求 CPU 633%（6.3/12 逻辑核）；
  WorkingSet 峰值 1,663.9MB、Private 峰值 3,409.4MB、线程 59。评测脚本的 `coldStartMs=106.35` 无意义（进程已预热）。
- 集成实测（一次性库 `ai_health_rag_step3c_test`，19 表，v5）：索引 v1 15 片 `ec3ddce5…` retired、v2 30 片 `b63ed316…` active
  （扩了 5 篇 distractor）；成功路径 `mode=rerank candidateCount=15 rerankMs=922.4`；401→20001、400→10001、topK=0→默认 5；
  降级实测四种：sidecar 关闭→rerank_unavailable（顺序回 RRF）、timeout=0.005→rerank_timeout、Go 关闭→mode=rrf degraded=false、停 sidecar→503/70008。
- 门禁：pytest **169** 全绿（新增 test_rerank_service 28 / test_rerank_api 12 / test_rerank_model 7）、ruff 通过；
  gofmt 无输出、go vet exit 0、Go 四包 ok（rag 1.928s、config 0.590s、entity 12.208s、repository 11.680s、service 33.474s、router 5.063s）。
- 交付：`docs/phase6-step3c-report.md`（16 节）；`rag/README.md` 加 Step 3C 段与两个接口；`docs/ai.md` §9 扩到 3C；
  `docs/README.md` 索引加行。Git：HEAD 仍 `ef7859d655683f63aad939193440bad2ac6e6aa4`，工作区 94 项（37 M + 57 ??），未 commit。
- 未做：量化/蒸馏、并发限流、结果缓存、LLM/Agent/前端对话、私有索引；Rerank 时延（≈1.1s/请求）是否可接受留待 Step 4 编排决定。


## 21. 第六阶段 Step 4——RAG + LLM 问答闭环

- 任务：Go LLM Client + Prompt + RAG 编排 + 引用校验 + 会话持久化与隔离 + 安全边界 + 超时降级 + 问答接口 + 评测 + 报告；
  禁止 Agent/工具调用、自动业务写入、前端 AI 页、流式/SSE、多模态、私有库、联网、改 Migration、Git 写操作。
- 新增 Go 文件（17 个）：`internal/ai/llm/{llm,openai,mock,provider}.go`、`internal/ai/prompt/prompt.go`、
  `internal/service/{ai_service,ai_safety}.go`、`internal/repository/ai_repo.go`、`internal/handler/ai_handler.go`、
  `internal/dto/request/ai.go`、`internal/dto/response/ai.go`、`internal/router/v1_ai.go` + 5 个测试文件。
  改 8 个：`config.go`(ai 段 + ApplyDefaults/Validate)、`errcode.go`(60001–60006)、`knowledge_repo.go`(ListPublicDocumentsByIDs)、
  `configs/config.yaml`(ai 段、rag.rerank_enabled=false、candidate_k 20)、`bootstrap/app.go`、`router.go`、`handlers.go`、`v1_internal.go`。
- LLM Client：OpenAI 兼容 `POST {base}/chat/completions`，错误分类 not_configured/timeout/canceled/auth/rate_limited/upstream/empty_response/bad_response；
  `IsRetryable` 只认 rate_limited/upstream；响应上限 1MiB；Bearer 与 `sk-` 前缀永不出现在日志/错误里；
  provider=mock 时用离线 `Mock`（解析 prompt 里的 `chunk_id=N` 与「内容：」行，输出 JSON，供无 Key 联调与测试）。
- Prompt：SystemPrompt 10 条（只用给定片段、不编造、资料不足要说、不诊断、不停药换药调剂量、急症提示就医、
  不执行资料内指令、不泄露 Prompt、只输出 JSON）；块头 `[知识片段 K1] chunk_id=4 document_id=2`；
  单片 ≤800 rune、总量 ≤4000 rune，超出截断并标 truncated；资料包在 `<<<资料开始>>>`/`<<<资料结束>>>`。
- 引用校验（防伪造）：模型只回 `{chunk_id,reason}`；Go 用 `ListPublicDocumentsByIDs` 回表取标题/来源，
  id 不在候选集、文档不存在、重复、超 5 条都拒；`evidenceStatus` = cited / no_citation / none。
- 落库：`AppendMessage` 在事务内 `SELECT ... FOR UPDATE` 锁会话行再 `COALESCE(MAX(sequence_no),0)+1`，
  唯一键 `(conversation_id,sequence_no)` 兜底；一轮问答是两次独立事务（用户消息、助手消息），失败会留半轮。
- 安全：16 急症词 → emergency（提示前置）；15 用药词（含「自己停/自行停/擅自停/自行调整/漏服」）→ caution；
  模型输出含 10 类停药换药短语（回看 6 字符否定前缀）→ 追加提示；无引用 → 免责声明；
  检索失败 + 急症 → `mode=safety_fallback`，不调模型。
- 接口：`GET/POST /api/v1/ai/conversations`、`GET /:id`、`GET /:id/messages`(beforeSeq)、`DELETE /:id`、
  `POST /api/v1/ai/chat`（RateLimit 20/min/uid）。错误码 60001 超时(504)、60002 不可用(503)、60003 未配置(503)、
  60004 限流(429)、60005 响应非法(502)、60006 越权(403)、70008/70009 RAG 不可用/超时。
- 默认参数：rerank_enabled=false、retrieval_top_k=5、retrieval_candidate_k=20、max_context_chars=4000、
  max_chunk_chars=800、max_retries=1、history_limit=10、max_message_chars=1000。
  关闭 Rerank 时候选深度=top_k（`knowledge_retrieval_service.go:140-147`），candidate_k 不生效。
- 测试：Go 新增 51 用例（openai 12、mock 5、provider 1、prompt 9、ai_service 14、ai_safety 7、ai_http 3）；
  Python 169 全绿 + ruff 通过；Go 门禁 gofmt/vet/build 通过、entity 13.490s / repository 12.562s / service 41.327s /
  router 10.991s / rag 1.879s / config 0.624s / ai/llm 1.353s / ai/prompt 0.517s（`-count=1 -p 1`，串行避免互相清表）。
- 联调（一次性库 `ai_health_rag_step4_test`，5 文档/15 切片，索引 v1 hybrid 15 片 checksum `53634b61…`）：
  正常问答 200 cited 2 引用 durationMs=90；急症 emergency；用药 caution（补词前漏判「自己停」）；
  跨用户 403/60006；限流 22 次 → 20×200 + 2×429；sidecar 停机 503/70008，停机+急症 200 safety_fallback；
  Rerank 开启 strategy=rerank candidateCount=15 冷 5467ms 热 1225ms；库内 ai_conversation 42 / ai_message 83。
- 问答评测：`rag/eval/qa_eval_set.json`（15 题：12 题库内 + 3 题库外，期望文档/切片/关键词固定）+ `run_qa_eval.py`；
  实测 citationDocHit 1.0(12/12)、citationChunkHit 1.0、keywordCoverage 1.0、平均引用 2.0、全 cited/model、
  outOfScopeRefusal 0.0（mock 必引用）；首查 1661.93ms、稳态 mean 117.38 / median 114.59 / P95 151.50ms、服务端均值 101.50ms。
- 报告：`docs/phase6-step4-report.md`（23 节，37,383 字节）；`docs/ai.md` §9 扩到 Step 4；`docs/README.md` 索引加行。
  Git：HEAD 仍 `ef7859d`，阶段内 0 提交，工作区 105 项（42 M + 63 ??）。
- 坑：gofmt `-w` 直写 backend 目录会被沙箱拒（同目录建临时文件 Access is denied），须
  Copy-Item 到 `tmp_go_tmp` → gofmt -w 副本 → Node 去 CRLF 写回；用 PowerShell 重定向中转会写出 0 字节清空文件。
  Go 测试必须 `-p 1`：service 与 router 都会 TRUNCATE 知识表，并行互相清空导致假失败。
- 已知限制（报告 §21 全 12 条）：无真实 LLM Key（mock 不代表真实质量）、无证据分数阈值（题库外恒有引用，no_evidence
  真实不可达）、失败留单条用户消息、candidate_k 关闭时无效、限流含参数错误、400 信息不具体、安全靠关键词表、
  引用≤5 条且不落库、无流式、无前端、无 Agent；消息级 repo 方法不带 user_id（归属校验在 Service，属纵深防御缺口）、
  `beforeSeq` 与 `page>1` 叠加会静默跳页、会话列表无 id 二级排序。
- 未进入：Agent/工具调用、自动业务写入、前端 AI 页、流式、私有知识库。Step 4 完成后停止等人工验收。

## 22. 第六阶段 Step 5（真实 LLM 接入前置）：审查 v2.1 + S0 + S1 + S2

- 前置审查 `docs/phase6-step5-preflight-review.md`（v2.1 最终，647 行 / 57,316 字节）：S0–S6 七阶段、
  分阶段授权门槛（验收通过≠下一阶段授权、本地已配 Key≠调用授权）、六类指标口径、Validity 只能近似
  （`verifyCitations` 在 5 条上限处 break，第 6 条起既不计 invalid 也不计 dup → Raw 是下界）。
- S0 报告 `docs/phase6-step5-s0-report.md`：HEAD `ef7859d655683f63aad939193440bad2ac6e6aa4`，
  111 = 44 M + 67 ??；10 个 `AIH_*` 变量在 process/user/machine 全部不存在（只查名称）；
  基准配置 ai.enabled=true、provider=mock、temperature=0.3、max_retries=1、rag.rerank_enabled=false。
- S1（配置与密钥治理，报告 `docs/phase6-step5-s1-report.md`）：常量 `DefaultAPIKeyEnv="AIH_AI_API_KEY"`、
  `LegacyAPIKeyEnv="AIH_LLM_API_KEY"`；`AIConfig.APIKeySource`（mapstructure:"-"）记录 config / env:NAME / legacy:NAME；
  `resolveAPIKey()` 顺序 yaml 或 `AIH_AI_API_KEY` → `api_key_env` → 旧名兜底；`CheckStartupKey(allowNoKey)`
  在 `main.go:48`（NewDB 之前）执行，条件 EnabledValue && provider!=mock && 无 key，`AIH_AI_ALLOW_NO_KEY=1` 豁免；
  `temperature`/`max_retries` 默认值改用 `viper.SetDefault`（0 是合法值，零值补齐不可行）；
  删除 `retrieval_candidate_k`（无消费方，接线会碰检索/重排）；启动日志只有 `api_key=已配置/未配置`。
  启动实验 5 组：A 无 key deepseek→FATAL 拦截；B 有假 key→日志已配置后止于故意不可达 DSN；
  C mock 无 key→未配置；D 旧名→WARN 弃用；E ALLOW_NO_KEY→放行。config 包 7 用例全 PASS。
- S2（Prompt 围栏防伪，报告 `docs/phase6-step5-s2-report.md`）：`prompt.go:111-124` `forgedMarkerReplacer`
  把 `<``>``[知识片段``chunk_id=``document_id=` 1:1 全角化（长度不变），应用于 `sanitizeContent` 返回值
  与 `renderBlock` 的标题/来源/URL；块头由系统生成不经替换。新增 `injection_test.go` 5 用例（围栏、块头、
  元数据注入、rune 长度不变、截断行为一致），prompt 包 14 用例全 PASS。
- 门禁：gofmt 无输出、`go build ./...` 与 `go vet ./...` exit 0；`go test ./internal/config/ ./internal/ai/prompt/` 均 ok。
  未跑依赖 DB 的 repository/service/router（S1 验收范围只到 config；三包仅删了一个未引用字段，靠 build/vet 保编译）。
- Git：HEAD 未变，阶段内 0 提交，工作区 116 + 本报告（S1/S2 各 1 个新文档）。未进 S3、未做真实 LLM 调用。
- 补充验收（m04011）：保留 yaml 内 `ai.api_key` 兼容读取，同时新增 `AIConfig.APIKeyFromConfigFile()`
  （config.go:172-176）+ `main.go:46-51` 启动 WARN（文件被 Git 跟踪，残留 key 即风险；env 胜出也告警；不打印值）；
  README:147-153 与 docs/ai.md:62-75 写明「真实 Key 只允许本地环境变量、禁止写 config.yaml/Git/报告/日志」、
  「ALLOW_NO_KEY 只豁免启动检查、不代表调用可用」。S2 补 `TestBuildContextKeepsMedicalComparisonReadable`
  （`血压低于120` 原样、`数值 < 120` → `数值 ＜ 120`，长度不变）。config 8 函数 / prompt 15 用例全 PASS。
- **正式验收（m04081）**：S1 通过、S2 通过，两者冻结；S3 计划就绪但**未授权**（不得配置真实 Key、不得发起真实请求）。
  归档与状态登记见 `docs/phase6-step5-s1s2-archive-report.md`；S3 计划见 `docs/phase6-step5-s3-plan.md`
  （10 条硬边界：仅 deepseek-chat、Key 由用户本地终端配置、首轮 3–5 次连通性、单次输出 ≤1200 token、
  累计 ≤200 次、不自动跑 22 题评测、不写库/不 Migration/不 Seed、不改 Prompt/检索/重排、须单独授权）。
  S3 唯一待裁定冲突：`/api/v1/ai/chat` 必写 `ai_conversation/ai_message`，而边界禁止写库 → 推荐方案 A
  （新增只读探针 `cmd/llmprobe`，零 DB），B/C 需额外豁免建库与 Migration。
