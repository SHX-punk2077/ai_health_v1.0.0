# PHASE30 — Docker 全栈集成与最终运行验收报告

- 报告日期：2026-11-28（验收执行窗口：2026-11-27 23:52 至 2026-11-28 00:15，Asia/Shanghai）
- 执行通道：DSH（唯一执行通道；未使用 Codex、Codex CLI、子代理或其他执行通道）
- 执行身份：DSH root agent（lead）
- 工作目录：D:\GoLand_workspace\Projects\ai_health
- 阶段 Prompt：用户会话给出的 PHASE30 Prompt「Docker 全栈集成与最终运行验收」
- 阶段结论：**CONDITIONAL PASS**
- 关联报告：[PHASE29](phase29-rag-runtime-acceptance-report-2026-11-27.md)、[PHASE28](phase28-hybrid-index-compatibility-report-2026-11-27.md)、[PHASE26-R1](phase26-r1-rag-clean-image-build-report-2026-11-27.md)、[PHASE23](phase23-rag-build-environment-and-index-compatibility-report-2026-11-27.md)

## 1. 阶段结论

### 1.1 总结论

本阶段按冻结的六服务拓扑（mysql、redis、migrate、api、web、rag）完成了以下工作：构建 p30 三个镜像（RAG 包含 PHASE28 legacy 降级修复）、用项目既有 Compose 启动全栈、执行真实 Migration、完成 Go API 与 RAG 的真实运行时联调、验证 Hybrid 双通道检索与 Legacy 降级、完成 Web 经 nginx 反向代理到 Go API 的联调、完成 MySQL/Redis 持久化重启验证和索引/模型/数据库数据保护核验。

但存在明确未完成事项：**生产内部 Token 无法安全读取，生产 Token 验证标记 NOT VERIFIED**；真实知识语料未随仓库提供，检索返回内容为 PHASE30 验收占位文本；真实 DeepSeek API 调用未执行（按任务书默认不发起，provider=mock）；Rerank 启用路径未验证。因此按任务书第十四节标准判定为 **CONDITIONAL PASS**，不是 PASS。

### 1.2 两个层面的结论

| 层面 | 结论 | 说明 |
| --- | --- | --- |
| Docker 全栈部署与运行 | PASS | 六服务拓扑按冻结设计启动；五个长期服务全部 healthy；migrate 一次性任务退出码 0；MySQL/Redis/RAG/API/Web 协作链路真实可用 |
| Go API 与 RAG 运行时集成 | PASS | 生产检索链（chat → AIService → KnowledgeRetrievalService → rag.Client.Hybrid）真实 HTTP 调用成功；Hybrid 与 Legacy 两种索引均返回 200；RAG 503 与不可达均按设计映射为 70008/503 |
| 生产 Token 验证 | NOT VERIFIED | deploy/.env 被 DSH 安全策略阻断（secret.basename.env），未绕过；生产 Token 未读取、未打印、未写报告 |
| 真实业务内容质量 | NOT VERIFIED | 仓库不含正式知识语料；检索链路用真实索引产物 + MySQL 验收夹具（占位文本）验证，不能据此宣称正式知识回答质量 |
| AI 外部调用 | 未执行 | AI_PROVIDER=mock，mock-health-qa 离线回答，无 DeepSeek 请求、无 API Key 使用 |

### 1.3 未完成事项与影响

| 编号 | 未完成项 | 原因 | 对毕业设计交付的影响 | 后续授权 |
| --- | --- | --- | --- | --- |
| C1 | 生产内部 Token 验证 | deploy/.env 属于安全策略保护文件，读取被 CC Safety Net 拦截；任务书禁止绕过 | 真实生产凭据配置未验证；验收环境使用随机临时 Token 证明鉴权逻辑与传递方式 | 需用户提供安全的 Token 注入方式或明确授权验证通道 |
| C2 | 真实知识语料/回答质量 | 原始语料未随仓库提供；不得伪造语料 | 检索机制、索引兼容性、引用结构可验证；回答内容为占位文本，不能作为内容质量结论 | 需要正式语料导入授权 |
| C3 | DeepSeek 真实调用 | 任务书默认不发起；未获得调用成本/数据范围/凭据授权 | AI 问答为 mock；真实模型链路仍 NOT VERIFIED | 单独授权 |
| C4 | Rerank 启用路径 | 现有配置默认关闭 rerank（CPU 成本原因）；模型目录只读挂载但未加载 | 当前默认路径（FAISS+BM25+RRF）已验证；rerank 分支未验证 | 后续阶段 |
| C5 | 浏览器 UI 视觉/交互 | 无浏览器自动化授权；Web 只验证 HTTP 可达与 API 代理 | 后端与 API 契约可用；前端视觉与交互仍 NOT VERIFIED | PHASE27 授权 |
| C6 | 长稳压测 | 任务书明确不进行压力测试 | 仅短时资源采样 | 后续阶段 |
| C7 | MySQL/Redis 宿主端口暴露 | 现状 Compose 按设计发布 3306/6379 到宿主端口（本阶段用 13306/16379 避让本地实例） | 部署加固建议：生产环境绑定 127.0.0.1 或防火墙限制；本阶段未修改冻结 Compose | 部署阶段决策 |

### 1.4 与 PHASE29 遗留问题的关系

| PHASE29 遗留项 | PHASE30 处理结果 |
| --- | --- |
| G5-R1 Legacy 降级 NOT VERIFIED（p26 镜像早于 PHASE28 修复） | **已解决**：p30 镜像内 registry.py 哈希 105745F5D59D0A5AB8BCE7AE45F6774D42273E11E13E72149F230135F63C3B42 与工作树一致，Legacy 索引经 Hybrid 端点返回 indexKind=vector 且不再 503 |
| G4 生产 Token 未验证 | 仍未解决，标记 C1；验收环境以随机临时 Token 验证鉴权逻辑，未冒充生产 Token |
| G6 真实 Go API 联调未执行（p26 依赖 MySQL） | **已解决**：MySQL/Redis/API/RAG 全栈真实启动，Go API 经真实 HTTP 调用 RAG Hybrid 成功 |

### 1.5 结论矩阵

| 验收项 | 状态 | 证据章节 |
| --- | --- | --- |
| 六服务拓扑 | PASS | §2 |
| 长期服务健康 | PASS（5/5 healthy） | §2、§17 |
| migrate 一次性任务 | PASS（ExitCode=0，version=6，dirty=0） | §6 |
| MySQL 连接与持久化 | PASS | §6、§18 |
| Redis 地址/DB/安全 | PASS（DB1=1，DB0=0 keys，DB15=0，无 AUTH、无 FLUSH） | §7 |
| RAG 索引/模型只读挂载 | PASS（RW=false 且容器内写失败） | §8 |
| 12 个索引加载 | PASS（12/12，200，checksum 与 DB 期望一致） | §9 |
| Hybrid 双通道检索 | PASS | §10 |
| Legacy 降级 | PASS（indexKind=vector、bm25 字段 null、无 503） | §11 |
| 生产 Token | NOT VERIFIED | §12 |
| Go API ↔ RAG 真实联调 | PASS（含错误映射 70008/503） | §13 |
| Web ↔ API 联调 | PASS（HTTP 层） | §14 |
| 核心健康管理功能 | PASS（认证、健康档案/记录、运动配置、知识问答） | §15 |
| AI 外部调用 | 未执行（mock） | §16 |
| 数据保护 | PASS（索引/模型哈希一致，DB 无破坏） | §18、§19 |
| Git 工作区 | PASS（HEAD 未变，仅新增本报告） | §20 |
| 真实语料/回答质量 | NOT VERIFIED | §21 |
| PHASE16 relevance gate | 仍 BLOCKED（独立问题） | §21 |

## 2. 六服务 Compose 拓扑及实际运行状态

### 2.1 冻结拓扑与实际服务

