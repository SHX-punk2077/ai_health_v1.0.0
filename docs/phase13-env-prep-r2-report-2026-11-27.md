# PHASE 13-ENV-PREP-R2 测试库迁移通道与运行环境准入复核报告

- 报告日期：2026-11-27（Asia/Shanghai）
- 报告版本：v1.0
- 执行阶段：PHASE 13-ENV-PREP-R2
- 最终结论：**BLOCKED**
- 关联边界：本报告不启动 PHASE 13；PHASE 8E 保持原有 BLOCKED 状态。

> 本报告不包含密码、JWT Secret、API Key、完整 DSN、Access/Refresh Token、真实健康数据或含凭据的日志。MySQL 实际口令未在本阶段读取、生成或写入任何文件。

## 1. 执行授权与范围

- 本阶段任务由 PHASE 13-ENV-PREP-R2 Prompt 定义（会话消息 m00425）。该 Prompt 自身明确声明“仅定义阶段任务，不构成执行授权”。
- 用户随后在本会话中明确批准 R2 执行，并选择以“仓库外临时受限凭据文件”的方式提供 MySQL 凭据；但在本轮实际核验前，用户选择跳过 MySQL 实时验证，未提供凭据文件路径。
- 因此本阶段实际执行范围限定为：
  - Git、项目规则、Migration、配置、服务状态和工具链的只读检查；
  - Redis 只读基线检查；
  - Docker/Playwright 镜像的只读状态检查；
  - 静态执行风险评估与准入表；
  - 阶段报告撰写。
- 本阶段未执行 MySQL 连接，未执行 Migration/Seed，未启动后端/前端，未创建 Docker 容器，未修改 Redis/防火墙/系统配置，未执行 Git 写操作，未注册用户，未调用健康业务 API，未调用 DeepSeek。

## 2. 前一阶段 BLOCKED 项关闭情况