项目名 ai-health；网络 ai-health_default；数据卷 ai-health_mysql-data、ai-health_redis-data。使用 docker compose v5.1.1；Docker Engine 29.3.1（linux/amd64），Docker Desktop 4.67.0。

| 服务 | 镜像 | 容器 | 职责 | 依赖 | 实际状态 |
| --- | --- | --- | --- | --- | --- |
| mysql | mysql:8.0 | aihealth-mysql | MySQL 8.0，utf8mb4_0900_ai_ci，TZ=Asia/Shanghai，持久化卷 | 无 | running / healthy |
| redis | redis:7-alpine | aihealth-redis | Redis 7，appendonly yes，无 AUTH，持久化卷 | 无 | running / healthy |
| migrate | migrate/migrate:v4.17.1 | aihealth-migrate | 一次性执行 backend/migrations up | mysql healthy | exited / ExitCode=0 |
| api | ai-health-api:latest → aihealth-api:p30 | aihealth-api | Go API，连接 MySQL/Redis/RAG | migrate completed、redis healthy | running / healthy |
| rag | ai-health-rag:latest → aihealth-rag:p30 | aihealth-rag | Python RAG sidecar，FAISS+BM25 | api healthy | running / healthy |
| web | ai-health-web:latest → aihealth-web:p30 | aihealth-web | nginx 静态站点 + /api 反向代理 | api | running / healthy |

### 2.2 运行状态实测（最终状态）

```
aihealth-api     running  healthy  0.0.0.0:18080->8080/tcp
aihealth-mysql   running  healthy  0.0.0.0:13306->3306/tcp
aihealth-rag     running  healthy  18082/tcp（未发布宿主端口）
aihealth-redis   running  healthy  0.0.0.0:16379->6379/tcp
aihealth-web     running  healthy  0.0.0.0:18081->8080/tcp
aihealth-migrate exited   ExitCode=0  （一次性任务，完成后未长期运行）
```

- 五个长期服务全部 healthy；migrate 为 Exited(0)；所有容器 RestartCount=0。
- RAG 的 18082 未发布到宿主，仅通过 ai-health_default 内部网络访问（符合冻结设计）。
- web 的 nginx.conf 只读挂载；监控/代理配置未修改。

### 2.3 端口与本地环境避让

宿主 3306 已被本地 mysqld 占用、6379 已被本地 redis-server 占用，因此验收使用仓库外临时 env-file 覆盖 MYSQL_PORT=13306、REDIS_PORT=16379、API_PORT=18080、WEB_PORT=18081；未修改 deploy/docker-compose.yml，也未停止本地实例。生产部署按默认端口由 Compose 使用。

### 2.4 服务启动顺序

mysql（healthy）→ migrate（service_completed_successfully）→ redis（healthy）→ api（healthy）→ rag（depends_on api healthy）→ web（depends_on api）。启动日志显示无启动竞态：migrate 在 api 之前完成，RAG 在 api healthy 后启动。

## 3. 镜像清单与构建结果

### 3.1 本阶段 p30 镜像

| 标签 | Image ID（完整） | 平台 | 精确大小 | 配置 User | 创建时间（UTC） |
| --- | --- | --- | --- | --- | --- |
| aihealth-rag:p30（别名 ai-health-rag:latest） | sha256:6615737b6e0084d17b2f61ba514acd73364a6bedfd9d7fbabb43879944c49292 | linux/amd64 | 163,685,287 B（显示 657MB） | appuser | 2026-11-27T15:57:47.447Z |
| aihealth-api:p30（别名 ai-health-api:latest） | sha256:c703d87c0f26e422992f581e7c9643cff3d2b88e2f42e103b71c820d6c165cc6 | linux/amd64 | 17,085,287 B（显示 60.8MB） | app | 2026-11-27T13:16:39.548Z（命中缓存层） |
| aihealth-web:p30（别名 ai-health-web:latest） | sha256:e60f4a5acb0b60f9541f7484d42ec897b53cd63b28476f7478b60ffa7d811ba1 | linux/amd64 | 21,916,182 B（显示 78MB） | nginx | 2026-11-27T13:22:39.448Z（命中缓存层） |

基础服务镜像（拉取，未修改）：mysql:8.0 = 7dcddc01f13b（1.1GB）、redis:7-alpine = 7f7d30b7fdd0（58.5MB）、migrate/migrate:v4.17.1 = de154de4b7f9（83MB）。

保留的历史镜像：aihealth-rag:p26 = b5dc39361e14（657MB）、aihealth-rag:p25 = dd6ba397116f（658MB）、aihealth-api:p21 = ba47a304d958、aihealth-web:p21 = 77ca54ab0b53、aihealth-web:p20 = 931aa5d29903；均未删除、未覆盖。

### 3.2 构建方式与输入

- RAG、API、Web 均使用项目既有 Dockerfile（rag/Dockerfile、backend/Dockerfile、frontend/Dockerfile），未修改项目内任何 Dockerfile。
- RAG 使用仓库外临时 Dockerfile 副本 C:\Users\32951\AppData\Local\Temp\p30\Dockerfile.p30，SHA-256 = BD1DF5612A7EE48D3C25A368EE792ACE7F1FABDAD42E92063F43B40FD362F1C0；与仓库 rag/Dockerfile（SHA-256 76EA6FE12D3821F190B47E9497C43BA7D65ECE2BEB1232CDFEF4B5B14D83824E）唯一差异为第 18 行 pip install 增加清华 PyPI 镜像 -i https://pypi.tuna.tsinghua.edu.cn/simple，其余语义逐行一致。
- 构建命令使用 --platform linux/amd64，未将模型、正式索引、.env 纳入构建上下文（.dockerignore 生效；RAG 构建上下文不含 rag/data）。
- 构建耗时：三个镜像复用既有构建缓存，RAG 日志最后写入 2026-11-27T15:57:48.071Z、API 15:57:47.793Z、Web 15:57:54.407Z；BuildKit 最终导出步骤 0.1–0.4s。本次为缓存命中后的增量构建，完整冷构建耗时未单独计时（PHASE26-R1 已记录首次冷构建）。
- 构建日志：C:\Users\32951\AppData\Local\Temp\p30\rag-p30-build.log（2,311 B）、api-p30-build.log（2,534 B）、web-p30-build.log（2,564 B）。

## 4. p30 镜像包含 PHASE28 修复的证据

### 4.1 镜像内实际文件哈希

| 文件 | p30 镜像内 SHA-256 | 工作树 SHA-256 | 结论 |
| --- | --- | --- | --- |
| rag/app/index/registry.py | 105745F5D59D0A5AB8BCE7AE45F6774D42273E11E13E72149F230135F63C3B42（10788 B） | 同值（10788 B） | 逐字节一致，含 PHASE28 修复 |
| rag/app/index/artifacts.py | 51849A85B492954AD9E54B94CBCB3BF6C3985A3FD2650B2E6FD04F5600E03B19 | 同值 | 一致 |
| rag/app/main.py | E7AE37752E52DB8F09BC744D7E178AABD6B61F19FFA73F297DCFAA13F9614163 | 同值 | 一致 |

p30 镜像内 registry.py 包含 PHASE28 的 legacy 降级实现：`return "hybrid" if self._bm25 is not None else "vector"`、legacy 说明文本、以及“active 索引版本 %s 为纯向量（legacy）索引，hybrid 检索降级为向量单路 RRF；indexKind=vector”。p26 镜像内同文件为 6BBB797C8DF58A85700476F2060133E0727BD0A2D090B861134FF4FE7FE47490（9890 B，旧代码）。

### 4.2 不是旧镜像冒充

- p30 Image ID 6615737b6e00… 与 p26 b5dc39361e14… 不同；p30 创建时间为 2026-11-27T15:57:47Z，晚于 PHASE28 修复与 PHASE29 验收。
- 运行中的 aihealth-rag 容器 Image=sha256:6615737b6e00…（不是 p26），因此 Legacy 降级行为来自 p30 镜像。

## 5. Compose 配置验证结果

| 检查项 | 结果 | 证据 |
| --- | --- | --- |
| 配置可解析 | PASS（docker compose config -q 退出码 0，使用仓库外测试 env-file） | 命令记录；无 env-file 时会因必填 RAG_INTERNAL_TOKEN 缺失而失败（预期保护） |
| 六服务存在 | PASS | --services 输出 redis、mysql、migrate、api、web、rag |
| 服务职责符合冻结设计 | PASS | Go API 与 Python RAG 分离；六服务拓扑未变 |
| 依赖关系 | PASS | mysql healthy → migrate completed → redis healthy → api → rag；web 依赖 api |
| 内部网络 | PASS | Services 均连接 ai-health_default；RAG 仅内部 18082 |
| MySQL 持久化 | PASS | 卷 ai-health_mysql-data:/var/lib/mysql（RW） |
| Redis 地址/DB | PASS（验收） | 容器 AIH_REDIS_ADDR=redis:6379；DB 由仓库外临时 config 覆盖为 1，避免写业务 DB0 |
| RAG 模型/索引挂载 | PASS | ../rag/data/models 与 ../rag/data/indexes 均 :ro，RW=false |
| API-RAG 内部地址 | PASS | AIH_RAG_BASE_URL=http://rag:18082 |
| 内部 Token 传递 | PASS（逻辑） | 通过 compose 环境变量注入；未写入镜像；见 §12 |
| Web→API 路径 | PASS | nginx location /api/ proxy_pass http://api:8080 |
| 健康检查 | PASS | 五长期服务均 healthy；healthcheck 配置未修改 |
| 启动顺序竞态 | PASS | 未发现竞态错误；migrate 完成后 api 启动，rag 等 api healthy |

验收使用了仓库外 Compose 覆盖文件 compose.p30-db1.yml（api 服务挂载临时 config，仅 redis.db=1）与临时 env-file（端口、随机 Token、mock provider）。冻结的 deploy/docker-compose.yml 与 deploy/nginx.conf 未修改（SHA-256 见 §20）。

## 6. MySQL 连接、数据持久化及 Migration 结果

### 6.1 连接与初始化

| 检查项 | 结果 | 证据 |
| --- | --- | --- |
| 容器启动 | PASS：aihealth-mysql running / healthy | docker ps |
| 数据卷 | ai-health_mysql-data:/var/lib/mysql（首次启动为空卷，本阶段新建，非既有业务数据卷） | docker inspect / volume ls |
| 字符集 | utf8mb4 / utf8mb4_0900_ai_ci，default-time-zone=+08:00 | compose 配置 + 连接成功 |
| 连接 | PASS：api 用 aihealth 账号连接 ai_health 成功（healthz 200，业务 API 正常） | api 日志 / 业务请求 |
| Migration | PASS：migrate 一次性任务 ExitCode=0，schema_migrations version=6 dirty=0 | migrate 日志 / SQL 查询 |
| 表数量 | 20 张业务表（含 knowledge_document、knowledge_chunk、knowledge_index_version 等） | information_schema 查询 |

### 6.2 Migration 执行

migrate 容器 aihealth-migrate 为一次性任务，第一次启动时按版本顺序执行 000001_init、000002_seed、000003_rbac_permissions、000004_sport_recommendation、000005_knowledge_base、000006_sport_recommendation_draft，全部成功；日志显示 1/u 至 6/u 依次完成，无错误。后续重复 compose up 时 migrate 再次运行，日志为 no change（幂等），仍 ExitCode=0，未执行破坏性操作。

Migration 文件未做任何修改（与 PHASE30 基线哈希一致）；执行前已静态复查 6 个 up 文件：仅 CREATE TABLE / INSERT seed / ADD COLUMN（000006 的 ALTER 为 ADD COLUMN），grep 到的 DROP/DELETE 均为 ON DELETE CASCADE 或注释，不存在未授权的数据破坏语句。

### 6.3 数据持久化验证

| 检查项 | 重启前 | 重启后 | 结论 |
| --- | --- | --- | --- |
| mysql schema version | 6 / dirty=0 | 6 / dirty=0 | 保留 |
| sys_user | 2 | 2 | 保留 |
| health_record | 2 | 2 | 保留 |
| knowledge_document | 4 | 4 | 保留 |
| knowledge_chunk | 12 | 12 | 保留 |
| knowledge_index_version | id=4 active（legacy checksum 7c0e8a8c…c2df7e） | 同 | 保留 |
| 容器 health | healthy | restart 后 8.6s healthy | PASS |

重启方式为 docker restart aihealth-mysql（未删除卷、未重建容器），api 在 mysql 重启期间保持运行并在恢复后继续正常服务。本阶段从未执行删除数据库、清空数据、重建卷或修改 Schema 的操作。

## 7. Redis 地址、DB 编号和安全检查结果

### 7.1 地址与配置

| 检查项 | 结果 |
| --- | --- |
| 容器 | aihealth-redis running / healthy，redis:7-alpine，appendonly yes（AOF 持久化） |
| 网络地址 | 服务名 redis:6379（api 通过 AIH_REDIS_ADDR=redis:6379 连接） |
| AUTH | 无（未设置密码，符合冻结设计；未新增 requirepass） |
| DB 使用 | DB0：保留既有业务用途；DB1：测试后端；DB15：不使用 |
| 实际 keyspace | DB0 keys=0；DB1 keys=27；DB15 keys=0（INFO keyspace 仅 db1） |
| 持久化 | redis-data 卷；docker restart 后 7.9s healthy，DB1 的 27 个 key 全部保留 |

### 7.2 安全与 DB 选择

- 本阶段未执行 FLUSHDB / FLUSHALL，未清理任何 DB，未设置 AUTH 密码，未使用 DB15。
- 项目默认 config.yaml 的 redis.db 为 0，且 backend/internal/config/config.go 的显式环境变量覆盖列表中没有 AIH_REDIS_DB；为满足“测试后端专用 DB1、不得写业务 DB0”的要求，使用仓库外临时配置 p30_config_db1.yaml（仅将 redis.db 从 0 改为 1）通过 Compose 覆盖只读挂载到 api 容器。该文件位于 C:\Users\32951\AppData\Local\Temp\p30，未写入仓库，未修改项目配置文件。
- 因此验收期间 api 实际连接 DB1；DB0 全程 0 个 key，未发生误写。
- 遗留风险：真实生产部署若沿用 compose 默认（无 override），api 将连接 DB0（项目当前既有设计）；这是既有配置约定而非本阶段缺陷，记录于 §21 风险。

## 8. RAG 模型和索引只读挂载证据

### 8.1 挂载配置与实测

| 挂载 | 源（宿主） | 目标（容器） | Mode | RW | 结论 |
| --- | --- | --- | --- | --- | --- |
| 模型 | D:\...\rag\data\models | /app/data/models | ro | false | 只读 |
| 索引 | D:\...\rag\data\indexes（最终规范状态） | /app/data/indexes | ro | false | 只读 |

容器内实测：touch /app/data/indexes/public/1/__p30_write_test 返回 Read-only file system；touch /app/data/models/__p30_write_test 同样失败；之后确认探针文件不存在。docker inspect 显示 Mounts 的 RW=false、Mode=ro。

### 8.2 RAG 容器与端口

| 检查项 | 结果 |
| --- | --- |
| 容器 | aihealth-rag running / healthy，Image=sha256:6615737b6e00…（p30） |
| Healthcheck | 通过；/health 200 返回 status=ok、service=ai-health-rag-sidecar、version=0.1.0、python=3.12.16 |
| 用户 | appuser（UID/GID 10001），非 root |
| 端口 | 18082/tcp 仅容器内部，未发布到宿主（docker ps 无 0.0.0.0:18082） |
| 启动日志 | jieba 加载、embedding 模型 BAAI/bge-small-zh-v1.5（dimension=512）、uvicorn 启动、无 Traceback/FATAL |
| 镜像内容 | rootfs 中无 /app/data、无 faiss/bm25/id_map/manifest、无 .env；模型与索引只来自运行时挂载 |