| 前序阻塞项 | 本阶段状态 | 说明 |
|---|---|---|
| R1：专用测试库与两个账号未确认 | **未关闭（历史证据存在，当前 NOT VERIFIED）** | 隔离准备与整改阶段已创建并验证，但整改后新口令未保留；本次用户跳过 MySQL 实时核验，无法证明当前仍可登录。 |
| R1：测试库 Schema 未初始化 | **未关闭（按设计未执行）** | 本阶段禁止执行 Migration；仅完成六文件静态审查。 |
| R1：Redis 隔离不可证明 | **部分关闭** | DB1 当前 DBSIZE=0；两条 redis-server 程序级入站 Allow 规则保持 Enabled=False；但 Redis 无 AUTH、监听所有接口，且未启动后端验证 DB1 实际使用。 |
| R1：当前源码后端无法合法运行 | **未关闭（BLOCKED）** | 无当前源码构建产物，旧 backend/.tmp/*.exe 早于当前源码且被禁止使用；Go 构建/运行不在本阶段授权内，PHASE 8E 仍 BLOCKED。 |
| R1：前端 5173 与 /api 代理未验证 | **未关闭（按设计未启动）** | 静态命令、端口和代理目标已确认；未启动 Vite，运行时证据 NOT VERIFIED。 |
| R1：Playwright 容器连通性未验证 | **未关闭（按设计未创建）** | 固定镜像、Docker Engine、历史 R1 容器运行时证据存在；本阶段未创建容器，当前容器网络 NOT VERIFIED。 |
| 隔离整改 D-1：多余 @localhost 账号 | **历史已关闭，当前未复验** | 整改报告记录已删除两个 @localhost 账号；本次无 root 查询、无 MySQL 连接，不能重新证明。 |
| 隔离整改 R-2：弱口令 | **历史已关闭，当前不可用** | 整改报告记录已改为独立随机强口令；但口令未保留，当前执行环境不持有，无法用于 R2 登录。 |
| M1 迁移工具缺失 | **仍存在** | 宿主无 migrate CLI，项目 backend/cmd/migrate 未构建；M2 尚未获单独执行授权。 |
| PHASE 8E | **仍 BLOCKED** | 本阶段未解除，也未通过 WSL/Windows Go 或 Docker 绕过。 |

## 3. Git 前后基线

### 3.1 执行前基线

- 分支：main
- HEAD：ef7859d655683f63aad939193440bad2ac6e6aa4
- git status --porcelain -uall：**7081 行**，其中 54 个 tracked modified、7027 个 untracked。
- 完整状态 SHA-256：**B1798E296936F8A402F8429FA6EB45B7C435F5AA18C429486301F2745383AC53**。
- git status --porcelain（折叠 untracked 目录）：**199 行**，其中 54 个 tracked modified、145 个折叠 untracked 条目；折叠状态 SHA-256：**6A794577AF629E698AE5AFF45F2D7AA2C2979BF1D2A23DB1B8010EDF7B673D39**。
- 54 个 tracked modified 中包含 backend/cmd/api/main.go、backend/internal/config/config.go、backend/internal/router/router.go、backend/internal/service/* 等核心文件；工作树不是 HEAD 的干净构建基线。
- 既有 dirty/untracked 文件均未清理、覆盖或重置；未执行 git add/commit/reset/checkout/stash/clean。

### 3.2 报告写入后基线

- 本报告新增后，git status --porcelain -uall：**7082** 行（**54** tracked modified + **7028** untracked）。
- 完整状态 SHA-256：**DA93E8F8573F1D48F0829DDAEF5BFC9448B6F04CFE82FB86D09CF7C522AA685B**。
- 折叠状态：**200** 行（**54** tracked modified + **146** 折叠 untracked）；折叠 SHA-256：**5CB6D4250D6560E90CB909270A64C11D5BA710DE78B93C5ACBCDF2CCA305A9C4**。
- HEAD 仍为 ef7859d655683f63aad939193440bad2ac6e6aa4。
- 除本报告外，未修改任何项目文件；Git 写操作 0 次。

## 4. MySQL 数据库和账号核验

### 4.1 历史证据（背景，不作为 R2 运行时 PASS）

以下事实来自 docs/phase13-isolation-prep-report-2026-11-27.md 与 docs/phase13-isolation-remediation-report-2026-11-27.md §5：

- 目标数据库：ai_health_p13_20261127_test，字符集/排序规则为 utf8mb4 / utf8mb4_0900_ai_ci。
- 账号仅保留：
  - aihealth_p13_migrate@127.0.0.1
  - aihealth_p13_app@127.0.0.1
- 迁移账号权限：仅目标测试库级 SELECT, INSERT, UPDATE, DELETE, CREATE, ALTER, INDEX, REFERENCES。
- 应用账号权限：仅目标测试库级 SELECT, INSERT, UPDATE, DELETE。
- 两账号另有 GRANT USAGE ON *.* 登录占位；无全局管理权限、无 GRANT OPTION、无 SUPER/PROCESS/RELOAD/SHUTDOWN/FILE。
- 历史拒绝探测：业务库 ai_health、ai_health_dev、ai_health_test 均返回 ERROR 1044；mysql.user 返回 ERROR 1142；app 创建表返回 ERROR 1142。
- 历史测试库表数量：0。
- 整改后两个主账号已分别更换为独立随机强口令；口令未保留，当前执行环境不持有。

### 4.2 R2 实际核验结果

- 用户最终选择“跳过 MySQL 实时验证”，未提供可读取的凭据文件路径。
- 本阶段**没有建立任何 MySQL 连接**；未执行 SELECT CURRENT_USER()、DATABASE()、SHOW GRANTS，未执行任何拒绝探测，未查询测试库表数量。
- 因此：
  - 目标测试库当前是否存在、是否仍为 0 张表：**NOT VERIFIED**；
  - 两个账号当前是否存在、是否可用：**NOT VERIFIED**；
  - 额外 @localhost 账号是否仍不存在：**NOT VERIFIED**（仅有历史整改证据）；
  - 权限和业务库隔离现状：**NOT VERIFIED**。
- 未使用 root 或其他管理员账号进行替代核验；未读取或输出任何口令、哈希或完整 DSN。
- 未创建、删除、修改任何数据库、账号或授权。

### 4.3 影响

- 由于两个账号的新口令没有保留，R2 无法在不重新设置口令或安全注入凭据的情况下证明 G1–G4。
- 这不是权限越界，也不是数据库损坏证据；属于**凭据不可用导致的准入阻塞**。
- 不得用历史 PASS 代替当前 PASS；本报告不将 MySQL 相关项目标为 PASS。

## 5. 凭据安全处理结果

- 用户通过问答选择了“跳过 MySQL 实时验证”；未获得凭据文件绝对路径，也未读取任何凭据文件。
- 本阶段没有：
  - 读取 .env、密码文件、JWT Secret 或 API Key；
  - 在聊天、报告、命令行参数、进程列表或日志中输出密码；
  - 生成或保存新的 MySQL 口令；
  - 创建临时凭据文件（因此无凭据残留需要清理）。
- 临时目录残留检查：%TEMP% 下 aihealth_p13_r2* 与 aihealth_p13* 均为 0 项。
- 后续若要恢复 MySQL 核验，用户应在本机重新设置两个互不相同的强口令，并通过仓库外、仅当前用户可读的临时文件或交互式输入注入；不得把口令粘贴到聊天、报告或命令行参数中。

## 6. Migration 六文件检查

### 6.1 文件清单与静态内容

所有文件位于 backend/migrations/，本阶段只读；未修改、未新增 Migration。

| 文件 | 大小/修改时间 | 静态内容 | 风险结论 |
|---|---:|---|---|
| backend/migrations/000001_init.up.sql | 17,417 B / 2026-11-21 20:15:36 | 13 张应用表（sys_user、sys_oauth_identity、sys_role、sys_menu、sys_user_role、sys_role_menu、health_profile、health_record、sport_type、sport_info、sport_disease_detail、ai_conversation、ai_message）；仅 CREATE TABLE | 无危险 DDL/DML；文件第 3 行注释要求 migrate DSN 带 multiStatements=true |
| backend/migrations/000002_seed.up.sql | 5,973 B / 2026-11-21 20:15:36 | 3 个角色、17 个菜单及 role_menu 授权、5 个 sport_type、5 个 sport_info、4 个 sport_disease_detail；不插入用户 | 需空库按序执行；显式 id，重复执行可能冲突 |
| backend/migrations/000003_rbac_permissions.up.sql | 1,230 B / 2026-11-21 22:04:23 | 菜单 id 18–23（role:create/update/delete、menu:create/update/delete）并授权 role 1、2 | 依赖 000002 的菜单/角色基线 |
| backend/migrations/000004_sport_recommendation.up.sql | 3,533 B / 2026-11-22 08:53:19 | 新增 sport_user_config、sport_recommendation 2 表及外键 | 依赖 000001 的 sys_user；文件为既有 untracked |
| backend/migrations/000005_knowledge_base.up.sql | 8,705 B / 2026-11-22 11:54:42 | 新增 knowledge_document、knowledge_chunk、knowledge_index_version 3 表，含生成列、CHECK、唯一索引、外键 | 要求 MySQL 8.0.16+；历史服务版本 8.0.45，当前未重查；文件为既有 untracked |
| backend/migrations/000006_sport_recommendation_draft.up.sql | 1,563 B / 2026-11-24 23:17:48 | 新增 sport_recommendation_draft 1 表；ALTER TABLE sport_recommendation 增加 source_draft_id、唯一键、外键 | 依赖 000004；文件为既有 untracked |

### 6.2 危险语句扫描

对六个 .up.sql 文件执行只读正则扫描：

- 匹配 DROP、TRUNCATE、CREATE DATABASE、DELIMITER、PROCEDURE、TRIGGER、DELETE FROM、行首 USE：**0 处**。
- CREATE TABLE：19 处实际建表（另有 1 处注释出现该词）。
- ALTER TABLE：仅 000006 1 处，属于本 Migration 设计的加列/加约束。
- 未发现对目标测试库以外对象的显式引用；未发现存储过程、触发器、SOURCE 或外部文件依赖。

### 6.3 顺序、表数与数据风险

- 执行顺序依赖明确：000001 → 000002 → 000003 → 000004 → 000005 → 000006。
- 应用表合计：13 + 2 + 3 + 1 = **19 张**。
  - M1 方式还会创建 schema_migrations，总计 20 张表；
  - M2 方式只有 19 张应用表，不含 schema_migrations。
- Seed 只包含角色、菜单、运动基础数据和疾病详情，不包含管理员用户、普通用户、健康档案或健康记录。
- 执行前必须确认目标库为空、表数为 0；任何文件失败立即停止，不跳步、不补表、不执行 down。
- 不得用实际业务数据验证 Seed；不得创建测试用户或健康数据。

## 7. M1/M2 可行性

### 7.1 M1：项目迁移工具

- 项目已有入口：backend/cmd/migrate/main.go，使用 github.com/golang-migrate/migrate/v4（backend/go.mod:9）。
- 入口接受 -path 与 -database；-database 必须是类似 mysql://...?...multiStatements=true 的 URL，空值直接失败（backend/cmd/migrate/main.go:16-21）。
- 当前宿主 Get-Command migrate 无结果；没有已构建的 migrate 可执行文件；R2 不执行 Go 构建、测试或运行。
- 因此 M1 **当前不可直接执行**；若后续采用 M1，需要单独获得构建/运行授权，且不得通过 PHASE 8E 已拒绝的通道绕过。

### 7.2 M2：MySQL 客户端按序执行

- 客户端：C:\Program Files\MySQL\MySQL Server 8.0\bin\mysql.exe，版本 8.0.45。
- 方案：使用迁移账号连接测试库，按 000001 至 000006 顺序执行六个 up 文件；不执行 down。
- M2 的优点：不依赖未构建的 migrate；缺点是缺少 schema_migrations 版本表，后续若切换 M1 需单独处理版本基线。不得自行创建或补写版本表。
- M2 **未执行**；本阶段没有 M2 执行授权。

### 7.3 M2 最小执行前置与检查项

执行前（后续单独授权后）：

1. 确认目标库存在、身份正确、当前表数为 0。
2. 确认迁移账号可登录且 SHOW GRANTS 仅含冻结权限。
3. 确认应用账号无 CREATE，并确认业务库访问仍被拒绝。
4. 确认 Redis DB1 仍为 0，且后端未启动。
5. 记录六文件 SHA-256 与 Git HEAD/工作树状态。

执行后：

1. 表数量为 19（M2），关键表 sys_user、sys_role、sys_user_role、health_profile、health_record 存在。
2. sys_user、health_profile、health_record 记录数均为 0。
3. Seed 角色、菜单、运动基础数据符合预期；无真实用户或健康数据。
4. 字符集/排序规则符合 utf8mb4 / utf8mb4_0900_ai_ci。
5. 任何一步失败立即停止，不自动回滚、不补表、不执行 down。
6. M2 授权必须明确覆盖“对 ai_health_p13_20261127_test 执行六个 up 文件”，不得扩大到其他库或其他 SQL。

## 8. 后端当前源码运行条件

### 8.1 源码与旧二进制证据

- 当前 HEAD：ef7859d655683f63aad939193440bad2ac6e6aa4。
- 工作树有 54 个 tracked modified 文件，说明当前源码不是 HEAD 的干净状态。
- 后端 Go 源文件共 217 个；最新修改时间：backend/internal/dto/response/ai.go 等为 2026-11-26 20:29:09。
- 全部后端 .exe（backend 下，排除 node_modules）仅 3 个，均在 2026-11-22，早于当前源码：
  - backend/.tmp/api.exe：20,015,616 B，2026-11-22 08:13:37，SHA-256 917B92C7BE68B5CA3E4C90E40BC034724D4C742BF5B226EC2459D059BF6A5819
  - backend/.tmp/api-step4.exe：20,142,592 B，2026-11-22 10:24:48，SHA-256 F9F8F0483DFAC7EDAAD6BD0649F3AD073758110A8B26DD7A336C91AAA7AED340
  - backend/.tmp/api-step2-it.exe：20,232,192 B，2026-11-22 13:19:14，SHA-256 8E921BB6F567FEB477833BDEB3966BE8E1FD02002FA1172EAD7EF6ABB56809B7
- 三个旧二进制均不得作为“当前源码运行证据”，也不得使用。
- 8080 当前无监听、无后端进程；本阶段未构建、未启动后端。

### 8.2 配置加载与运行硬依赖

- 启动入口：backend/cmd/api/main.go:28，-config 默认 envOr("AIH_CONFIG","configs/config.yaml")；可用绝对路径指定仓库外配置。
- 配置加载：backend/internal/config/config.go:383-451 使用 viper SetConfigFile + AIH_ 前缀。
- 环境变量覆盖（config.go:409-442）包括：
  - AIH_MYSQL_DSN
  - AIH_REDIS_ADDR、AIH_REDIS_PASSWORD
  - AIH_JWT_SECRET
  - AIH_AI_PROVIDER、AIH_AI_ENABLED 等
  - **没有 AIH_REDIS_DB**；Redis DB 编号必须由 YAML redis.db 指定。
- Validate 要求 jwt.secret 至少 32 字节、mysql.dsn 非空（config.go:454-460）；默认绑定 :8080（config.go:474-476）。
- MySQL 是启动硬依赖：main.go:62 调用 bootstrap.NewDB，失败直接 Fatal；bootstrap.NewDB 会 Ping，且不执行 AutoMigrate。
- Redis 启动失败仅 Warn 降级（main.go:72），但 cache.Store.Ping 在 client 为 nil 时返回错误（backend/internal/pkg/cache/cache.go:99-104），会导致 /healthz 503；缓存 Get/Set 路径没有 nil 保护，登录等路径可能 panic。
- /healthz 路由（backend/internal/router/router.go:29-35）无鉴权，只 Ping Redis；成功返回 200，失败返回 503。**healthz 不检查 MySQL**，因此 200 只能证明进程已启动和 Redis 可用，不能单独证明后端使用了测试库。
- 当前路由挂载在 /api/v1，有全局限流；CORS 白名单来自配置。

### 8.3 外部配置方案（本阶段未创建）

若后续获得启动授权，建议：

- 使用仓库外临时 YAML（例如 %TEMP%\aihealth_p13_r2\config.yaml）基于 backend/configs/config.yaml 复制，修改：
  - redis.db: 1
  - redis.addr: 127.0.0.1:6379
  - redis.password: ""（按用户决定不设 AUTH）
  - ai.provider: mock
  - 不写入真实 API Key
- MySQL DSN 与 JWT Secret 通过环境变量注入：
  - AIH_MYSQL_DSN：应用账号连接 ai_health_p13_20261127_test，不得写入报告/命令行/日志；
  - AIH_JWT_SECRET：独立随机至少 32 字节；
  - AIH_AI_PROVIDER=mock（或保留配置中的 mock）。
- 启动后必须验证：
  - GET http://127.0.0.1:8080/healthz 返回 200 且 status=ok；
  - 启动日志/进程连接证明 MySQL DSN 指向测试库；
  - Redis 只使用 DB1；
  - 无连接业务库、无真实 DeepSeek 调用。

### 8.4 G7 结论

当前源码运行通道 **BLOCKED**：

- 没有当前源码构建产物；
- 旧二进制被禁止；
- 本阶段禁止 Go 构建/运行；
- PHASE 8E 仍 BLOCKED；
- 用户未在本阶段启动后端，也未提供当前源码的合法启动通道。

最小后续授权：由用户自行启动当前源码后端（推荐，使用上述外部配置），或单独明确授权一个不绕过 PHASE 8E 的构建/运行方案。无论哪种，都必须先补齐 MySQL 凭据与 Migration 条件。

## 9. Redis DB1 基线与配置

### 9.1 运行时基线（只读）

| 项目 | 观测值 |
|---|---|
| 版本 | Redis 8.4.0 |
| 监听 | 127.0.0.1:6379 可回环连接；进程 PID 2100，监听 0.0.0.0:6379 与 [::]:6379 |
| bind | * -::* |
| protected-mode | yes |
| requirepass | 空（用户已决定不设 AUTH；本报告不输出任何口令） |
| databases | 16 |
| DB1 DBSIZE | **0** |
| DB0 DBSIZE | 44（仅记录基线，未读 key） |
| DB15 DBSIZE | 2（仅记录基线，未读 key） |
| INFO keyspace | 仅 db0:keys=44,expires=32；db15:keys=2,expires=0 |
| 防火墙规则 | TCP/UDP 两条 redis-server 程序级入站 Allow 均为 Enabled=False；Direction=Inbound、Action=Allow、Profile=Public；未修改、未删除 |
| 本阶段 Redis 写操作 | 0；未执行 FLUSHDB/FLUSHALL/DEL/DELETE，未读取 key 名或值 |

说明：DB1 为空只是“空库证据”，不等同于“独占证据”。此前用户已确认 DB1 不被其他应用使用；测试后端启动时仍须保证只有测试后端使用 DB1，并在启动前后复核 DB 编号与 DBSIZE。

### 9.2 配置可指定 DB1 的证据

- 仓库默认配置 backend/configs/config.yaml 的 redis.db 为 0，不能直接用于测试后端。
- backend/internal/config/config.go:409-442 的环境变量覆盖没有 AIH_REDIS_DB，所以不能依赖环境变量切换 DB。
- backend/internal/bootstrap/redis.go 使用 config.RedisConfig.DB 构造 redis.NewClient，外部 YAML 设置 redis.db: 1 即可明确指定 DB1。
- 启动入口支持 -config/AIH_CONFIG 指定仓库外配置，不需要修改仓库内配置。
- 该方案尚未实际启动验证；**配置可行性 PASS，运行时使用 DB1 的证明 NOT VERIFIED**。

### 9.3 Redis 隔离风险与边界

- Redis 无 AUTH 且监听所有接口；当前依赖 Windows 防火墙禁用程序级入站 Allow 规则降低外部暴露。不得重新启用、删除或修改这两条规则。
- 不得使用 DB0，不得清理 DB15 两个未知键。
- 不得创建第二个 Redis 实例（本阶段未授权）。
- 不得用 FLUSH 或删除 key 的方式“清理”DB1；若启动前 DB1 非空，应停止并报告。
- 未读取 Redis key 名/值；未改变任何 Redis 配置。

## 10. JWT 与 AI Mock 方案

### 10.1 JWT

- 配置要求 jwt.secret 至少 32 字节（backend/internal/config/config.go:454-457）。
- 代码使用 HS256，校验 issuer 与令牌类型（backend/internal/pkg/jwt/jwt.go:37-42、:86-103）。
- 测试环境方案：
  - 在用户本机使用密码学安全随机源生成至少 32 字节的独立 Secret；
  - 仅通过 AIH_JWT_SECRET 环境变量注入，或由用户安全启动脚本注入；
  - 不写入仓库 YAML、报告、Git、日志、命令行参数；
  - 不复用生产/开发 Secret。
- 本阶段**未生成实际 Secret**，因为不启动后端；方案明确，运行时注入与未泄露证明 NOT VERIFIED。

### 10.2 AI

- 默认配置 ai.provider: mock（backend/configs/config.yaml）。
- backend/internal/ai/llm/provider.go:11-26 在 provider 为 mock 时走本地 Mock；backend/internal/ai/llm/mock.go 不联网、无密钥、确定性回显。
- 可通过 AIH_AI_PROVIDER=mock 显式固定；不需要设置 AIH_AI_API_KEY，不配置 DeepSeek API Key。
- 本阶段未执行任何 AI/Agent/RAG/运动建议调用；未读取或修改用户 API Key。
- G9 静态条件 PASS；真实运行时未启动，NOT VERIFIED。

## 11. 前端 Vite 运行条件

- frontend/package.json:6-12：dev="vite"、build="vue-tsc --noEmit && vite build"、preview="vite preview"。
- frontend/vite.config.ts:14-24：server.port=5173、host=true、proxy['/api'].target = env.VITE_PROXY_TARGET || http://127.0.0.1:8080、changeOrigin=true。
- 注意：没有 strictPort: true；若 5173 被占用，Vite 可能自动更换端口，导致验收对象不明确。启动前必须确认 5173 空闲且归属明确；当前 5173 无监听。
- 前端请求基址：frontend/src/utils/request.ts:12 使用 VITE_API_BASE || '/api/v1'；API 应通过 Vite 同源代理到本阶段后端，浏览器不直接跨源访问 8080。
- 页面入口：/login 与 /（重定向到 /dashboard 或健康档案）；未登录跳 /login?redirect=...。
- 环境：Node v24.14.1、npm 11.11.0；frontend/node_modules/.bin/vite 存在；frontend/node_modules/vite 版本 5.4.21（engines: ^18.0.0 || >=20.0.0）；frontend/package-lock.json 存在（70,650 B）。
- PHASE 12 证据：npm run type-check 退出 0，npm run build 退出 0（Vite 5.4.21，1729 modules，约 6.63 秒）；该证据是静态构建，不得据此声称真实 API 运行正常。
- 本阶段未启动 Vite、未安装依赖、未修改 package.json/lockfile/vite.config.ts。G10 静态条件 PASS；运行时 NOT VERIFIED。

## 12. Playwright 条件

- Docker Engine/Client：29.3.1；当前**运行中容器 0 个**；既有容器仅 114c608b3d0a（golang:1.27.4-bookworm，Exited 约 5 小时，名称 elegant_poitras），未触碰。
- 卷：24 个；网络：4 个；本阶段未创建、删除或修改任何容器、镜像、卷、网络。
- 固定镜像存在：
  - mcr.microsoft.com/playwright:v1.56.1-noble
  - Image ID：sha256:f1e7e01021efd65dd1a2c56064be399f3e4de00fd021ac561325f2bfbb2b837a
  - size：920,800,687 B；Architecture=amd64，Os=linux
- 历史 R1 证据（docs/phase13-tooling-r1-playwright-runtime-report-2026-11-27.md）：一次性容器使用 --user pwuser --network bridge --shm-size=1g，无挂载/端口/卷，Privileged=false；容器内 Node v22.20.0、npm 10.9.3、Playwright 1.56.1、Chromium 141.0.7390.37；仅在 /tmp 安装，PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1，未用 npx/@playwright/test；R1 已清理容器并保留镜像。
- 本阶段未创建容器、未安装依赖、未启动浏览器，未验证当前 host.docker.internal:5173 与 :8080 的 HTTP 连通性。
- G11：镜像和 Engine 只读条件 PASS；当前容器运行时与网络连通性 **CONDITIONAL/NOT VERIFIED**。后续 PHASE 13 获得授权后，仍需重新创建一次性容器验证，不得使用 privileged、host network 或修改防火墙。

## 13. 最终准入表

| # | 门槛 | 状态 | 证据/说明 |
|---:|---|---|---|
| G1 | MySQL 测试库存在且身份正确 | **NOT VERIFIED** | 历史证据显示库存在且为 0 表；本次用户跳过 MySQL 连接，无实时证据。 |
| G2 | 两账号存在且凭据可安全注入 | **BLOCKED** | 新口令未保留；用户未提供凭据文件路径、选择跳过；无法登录验证。 |
| G3 | 业务库访问被拒绝 | **NOT VERIFIED** | 历史 ERROR 1044 证据；本次未连接。 |
| G4 | migrate/app 最小权限符合冻结设计 | **NOT VERIFIED** | 历史 grants 证据；本次未执行 SHOW GRANTS。 |
| G5 | 六 Migration 顺序/风险已确认，方案明确 | **CONDITIONAL** | 静态审查完成，19 表、无危险语句、顺序明确；M1 不可用，M2 未获授权且未执行。 |
| G6 | Redis 回环正常、DB1 为空、配置可指定 DB1 | **PASS** | PING=PONG；DB1=0；外部 YAML 可设 redis.db:1；无 AIH_REDIS_DB。 |
| G7 | 当前源码后端运行通道合法可行 | **BLOCKED** | 无当前源码构建产物；旧 exe 禁用；R2 禁止 Go 构建/运行；PHASE 8E 仍 BLOCKED。 |
| G8 | 独立 JWT Secret 安全注入方案明确 | **PASS（静态方案）** | AIH_JWT_SECRET、至少 32 字节、不落盘；未生成实际 Secret。 |
| G9 | AI 为 Mock，不调用真实 DeepSeek | **PASS（静态）** | 默认 provider=mock，Mock 不联网、不需要 Key；未执行任何调用。 |
| G10 | Vite 启动命令与 /api 代理目标明确 | **PASS（静态）** | npm run dev、5173、代理 127.0.0.1:8080；5173 空闲；未启动。 |
| G11 | Playwright 固定镜像与浏览器环境可用 | **CONDITIONAL** | 镜像/Docker 条件满足；历史 R1 浏览器证据；本阶段未创建容器，当前网络 NOT VERIFIED。 |
| G12 | 无业务库/业务账号/真实健康数据风险 | **CONDITIONAL** | 未连接业务库、未写健康数据、未发现新风险；但 MySQL 隔离未实时复核。 |

**最终判定：BLOCKED。** G2、G7 为关键阻塞；G1/G3/G4/G12 的 MySQL 实时证据未取得。不得宣称 PHASE 13 已满足运行验收准入。

## 14. 阻塞项和所需最小后续授权

### B-1 MySQL 凭据不可用（G2）

需要用户在本机：

1. 为 aihealth_p13_migrate@127.0.0.1 与 aihealth_p13_app@127.0.0.1 分别设置互不相同的随机强口令；或确认现有口令可用。
2. 通过仓库外、仅当前用户可读的临时文件或交互式输入提供，不得粘贴到聊天。
3. 授权一次只读 MySQL 复核（G1/G3/G4/G12），验证 CURRENT_USER()、DATABASE()、SHOW GRANTS、业务库 1044、mysql.user 1142、表数 0。

### B-2 Migration 通道未授权（G5）

- M1：无 migrate 可执行，需用户单独授权构建/运行；不得通过 PHASE 8E 已拒绝的通道绕过。
- M2：需用户明确批准“对 ai_health_p13_20261127_test 按序执行六个 up 文件”。最小范围仅该库、仅六个 up 文件、不执行 down、失败即停。
- 执行前必须重新确认 G1–G4 与 Redis DB1 基线。

### B-3 当前源码后端运行通道缺失（G7）

- 推荐：用户自行从当前源码启动后端，使用仓库外配置（redis.db:1）与环境变量注入（AIH_MYSQL_DSN、AIH_JWT_SECRET、AIH_AI_PROVIDER=mock），不修改仓库配置。
- 或者：用户单独授权一个不绕过 PHASE 8E 的构建/运行方案；旧 backend/.tmp/*.exe 永远不得使用。
- 启动后需验证 GET http://127.0.0.1:8080/healthz 为 200/status=ok，并另行证明 MySQL 实际使用测试库（healthz 只依赖 Redis，不能单独证明）。

### B-4 前端与 Playwright 运行时验证尚未授权

- 5173 启动、/login 与 /api 代理验证必须在后端 healthz 通过后进行；
- Playwright 一次性容器只能在本阶段之后、PHASE 13 单独授权时创建；
- 不得改防火墙、Docker 网络、WSL 或系统配置。

### B-5 其他约束

- PHASE 13 必须由用户审阅本报告后另行明确授权；本阶段不自动进入。
- PHASE 8E 保持 BLOCKED；不因本报告解除。
- 本报告不授权任何数据库/账号/Redis/防火墙/系统修改。

## 15. 未执行事项

- 未连接 MySQL；未执行任何 SQL、SHOW GRANTS、拒绝探测或表数量查询。
- 未执行 Migration/Seed；未执行 M1 或 M2；未修改任何 Migration 文件。
- 未构建、测试或运行 Go 后端；未使用旧 backend/.tmp/*.exe。
- 未启动 Vite/前端；未安装或更新依赖；未修改 package.json、lockfile、vite.config.ts。
- 未创建、启动、停止或删除 Docker 容器/镜像/卷/网络；未创建 Playwright 容器。
- 未修改 Redis 配置、AUTH、bind、监听地址或防火墙；未执行 Redis 写命令。
- 未修改系统代理、Clash、WSL、Windows 网络或权限配置。
- 未注册测试用户、未登录、未调用健康业务 API、未创建/修改/删除健康档案或健康记录。
- 未调用 DeepSeek 或其他真实外部模型。
- 未执行 Git 写操作；未清理、覆盖或整理任何既有 dirty/untracked 文件。

## 16. 最终结论

**BLOCKED。**

理由：

1. MySQL 两个账号的独立强口令在整改后未保留，本轮用户选择跳过实时验证，G2 无法通过；G1/G3/G4/G12 也缺少当前运行时证据。
2. 当前源码后端没有合法可用的运行通道：无当前源码构建产物，旧 exe 早于当前源码且被禁止，Go 构建/运行不在 R2 授权内，PHASE 8E 仍 BLOCKED，G7 无法通过。
3. 六份 Migration 仅完成静态审查，M1 不可用、M2 未获授权且未执行，G5 只能 CONDITIONAL。
4. Redis DB1 基线、外部 YAML 配置能力、Mock AI、Vite 静态条件、Playwright 镜像条件均有只读证据，但尚未形成可运行闭环。

未发现 FAIL 情形：本阶段未访问/修改业务数据库，未读取真实健康数据，未泄露凭据，未发生未经授权的文件、资源或系统变更。当前结论是**可安全继续准备、但尚不具备 PHASE 13 运行验收准入**；需按 §14 补齐凭据、Migration 授权和当前源码启动通道后，再重新复核 G1–G4、G7、G12。