### 8.3 索引家族切换方式（验收手段）

项目默认 rag/data/indexes 只含 4 个 legacy 纯向量版本；8 个 hybrid 版本位于 indexes-step3b / indexes-step3c / indexes-step4 / indexes-step4fix。为验证全部 12 个索引，本阶段使用仓库外 Compose 覆盖文件（compose.p30-<family>-index.yml），仅将 rag 服务的 ../rag/data/indexes 挂载源替换为对应家族目录，其余配置不变，仍为 :ro；每次切换后重建 rag 容器并确认 RW=false。验收结束后恢复基础 Compose 挂载（rag/data/indexes）。未修改 deploy/docker-compose.yml，未修改、移动或重建任何索引目录。

## 9. 12 个索引实际加载及 checksum 结果

### 9.1 加载方法

对每个索引：用该家族 manifest 的 checksum 作为 MySQL knowledge_index_version.checksum，并用其 id_map.json 生成 knowledge_document / knowledge_chunk 验收夹具（真实 documentId、documentVersion、contentHash、chunkCount；正文为占位文本），使 DB 约束与索引产物严格一致；随后在 RAG 容器内用 Python 探针调用 POST /internal/v1/retrieval/hybrid（携带内部 Token），确认返回 200 且 indexKind/fingerprintStatus/candidateCount 与产物一致。这是真实 RAG 进程、真实 FAISS/BM25 文件加载、真实 HTTP 检索，不是静态推断；但由于正文为占位文本，结果不代表正式知识语料质量。

### 9.2 12 索引结果表

| 索引家族/版本 | manifest indexKind | chunkCount | manifest/DB checksum | 运行时 indexKind | fingerprintStatus | candidateCount | returned | rejectedCount | HTTP |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| step4fix/public/1 | hybrid | 15 | 4f751774f9988ae0981f5d6432454192a5c1a5ef18eef06457ce9e1a9515ea42 | hybrid | verified | 15 | 5 | 0 | 200 |
| step4/public/1 | hybrid | 15 | 53634b614993b4de8f051dad7f297e9d894ea495eb68306b896316505e84eedf | hybrid | verified | 15 | 5 | 0 | 200 |
| step3c/public/1 | hybrid | 15 | ec3ddce5ba5bd70ffe0070b877e382dfd7aaeef89575c2c7df5a85c93964b284 | hybrid | verified | 15 | 5 | 0 | 200 |
| step3c/public/2 | hybrid | 30 | b63ed3161b308df709bb2968b0249baf9eb020e2dd9270badaf2edb994bb799f | hybrid | verified | 30 | 5 | 0 | 200 |
| step3b/public/3 | hybrid | 12 | 4840eff1dd1b961908193bcca1bd7e7779cfbda1392055d8ad5347001af546e4 | hybrid | verified | 12 | 5 | 0 | 200 |
| step3b/public/4 | hybrid | 15 | e150d506f24f6d021492c88c0969c2f231b7d708fc12d4c667170c0ccb7805d9 | hybrid | verified | 15 | 5 | 0 | 200 |
| step3b/public/5 | hybrid | 15 | 44fa92fe2a9f10767fc225594701cf2bbced88de6ab8a62c4abcbb6ca94d9325 | hybrid | verified | 15 | 5 | 0 | 200 |
| step3b/public/6 | hybrid | 12 | f4da1abef77e4e6201a684e9193579475676e45f730350358f7f3d7eac3abf99 | hybrid | verified | 12 | 5 | 0 | 200 |
| indexes/public/1 | vector（缺省） | 12 | 59843e975e3594f1080cee915edb30717f398db5fe3363eea2f13de8b0223020 | vector | legacy | 12 | 5 | 0 | 200 |
| indexes/public/2 | vector（缺省） | 15 | 21944a5e6fc989c8ff216ad68f5f30178241fa7e79648322bfc86cdfa6503a6f | vector | legacy | 15 | 5 | 0 | 200 |
| indexes/public/3 | vector（缺省） | 15 | bb69ddbd9b29a3b52c9b772c29b6980e818514bedc84de12d535510e53a96610 | vector | legacy | 15 | 5 | 0 | 200 |
| indexes/public/4 | vector（缺省） | 12 | 7c0e8a8c2dbd3180e575af91eb5cc0d2af7b527eb616a0ac90799808f3c2df7e | vector | legacy | 12 | 5 | 0 | 200 |

### 9.3 结果说明

- 12/12 索引均在真实 RAG 进程中加载成功并通过 hybrid 端点返回 200；candidateCount 等于各自 chunkCount，说明 FAISS 与 BM25 文档集合一致（hybrid 家族）或向量通道完整（legacy 家族）。
- 8 个 hybrid 索引 fingerprintStatus=verified，说明 manifest fingerprint 与当前模型/预处理一致；4 个 legacy 索引 fingerprintStatus=legacy（manifest 无 fingerprint，代码按设计接受）。
- 所有 12 个版本 rejectedCount=0：MySQL 回表校验的 documentId / documentVersion / contentHash 与 id_map 完全一致，说明索引产物与 DB 语义可对齐。
- 首次 sweep 时 step3b/v3-v6 曾出现 3 条 rejected，原因是验收夹具未使用 id_map 中的 documentVersion；修正夹具后全部为 0，属于夹具构造问题，不是索引缺陷，已在证据 JSON 中保留两轮记录。
- 局限：文件确实被 FAISS/BM25 读取并参与检索，但本阶段不能据此宣称正式知识语料质量或 PHASE16 relevance 机制通过。

## 10. Hybrid 双通道检索结果

### 10.1 RAG 直连（真实 hybrid 索引 step4fix/public/1）

请求：POST /internal/v1/retrieval/hybrid，query=高血压 运动，topK=5（X-Internal-Token 为验收临时 Token，未打印）。

响应（200）：indexVersionId=1、indexKind=hybrid、fingerprintStatus=verified、candidateCount=15、returned=5、rejectedCount=0、rrfK=60、faissTopN=40、bm25TopN=40。

| chunkId | documentId | faissRank | faissScore | bm25Rank | bm25Score | rrfScore |
| --- | --- | --- | --- | --- | --- | --- |
| 12 | 4 | 1 | 0.72（每索引具体值见证据 JSON） | 1 | 4.442928 | 0.03278689 |
| 3 | 1 | 2 | — | 4 | 1.447919 | 0.03175403 |
| 2 | 3 | 3 | — | 3 | 1.537251 | 0.03174603 |
| 1 | 1 | 4 | — | 5 | 1.397175 | 0.03100962 |
| 4 | 2 | 7 | — | 6 | 1.067841 | 0.03007689 |

说明：5 条命中全部同时具备 FAISS 通道与 BM25 通道的排名和分数，RRF 融合（k=60）排序与两路排名一致；documentId、documentVersion、contentHash 与 id_map.json 逐条一致。具体 faissScore 完整数值见 C:\Users\32951\AppData\Local\Temp\p30\p30_hybrid_probe.json。

补充用例：

- /retrieval/vector（topK=3）→ 200，hits chunk12/3/2，rejectedCount=0，说明 FAISS 通道可独立工作。
- /retrieval/bm25 → 200，chunk12 bm25Rank=1（score 4.442928）、chunk11 rank=2（1.856298）、chunk2 rank=3（1.537251），说明 BM25 通道可独立工作。
- 无词元重合 query qwertyuiop123456 zzz → 200，返回 5 条 faissOnly 结果（bm25Rank/bm25Score 为 null，rrfScore 约 0.01639344 起），说明单路无 BM25 命中时融合逻辑不报错且如实标注空通道。

### 10.2 Go API 真实 HTTP 链路

| 入口 | 请求 | 结果 |
| --- | --- | --- |
| 公开聊天 | POST /api/v1/ai/chat（经 Web 18081 代理） | 200：evidenceStatus=cited、insufficientEvidence=false、model=mock-health-qa、retrieval.strategy=rrf、candidateCount=5、returnedCount=5、contextChunks=5、rerankUsed=false、indexVersionId=1；citations 2 条（chunk12/doc4、chunk3/doc1） |
| Agent 知识意图 | POST /api/v1/ai/agent/chat | 200：intent=KNOWLEDGE_QA；answer 内含同一 citations 与 retrieval；evidenceStatus=cited |
| 内部检索接口 | POST /internal/v1/knowledge/retrieval/search（正确内部 Token） | 200：mode=rrf、degraded=false、candidateCount=5、returned=5；items 5 条均为双通道（chunk12 faiss1/bm25 1/rrf 0.03278689；chunk3 faiss2/bm25 4；chunk2 faiss3/bm25 3；chunk1 faiss4/bm25 5；chunk4 faiss7/bm25 6），contentHash 与 id_map 一致 |

调用链静态依据：backend/internal/rag/client.go:34-38 仅定义 Hybrid/Rerank/Status 三个 RAG 路径；backend/internal/service/knowledge_retrieval_service.go:149-156 调用 s.searcher.Hybrid；backend/internal/service/ai_service.go:255-262 调用 retriever.Retrieve；backend/internal/handler/ai_handler.go:98-110 暴露公开 chat；backend/internal/pkg/response/response.go:41-51 输出 HTTP 状态与 code。本阶段没有使用任何 RAG vector 直连或 mock 桩替代 Go 侧调用。

## 11. Legacy 降级检索结果

### 11.1 RAG 直连（legacy 纯向量 indexes/public/1）

| 端点 | 结果 |
| --- | --- |
| POST /internal/v1/retrieval/vector | 200：hits chunk12 score 0.732129、chunk3 0.59853、chunk2 0.595316、chunk1 0.591307、chunk5 0.557814 |
| POST /internal/v1/retrieval/hybrid | 200：indexKind=vector、fingerprintStatus=legacy、candidateCount=12、returned=5、rejectedCount=0、rrfK=60、faissTopN=40、bm25TopN=40；hits 的 bm25Rank/bm25Score 均为 null，rrfScore 由单一向量通道计算（chunk12 0.01639344 起、按 faissRank 递减） |
| POST /internal/v1/retrieval/bm25 | 503：code=INDEX_UNAVAILABLE，message=当前 active 索引不含 BM25 产物，无法做关键词检索（该端点按设计不支持 legacy，属预期） |

### 11.2 Go API 真实 HTTP 链路（legacy 夹具，indexVersionId=1）

| 入口 | 结果 |
| --- | --- |
| 内部检索 /internal/v1/knowledge/retrieval/search | 200：mode=rrf、degraded=false、candidateCount=5、returned=5；items 的 bm25Rank 为 null、bm25Score 为 0、faissRank 有值 |
| 公开 /api/v1/ai/chat | 200：evidenceStatus=cited、citations 2；不再出现 PHASE29 的固定 503 INDEX_UNAVAILABLE |
| 最终规范状态（base 挂载 rag/data/indexes，DB active=indexes/public/4） | RAG hybrid 200：indexVersionId=4、indexKind=vector、fingerprintStatus=legacy、candidateCount=12、returned=5、rejectedCount=0；Go 内部检索 200、chat 200 |

### 11.3 结论与边界

- PHASE28 的 legacy 降级在 p30 镜像上真实生效：legacy 索引通过 Hybrid 端点返回 200，indexKind=vector，BM25 字段为 null，RRF 由向量单路计算，容器运行的是 p30（Image ID 6615737b6e00…），不是旧 p26。
- 这**不是完整 Hybrid 检索**：legacy 索引没有 BM25 通道，排序只依赖向量相似度；不得把它描述为已具备关键词检索能力。
- /retrieval/bm25 对 legacy 仍返回 503 属预期设计，不影响 Go 生产路径（Go 只调用 hybrid）。

## 12. 生产 Token 验证结果

### 12.1 结论

**生产内部 Token 验证：NOT VERIFIED。**

deploy 目录下不存在可安全读取的 .env（或读取被 DSH 安全策略 CC Safety Net 以 rule=secret.basename.env 阻断）。任务书 §4.3 与 §八明确要求不得绕过安全策略、不得把真实 .env 内容复制到报告、不得输出 Token，因此本阶段**未读取、未打印、未验证生产 Token**，也未用临时 Token 冒充生产配置。

### 12.2 已完成的等价验证（使用临时随机 Token）

验收使用 Node crypto 随机生成的 5 个测试密钥（32 字节 hex：MYSQL_ROOT_PASSWORD、MYSQL_PASSWORD、JWT_SECRET、RAG_INTERNAL_TOKEN、RAG_GO_INTERNAL_TOKEN），仅写入仓库外临时 env-file，从未输出到终端或日志，阶段结束仍保留在仓库外临时目录（未入库）。基于这些临时 Token 验证的鉴权行为：

| 方向 | 用例 | 结果 |
| --- | --- | --- |
| RAG /internal/* | 无 Token | 401 AUTH_FAILED，message=内部接口认证失败 |
| RAG /internal/* | 错误 Token | 401 AUTH_FAILED |
| RAG /internal/* | 正确 Token | 200（/retrieval/hybrid、/retrieval/vector、/rerank/status 均通过） |
| RAG /health | 无 Token | 200（健康检查按设计公开） |
| Go API /internal/* | 无 Token | HTTP 401，body.code=20001，message=内部接口认证失败 |
| Go API /internal/* | 错误 Token | HTTP 401，body.code=20001 |
| Go API /internal/* | 正确 Token | 200 |

### 12.3 Token 泄漏检查

| 检查项 | 结果 |
| --- | --- |
| api/rag 容器日志中 5 个测试密钥的出现次数 | 0 |
| 镜像内 .env 文件 | 无 |
| API 镜像内 config.yaml 的敏感字段（mysql.dsn、redis.password、jwt.secret、ai.api_key、rag.internal_token） | 均为空，未烘焙密钥 |
| 报告/日志/终端输出 | 未包含任何 Token 明文 |
| compose 传递方式 | 通过环境变量注入容器，未写入镜像或仓库文件 |

### 12.4 影响

鉴权逻辑、失败码、Token 传递机制已验证，但生产既有 Token 的具体值及其与 .env 的对应关系未验证。若生产 .env 配置错误（例如 RAG_GO_INTERNAL_TOKEN 与 AIH_INTERNAL_TOKEN 不一致），本阶段无法发现。此项列为 C1，需在获得安全注入方式后补验。

## 13. Go API 与 RAG 真实联调结果

### 13.1 真实调用链

公开 POST /api/v1/ai/chat → backend/internal/handler/ai_handler.go:98-110（response.Fail 处理错误）→ AIService.Chat（backend/internal/service/ai_service.go:249-267 调用 retriever.Retrieve）→ KnowledgeRetrievalService.Retrieve（backend/internal/service/knowledge_retrieval_service.go:149-156 调用 rag.Client.Hybrid）→ backend/internal/rag/client.go:172-181 POST http://rag:18082/internal/v1/retrieval/hybrid（X-Internal-Token 来自 AIH_RAG_INTERNAL_TOKEN）→ RAG /internal/v1/retrieval/hybrid → 返回 HybridResponse。

### 13.2 联调结果

| 场景 | 结果 |
| --- | --- |
| Hybrid 索引（step4fix） | Go 内部检索 200、chat 200、agent 知识意图 200；响应结构含 mode/strategy/candidateCount/returnedCount/contextChunks/rerankUsed/indexVersionId/citations，符合接口契约 |
| Legacy 索引（最终状态 v4） | Go 内部检索 200、chat 200；indexKind=vector 在 RAG 侧生效，Go 返回正常 rrf 结果，无 503 |
| RAG 不可达（docker stop aihealth-rag） | Go 内部检索 HTTP 503、code=70008、message=RAG 检索服务不可用；公开 chat 同样 503/70008；docker start 后恢复 200 |
| RAG 返回 INDEX_UNAVAILABLE（DB checksum 改为 64 个 0 后 restart rag） | RAG 侧 503 INDEX_UNAVAILABLE；Go 内部检索与 chat 均 503、code=70008、message=RAG 检索服务不可用；恢复正确 checksum 并 restart 后 200 |
| 超时映射 70009 | 未强制触发，NOT VERIFIED（静态路径存在：knowledge_retrieval_service.go:434-444 将 ErrTimeout/context.DeadlineExceeded 映射为 ErrRAGTimeout=70009/504） |

错误映射静态依据：backend/internal/service/knowledge_retrieval_service.go:434-444 mapHybridFailure（default 与 ErrUnavailable 均映射 ErrRAGUnavailable）；backend/internal/pkg/errcode/errcode.go:123-124 ErrRAGUnavailable={Code:70008, Msg:RAG 检索服务不可用, HTTPStatus:503}；backend/internal/pkg/response/response.go:41-51 将 errcode 的 HTTPStatus 输出为 HTTP 状态。本阶段实测结果与静态设计一致。

### 13.3 结论

Go API 与 RAG 已完成真实运行时联调：真实 Docker 网络、真实内部 Token 头、真实 Hybrid 端点、真实索引产物，不是桩或模拟。PHASE29 的 G6 遗留已解决。但生产 Token（C1）与超时 70009 分支未验证。

## 14. Web 与 API 联调结果

### 14.1 部署形态

Web 容器为 nginx:1.27-alpine，以 nginx 用户运行，监听 8080（宿主映射 18081）；deploy/nginx.conf 将 /api/ 反向代理到 http://api:8080，并透传 Host / X-Real-IP / X-Forwarded-For / X-Request-ID，proxy_buffering off，proxy_read_timeout 300s；/healthz 也代理到 api。Web 只读挂载 nginx.conf（RW=false）。

### 14.2 实测结果

| 检查项 | 结果 |
| --- | --- |
| GET http://127.0.0.1:18081/ | 200，静态首页长度 452 字节（Vue 构建产物 index.html） |
| GET /healthz（经 Web 代理） | 200（API 健康状态） |
| GET /api/v1/health/records（无认证） | 401（API 鉴权生效，代理正确透传） |
| POST /api/v1/auth/register（经 Web） | 200，code=0，返回用户 id=2 |
| POST /api/v1/auth/login（经 Web） | 200，返回 access/refresh 双 Token（未打印） |
| GET /api/v1/auth/me（经 Web，带 Token） | 200 |
| GET /api/v1/sport/types、PUT+GET /api/v1/sport/config | 200 |
| POST+GET /api/v1/health/profile、POST+GET /api/v1/health/records、GET /api/v1/health/summary、GET /api/v1/health/trends | 200 |
| POST /api/v1/ai/chat、/api/v1/ai/agent/chat（经 Web） | 200 |

未观察到代理 502/504、跨域错误或静态资源 404；同源代理路径下无 CORS 配置问题。Web 前端 JavaScript 执行、浏览器渲染与交互未验证（无浏览器自动化授权），列入 C5。

## 15. 核心健康管理功能测试结果

### 15.1 功能矩阵

| 功能 | 端点 | 结果 |
| --- | --- | --- |
| 用户注册 | POST /api/v1/auth/register | PASS（200，id=2） |
| 用户登录 | POST /api/v1/auth/login | PASS（200，双 Token） |
| 当前用户 | GET /api/v1/auth/me | PASS（200） |
| 健康档案写入/读取 | POST /api/v1/health/profile、GET /api/v1/health/profile | PASS（200，含 BMI 等字段） |
| 健康记录写入/列表 | POST /api/v1/health/records、GET /api/v1/health/records | PASS（200，total=1） |
| 健康摘要/趋势 | GET /api/v1/health/summary、GET /api/v1/health/trends?metric=systolicPressure | PASS（200） |
| 运动类型/配置 | GET /api/v1/sport/types、PUT+GET /api/v1/sport/config | PASS（200） |
| 知识问答 | POST /api/v1/ai/chat | PASS（200，citations 2，evidenceStatus=cited） |
| Agent 三意图 | POST /api/v1/ai/agent/chat | 部分 PASS（见 15.2） |
| 权限控制 | GET /health/records 无 Token；内部检索无/错 Token | PASS（401 / 401） |

### 15.2 Agent 三意图实测

| 输入 | 识别意图 | 结果 |
| --- | --- | --- |
| 高血压人群适合什么运动？ | KNOWLEDGE_QA | 200，answer 含 citations（2 条）与 retrieval（rrf，candidateCount=5） |
| 我最近血压有点高，该怎么办？ | CLARIFY | 200，needsClarification=true，clarification=请补充你想了解的健康问题 |
| 请给我一个适合初学者的运动建议 | SPORT_RECOMMENDATION | 200，consentRequired=true，dataCategories 列出运动目标/经验配置、健康档案与近 90 天记录、症状；因既有隐私同意门槛未继续生成推荐 |

三意图设计未修改；运动意图需用户同意的既有产品约束在运行时生效。本阶段未执行推荐生成与持久化（需同意后的完整链路，且不属于 Docker 集成验收核心目标）。

### 15.3 数据真实性声明

测试用户（p30user…）与健康数据由本阶段通过公开 API 创建；knowledge_document/knowledge_chunk/knowledge_index_version 为验收夹具，正文为占位文本（原始语料未随仓库提供），documentId/documentVersion/contentHash/chunkCount 与真实索引 id_map 一致。报告中未把占位内容描述为正式知识库内容。

## 16. AI 外部调用是否执行及原因

### 16.1 结论

**本阶段未发起任何真实 DeepSeek（或其他外部 AI）调用。**

依据：Compose / 临时 env-file 中 AI_PROVIDER=mock；运行期 API 日志显示 ai provider=mock；AI 回答 model=mock-health-qa，answer 前缀为“（离线 mock 提供方，未调用真实模型）根据知识库资料：”，usage 为 null；镜像中 config.yaml 的 ai.api_key 为空；验收期间未配置真实 API Key，未观察到对外 AI 网络请求。

### 16.2 原因与边界

- 任务书 §15 与 §八：真实模型调用不是本阶段默认必需项，且发起真实 DeepSeek 请求需要先确认调用成本、数据范围和凭据安全并单独授权；本阶段未获得该授权。
- mock 结果只用于验证 Go API 到 RAG 的检索、引用、证据状态与响应结构，**不能**作为真实模型回答质量或真实外部调用已通过的证据。
- 因此 AI 功能边界保持：仍为 DeepSeek 单一供应商设计（代码与配置未引入其他供应商），但真实 DeepSeek 链路列为 C3，NOT VERIFIED，需单独授权验证。



## 17. 容器健康检查、资源和稳定性结果

### 17.1 服务状态

| 服务 | 状态 | Healthcheck | RestartCount | 备注 |
| --- | --- | --- | --- | --- |
| aihealth-mysql | running / healthy | mysqladmin ping | 0 | 重启验证后恢复 healthy |
| aihealth-redis | running / healthy | redis-cli ping | 0 | 重启验证后恢复 healthy |
| aihealth-api | running / healthy | wget /healthz | 0 | 无崩溃重启 |
| aihealth-rag | running / healthy | python urllib /health | 0 | 多次重启验证均为 0 |
| aihealth-web | running / healthy | wget / | 0 | 静态站点与代理正常 |
| aihealth-migrate | exited / ExitCode=0 | 不适用（一次性任务） | 0 | 不属于长期服务 |

### 17.2 资源占用（docker stats --no-stream）

| 容器 | CPU | 内存 | PIDs |
| --- | --- | --- | --- |
| aihealth-mysql | 0.77% | 372.8 MiB | 45 |
| aihealth-rag | 0.15% | 246.6 MiB | 42 |
| aihealth-api | 0.00% | 12.91 MiB | 13 |
| aihealth-web | 0.00% | 11.51 MiB | 13 |
| aihealth-redis | 0.35% | 3.641 MiB | 6 |

### 17.3 日志与稳定性

- api 日志中 error 级别相关命中仅 2 条，均为本阶段**故意制造**的错误注入测试（检索失败场景）所记录的 INFO/WARN；不含 panic、FATAL、Traceback。
- rag 日志：jieba 加载、embedding 模型加载、uvicorn 启动、healthcheck 200；无 Traceback/FATAL。
- mysql/redis/web 日志无异常。
- 单次容器重启（mysql 8.6s、redis 7.9s、rag 多次）均自动恢复 healthy，业务请求在恢复后成功；未进行压力测试或长时间并发测试（按任务书要求）。

## 18. 数据持久化及安全验收结果

### 18.1 持久化

| 项目 | 结论 | 证据 |
| --- | --- | --- |
| MySQL 数据卷 | 命名卷 ai-health_mysql-data；重启后数据完整 | §6.3 |
| Redis 持久化 | appendonly yes + redis-data 卷；重启后 DB1 的 27 个 key 保留 | §7.1 |
| 容器重启不丢数据 | PASS（有限重启验证） | §6.3、§7.1 |
| 删除/重建卷 | 未执行（禁止） | §20 |

### 18.2 安全验收

| 检查项 | 结果 |
| --- | --- |
| 容器特权 | 全部 Privileged=false，无额外 CapAdd，未挂载 docker.sock |
| 非 root 运行 | api=app、rag=appuser（UID 10001）、web=nginx；mysql/redis 为镜像默认用户（未额外提权） |
| 网络隔离 | 业务容器均在 ai-health_default 内部网络；RAG 未发布宿主端口 |
| 只读挂载 | rag models/indexes、migrate /migrations、web nginx.conf、api /app/configs/config.yaml 均 RW=false |
| 镜像敏感文件 | 三个 p30 镜像 rootfs 扫描无 .env；API 镜像 config 敏感字段为空；RAG 镜像无模型/索引 |
| 构建上下文 | 模型与正式索引未进入构建上下文（.dockerignore 生效） |
| 宿主机端口暴露 | MySQL 13306、Redis 16379、API 18080、Web 18081 发布到 0.0.0.0（按 Compose 端口发布设计；验收因本地 3306/6379 占用改端口） |

遗留加固建议（C7）：生产部署应把 MySQL/Redis 端口绑定到 127.0.0.1 或通过防火墙限制，避免数据库端口暴露到宿主机所有网卡。本阶段未修改冻结的 Compose 拓扑。

## 19. 索引、模型和数据库数据保护结果

### 19.1 索引与模型

| 检查项 | 结果 |
| --- | --- |
| 12 个 rag/data/indexes 文件 SHA-256（阶段前后） | 12/12 匹配，bad=[] |
| 12 个 rag/data/models 文件大小（阶段前后） | 12/12 匹配，totalBytes=1,224,891,422 B |
| 关键模型哈希 | bge-small-zh-v1.5/model_optimized.onnx=1294EA4B…AAD38；tokenizer.json=48CEA5D4…8FAE26；bge-reranker-base/onnx/model.onnx=15B9A8C3…6D2B，均匹配 |
| 索引重建/覆盖/迁移 | 未执行；索引目录只读挂载；未运行 builder；未调用 /internal/v1/index/build |
| Embedding 模型替换 | 未执行；模型目录只读挂载 |
| 正式知识库内容修改 | 未修改既有正式文件；验收夹具写入的是本阶段新建的空 MySQL 数据库 |

### 19.2 源码与配置

5 个关键基线文件哈希与 PHASE30 起点一致：deploy/docker-compose.yml（0981E03D…1B7D）、rag/.dockerignore（A52926E6…D08F52E）、rag/Dockerfile（76EA6FE1…824E）、rag/requirements.txt（49F54776…C25FE）、rag/app/index/registry.py（105745F5…3B42）。未修改 Migration 文件、未修改 Go/RAG/Web 源码、未修改模型或索引。

### 19.3 数据库数据说明与保护

- 本阶段启动的 MySQL 使用全新空卷（首次创建），不存在既有用户业务数据，因此没有破坏既有生产数据。
- 为完成验收，本阶段向该空库写入了测试数据：2 个测试用户、健康档案/记录、知识库验收夹具（knowledge_document/knowledge_chunk/knowledge_index_version）以及少量运动配置；这些数据位于 Docker 卷 ai-health_mysql-data 中，属于验收数据，不是正式业务数据。
- 验证过程中曾临时修改 knowledge_index_version.checksum（改为 64 个 0）以触发 INDEX_UNAVAILABLE 错误路径，随后恢复为对应索引 manifest 的真实 checksum；该操作仅影响本阶段新建的验收数据库，未删除任何数据。
- 未执行 DROP DATABASE、TRUNCATE、DELETE 清理、Redis FLUSHDB/FLUSHALL、卷删除或数据卷重建。
- 如需清理验收数据或停止栈，需用户后续授权；本阶段结束时栈保持运行，临时 env-file 与测试密钥保存在仓库外。

## 20. Git 和工作区前后变化

### 20.1 Git 状态

| 指标 | 阶段开始（BEFORE） | 报告写入后（AFTER） | 变化 |
| --- | --- | --- | --- |
| 分支 | main | main | 无 |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 | ef7859d655683f63aad939193440bad2ac6e6aa4 | 无变化 |
| git status --porcelain | 235（60 modified + 175 untracked） | 236（60 modified + 176 untracked） | +1（仅新增本报告） |
| git status --porcelain -uall | 7,119（60 + 7,059） | 7,120（60 + 7,060） | +1（仅新增本报告） |

本阶段未执行任何 Git 写操作（未 add、commit、checkout、reset、restore、clean、stash、rebase、merge、worktree 操作）；未清理任何既有 dirty/untracked 文件；工作区中原有 60 个 modified 文件与 175 个既有 untracked 文件全部保留。唯一新增仓库文件为本报告。

### 20.2 项目文件与镜像保留

- 未修改项目内任何文件（Dockerfile、Compose、nginx.conf、Migration、Go/RAG/Web 源码、配置均与基线一致）。
- 临时文件全部位于仓库外 C:\Users\32951\AppData\Local\Temp\p30（见附录 A），未复制到仓库。
- 镜像保留：p30 新镜像、p26、p25、api:p21、web:p21、web:p20 均在；未删除任何既有镜像；未执行 prune。

## 21. 未验证事项、遗留风险和 PHASE16 状态

### 21.1 未验证事项

| 编号 | 未验证项 | 原因 | 影响 | 后续 |
| --- | --- | --- | --- | --- |
| C1 | 生产内部 Token 具体值及 .env 对应关系 | 安全策略阻止读取 .env，禁止绕过 | 生产凭据配置正确性未知；鉴权逻辑已用临时 Token 验证 | 需安全注入方式后补验 |
| C2 | 真实知识语料与回答质量 | 原始语料未随仓库提供 | 检索机制可验证；内容质量不可下结论 | 需正式语料导入授权 |
| C3 | 真实 DeepSeek 调用 | 未获授权，默认 mock | AI 回答为 mock，真实模型链路 NOT VERIFIED | 单独授权 |
| C4 | Rerank 启用路径 | 默认关闭 rerank | 当前默认链（Hybrid+RRF）已验证；rerank 分支未验证 | 后续阶段 |
| C5 | 浏览器 UI 渲染/交互 | 无浏览器自动化授权 | 前端仅 HTTP 可达与 API 代理已验证 | PHASE27 |
| C6 | 压力/长时间并发 | 任务书明确不做压测 | 稳定性仅短时采样 | 后续阶段 |
| C7 | MySQL/Redis 宿主端口暴露 | Compose 端口发布设计 + 本地端口避让 | 生产加固建议 | 部署阶段决策 |

### 21.2 其他风险与限制

1. 验收检索内容为占位文本（正文与正式语料无关），不能用于评估回答质量或 relevance。
2. 验收数据库为新建空卷并含测试数据；与生产数据无关，但清理需授权。
3. Redis DB1 是通过仓库外临时 config 覆盖实现的；项目默认配置仍为 DB0，这是既有设计，部署时需明确选择。
4. 超时错误码 70009 分支未实测（仅静态确认映射路径）。
5. 未执行真实浏览器端到端测试；Web 验证止于 HTTP/代理层。

### 21.3 PHASE16 relevance gate 状态

**PHASE16 证据相关性门控仍然 BLOCKED，本阶段未解决、未修改、未部分实现。** 本阶段未设计或修改 relevance threshold，未修改 Prompt，未把 BM25 分数当作 relevance 阈值，也未把 Legacy 向量降级或 Hybrid/RRF 结果描述为 relevance 机制已通过。BM25 缺失/兼容性属于索引产物与加载逻辑问题，与 PHASE16 的“缺乏经标注和校准的证据相关性判断机制”是两个独立问题，不能互相替代。

## 22. PHASE27 UI/UX 优化的前置条件

PHASE27 属于前端 UI/UX 优化，本阶段未执行、未评估视觉设计，也不自动开始。其前置条件：

1. 需要用户单独授权 PHASE27，并明确其范围（页面、交互、视觉规范）。
2. 必须在不改变冻结架构、不改 Compose 六服务拓扑、不改数据库 Schema/Migration 的前提下进行。
3. 需要真实的浏览器端验证能力（本阶段未使用浏览器自动化，Web 仅验证到 HTTP/代理层）。
4. 本阶段遗留的 C1（生产 Token）、C2（真实语料）、C3（真实 AI）不因 UI 优化而自动解决；若 PHASE27 需要展示真实 AI/知识回答，则应先明确这些项的处理方式或豁免范围。
5. PHASE16 relevance gate 仍是独立遗留项，不应被 UI 优化掩盖或声称已解决。

## 23. 报告大小、行数和 SHA-256

本节指标针对**本报告正文（第 1 行至 §22 最后一行的全部内容）**，在写入本节前实测：

| 指标 | 值 |
| --- | --- |
| 正文字节数 | 48484 B |
| 正文行数 | 598 行 |
| 正文 SHA-256 | 2CFF755DBE81DBA3F7C41A9CA26F716564802A480C2580A07524BC6B1687AF83 |

本节（§23）与附录 A–C 在正文指标之后写入，因此上表不含本节与附录；定稿后的完整文件大小、行数与 SHA-256 见本阶段执行回执与最终答复。报告不包含任何 Token、密码、API Key 或 .env 内容。

## 附录 A：临时证据文件清单（仓库外，未提交）

以下文件均在 C:\Users\32951\AppData\Local\Temp\p30\ 下，属于本阶段验收证据；其中 p30.env 与 p30_secrets.json 含随机生成的测试密钥（非生产凭据），未复制到仓库、未提交 Git：

| 文件 | 用途 |
| --- | --- |
| p30.env | 验收用临时环境变量（端口覆盖、随机测试密钥、AI_PROVIDER=mock） |
| p30_secrets.json | 上述随机测试密钥的本地副本（仅仓库外） |
| p30_baseline.json | 阶段开始时 Git 状态、索引/模型/源码哈希基线 |
| Dockerfile.p30 | RAG 临时 Dockerfile（仅 pip 加清华镜像；SHA 见 §3.2） |
| rag-p30-build.log、api-p30-build.log、web-p30-build.log | 三个镜像构建日志 |
| compose.p30-db1.yml、p30_config_db1.yaml | 临时 Compose 覆盖（api 挂载 redis.db=1 的临时 config） |
| compose.p30-step4fix-index.yml、compose.p30-step4-index.yml、compose.p30-step3c-index.yml、compose.p30-step3b-index.yml、compose.p30-indexes-index.yml | 索引家族切换用临时 Compose 覆盖（只读挂载） |
| p30_fixture_legacy.sql、p30_fixture_hybrid.sql | MySQL 验收夹具 SQL（真实 id_map 元数据 + 占位正文） |
| p30_rag_probe.py、p30_rag_probe2.py | RAG 容器内检索探针脚本（Token 从容器环境读取，不打印） |
| p30_http_run.json、p30_legacy_clean.json、p30_hybrid_probe.json、p30_hybrid_http.json | 业务 HTTP 与检索响应证据 |
| p30_error_mapping.json、p30_error_mapping2.json | Go-RAG 错误映射实测证据 |
| p30_index_sweep.json | 12 个索引逐版本加载/检索结果 |
| p30_persistence_mysql_redis.json | MySQL/Redis 重启持久化证据 |
| p30_final_state.json、p30_final_probes.json | 最终规范状态与最终检索/聊天证据 |
| p30_security.json | 容器安全、挂载、用户、端口检查证据 |
| p30_agent_intents.json | Agent 三意图实测证据 |
| p30_verify2.json、p30_report_facts.json | 收尾复核数据 |

## 附录 B：关键命令与未执行清单

### B.1 主要只读/运行命令（摘要）

- docker compose --env-file <临时env> -f deploy/docker-compose.yml config -q / --services / --images
- docker compose --env-file <临时env> -f deploy/docker-compose.yml -f <临时override> up -d --no-build
- docker ps / docker inspect / docker stats --no-stream / docker logs
- docker restart aihealth-mysql / aihealth-redis / aihealth-rag（有限重启验证）
- docker exec（RAG 容器内 python 探针、只读文件检查、touch 只读失败测试）
- 宿主 HTTP 请求：Web 18081、API 18080、内部检索接口（Token 来自临时 env，未打印）
- MySQL 只读/验收 SQL（migrations 状态、表数量、数据计数、夹具写入与 checksum 恢复）
- Redis INFO keyspace（只读；未执行 FLUSH）

### B.2 明确未执行的操作

| 禁止项 | 状态 |
| --- | --- |
| 修改 Schema / Migration 文件 | 未执行 |
| 删除/重建 MySQL 数据库或数据卷 | 未执行 |
| 清空 MySQL/Redis 数据、FLUSHDB/FLUSHALL | 未执行 |
| 设置 Redis AUTH 密码 | 未执行 |
| 重建/覆盖/迁移正式 FAISS 索引 | 未执行 |
| 替换 Embedding 模型、修改正式知识库 | 未执行 |
| 修改 Agent 三意图设计、引入其他 AI 供应商 | 未执行 |
| 修改 Compose 六服务拓扑、合并 Go/RAG | 未执行 |
| 删除 Docker 卷、prune（system/image/volume/network） | 未执行 |
| 清理用户工作区或缓存 | 未执行 |
| Git 写操作 | 未执行 |
| PHASE27 UI/UX 优化、PHASE16 relevance gate 处理 | 未执行 |
| 真实 DeepSeek/外部 AI 调用 | 未执行 |
| 将 mock/桩结果冒充真实业务证据 | 未发生（报告已明确标注 mock 与占位文本） |

## 附录 C：敏感信息处理

- 本阶段未读取、未输出 deploy/.env 或任何生产凭据；读取尝试被安全策略阻断后未绕过。
- 验收使用的 5 个随机测试密钥仅存在于仓库外临时 env-file 与临时证据目录，未进入 Git、未进入报告、未出现在容器日志（扫描命中 0）。
- 报告中出现的只是密钥的用途说明，不含任何 Token/密码明文；镜像与构建日志中无生产密钥。
