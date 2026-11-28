# 文档索引

| 文档 | 内容 |
| --- | --- |
| [api.md](./api.md) | 接口清单与鉴权约定 |
| [database.md](./database.md) | 19 张应用表与 entity/migration 的对应关系 |
| [architecture.md](./architecture.md) | 分层职责、依赖方向与关键决策 |
| [ai.md](./ai.md) | DeepSeek 接入、预算调用计数、Agent/RAG 状态、Prompt 与密钥安全 |
| [seed.md](./seed.md) | 开发演示数据：安全限制、dry-run、三个演示用户与复现方式 |
| [health-privacy.md](./health-privacy.md) | 健康数据隐私：日志、越权、缓存、AI 与备份风险 |
| [AI-CODE-MAP.md](./AI-CODE-MAP.md) | 项目代码地图、业务调用链与 DSH T0–T4 分层阅读规则（PHASE 18，静态基线） |
| [phase9-project-business-gaps-and-graduation-delivery-audit-report-2026-11-26.md](./phase9-project-business-gaps-and-graduation-delivery-audit-report-2026-11-26.md) | PHASE 9 静态业务缺口与交付盘点；运行时项目为 NOT VERIFIED，Docker/PHASE 8E 为 BLOCKED |
| [phase10-documentation-factual-alignment-report-2026-11-26.md](./phase10-documentation-factual-alignment-report-2026-11-26.md) | PHASE 10 文档事实修订记录与未解决事项 |
| [phase6-step0-rag-architecture-review.md](./phase6-step0-rag-architecture-review.md) | 第六阶段 RAG 总体架构与数据边界审查 |
| [phase6-step2-report.md](./phase6-step2-report.md) | 第六阶段 Step 2：RAG Sidecar 与知识导入接口的联调验收 |
| [phase6-step3a-report.md](./phase6-step3a-report.md) | 第六阶段 Step 3A：Embedding 向量化、FAISS 索引与向量检索的验收 |
| [phase6-step3b-report.md](./phase6-step3b-report.md) | 第六阶段 Step 3B：BM25 关键词检索与 RRF 混合检索的验收 |
| [phase6-step3b-closeout-report.md](./phase6-step3b-closeout-report.md) | Step 3B 收尾核查：凭据脱敏、Git 基线与表数量口径 |
| [phase6-step3c-report.md](./phase6-step3c-report.md) | 第六阶段 Step 3C：Cross-Encoder Rerank 重排序、降级策略与四方案评测 |
| [phase6-step4-report.md](./phase6-step4-report.md) | 第六阶段 Step 4：RAG + LLM 问答闭环的联调与评测验收 |
| [phase6-step4-fixes-report.md](./phase6-step4-fixes-report.md) | 第六阶段 Step 4 缺陷修复（H1 错误码映射 / H2 违规用药拦截 / H3 消息原子性） |
| [phase6-step4-archive-report.md](./phase6-step4-archive-report.md) | 第六阶段 Step 4 归档收尾：缺陷状态回填、验收记录与未解决问题清单 |
| [phase6-step5-preflight-review.md](./phase6-step5-preflight-review.md) | 第六阶段 Step 5 前置审查（修订版 v2.1）：真实 LLM 接入架构与链路、安全风险、S0–S6 分阶段任务书与分阶段授权门槛、六类评测指标与医疗安全结论边界 |
| [phase6-step5-s0-report.md](./phase6-step5-s0-report.md) | Step 5 S0：只读核对 Git 基线、工作区、环境变量与生效配置，整理六项待决策与基线冻结声明 |
| [phase6-step5-s1-report.md](./phase6-step5-s1-report.md) | Step 5 S1：密钥变量统一为 `AIH_AI_API_KEY`、旧名兼容回退与弃用告警、启动期密钥校验、值默认值下移、下线 `retrieval_candidate_k` |
| [phase6-step5-s2-report.md](./phase6-step5-s2-report.md) | Step 5 S2：Prompt 围栏防伪（正文/标题/来源/URL 的伪造标记 1:1 全角化），长度与截断行为不变 |
| [phase6-step5-s1s2-archive-report.md](./phase6-step5-s1s2-archive-report.md) | Step 5 S1/S2 归档与阶段状态登记：S1 通过、S2 通过、S3 未授权，冻结基线与一致性检查 |
| [phase6-step5-s3-plan.md](./phase6-step5-s3-plan.md) | Step 5 S3 执行计划（待授权）：10 条硬边界、零写库方案取舍、3–5 次连通性调用流程、中止条件与验收标准 |
| [phase6-step5-s3a-report.md](./phase6-step5-s3a-report.md) | Step 5 S3-A 最终验收报告（修订版 v2，含 R6 结论）：条件通过——23 个测试覆盖锁互斥/进程内并发/跨进程同时 Reserve/半行识别/崩溃后额度保留/水位前滚与回滚拦截；掉电持久性、Windows 目录 Sync、权限 ACL、-race 未验证；D1 已决策方案 A（待实现）、D2 未批准 |
| [phase6-step5-s3a-r6-report.md](./phase6-step5-s3a-r6-report.md) | Step 5 S3-A R6：两个独立进程同时 Reserve 的真实竞争与异常退出后额度保留测试报告（同一起跑门、limit=20；成功 20 次序号 1..20 无重、尝试窗重叠；A 预登记 3 次后 exit 3，B 仅得剩余 5 次） |
| [phase6-step5-s3a2-task.md](./phase6-step5-s3a2-task.md) | Step 5 S3-A2 任务书：D1 Fail-Closed 修复方案审查（六项交付、只写文档、三段式授权门槛） |
| [phase6-step5-s3a2-d1-design.md](./phase6-step5-s3a2-d1-design.md) | Step 5 S3-A2 D1 修改方案 v1（待审）：snapshot 与 AcceptRestore 两个判定点、状态矩阵、成对恢复与锚点流程、8 项新测试与 R6 影响评估 |
| [phase6-step5-s3a2-d1-impl-checklist.md](./phase6-step5-s3a2-d1-impl-checklist.md) | Step 5 S3-A2 D1 最终实施清单（待授权）：4 个 hunk 的精确位置与 diff 预算、错误包装、判定顺序、T1–T8 断言、回归与门禁、零写入保证、锚点核验重建流程、D3 排除 |
| [phase6-step5-s3a2-d1-report.md](./phase6-step5-s3a2-d1-report.md) | Step 5 S3-A2 D1 实施报告：H1–H4（+22/-1）+ T1–T8（+310/-0）、31 项测试与 R6 -count=5 全绿、两处偏差（测试 import、格式串折叠）、R2 人工恢复强制断言（2026-11-22 修订：used 为 reserved 条数、前缀按 jsonlBytes 字节区间、序号用 maxSeq+1；第二轮：R1/R2 的 Uc/Mc 期望值分离；callId 唯一性只约束 reserved、result 仅作引用）、D3 未动 |
| [phase6-step5-s3b-preflight-review.md](./phase6-step5-s3b-preflight-review.md) | Step 5 S3-B 前置审查（结论 NO-GO）：DeepSeek 配置项与 Key 加载优先级、Client 调用链路、计数器 Reserve/Complete 集成、失败与崩溃矩阵、HTTP/2 隐式重试（GOAWAY 场景最多 7 次）、token 与官方价格预算、llmprobe 独立程序设计、T1–T16 计划；4 项阻塞（Key 未配置、模型名 deepseek-chat 与官方 deepseek-flash/deepseek-v4-pro 冲突、预算未确认、隐式重试未消除且探针未实现） |
| [phase6-step5-s3b-implementation-report.md](./phase6-step5-s3b-implementation-report.md) | Step 5 S3-B 实施报告：llmprobe 独立探针（独立 Transport 禁 h2/环境代理/重定向/keep-alive、Reserve→单次 Generate→Complete、发送前最坏预算 $0.00153/次）、T1–T18 对照与 Fake Server 实际请求计数证据、22 项探针测试与 S3-A 31 项回归全绿；真实调用仍 NO-GO（thinking 已于 m04948 修复、Key 未配置、零真实请求） |
| [phase6-step5-s3b-thinking-fix-report.md](./phase6-step5-s3b-thinking-fix-report.md) | Step 5 S3-B 补充修复报告：`llm.Request` 新增可选 `Thinking *ThinkingConfig`、`openai.go` 序列化 `{"thinking":{"type":"disabled"}}`（nil 不发送、非法值发送前拒绝）、探针固定 disabled；抓包证据（disabled/enabled/nil 三态实际 JSON）、表驱动与探针测试、llm 20 + 探针 23 + S3-A 31 项全绿；未发真实请求、未 Git 写 |
| [phase6-step5-s3b-tokenizer-audit.md](./phase6-step5-s3b-tokenizer-audit.md) | Step 5 S3-B2：官方 deepseek_v4 Tokenizer 身份与哈希、字节级 BPE 结构、探针 token 实测（9/29/25）、20,000 条 fuzz 验证「tokens ≤ UTF-8 字节」、字符数估算的 3 token/字符反例、Go 集成四方案与字节域 fail-closed 上界（结论：有条件通过） |
| [phase6-step5-s3b-budget-audit.md](./phase6-step5-s3b-budget-audit.md) | Step 5 S3-B2：官方 USD/CNY 价格快照（峰时/空闲、cache hit/miss）、单次最坏 $0.00153（300 输入 + 1,200 输出）、首轮 5 次 $0.00765 ≤ $0.02、累计 200 次 $0.306 ≤ $0.50、usage 缺失与失败计费处理 |
| [phase6-step5-s3b-final-preflight.md](./phase6-step5-s3b-final-preflight.md) | Step 5 S3-B2 最终放行方案：结论 NO-GO——输入上限仍按字符数（非严格 token 上界）、Key 未配置、S3-C 未授权；逐项 PASS/FAIL 表与三步闭合条件、首调用 usage 复核要求 |
| [phase6-step5-s3b-token-gate-fix-report.md](./phase6-step5-s3b-token-gate-fix-report.md) | Step 5 S3-B2-FIX 输入上界修复报告：探针闸门由字符数改为 UTF-8 字节域上界 `64 + Σ(len(content)+32)`，校验前置于 Reserve，300 放行 / 301 拒绝且零请求零额度；探针 29 PASS + 1 SKIP、S3-A 31 PASS、R6 15 PASS，未发真实请求 |
| [phase6-step5-s3b3-final-preflight-report.md](./phase6-step5-s3b3-final-preflight-report.md) | Step 5 S3-B3 真实调用前最终安全核查报告（结论 NO-GO，阻塞性质已改变）：计数器三文件均不存在的空基线审计；跨盘空基线锚点已落盘并 SHA-256 双次复核一致（D:\ai_health_ops\s3b3_anchor\empty-baseline.json，951 字节，20 字段，`ab578d10…0787`）、备份目录已建但为空、隔离恢复演练因无对象未执行（NO-EXEC）；官方模型 DeepSeek-V4.1-Flash-1017 与峰时价格复核、thinking=disabled/300/1200/5/200/$0.02/$0.50/retry0 全部符合、预算与网络重试安全通过、B1/B2 闭合状态与首次真实调用后的补做要求 |
| [phase6-step5-s3c-001-execution-report.md](./phase6-step5-s3c-001-execution-report.md) | Step 5 S3-C-001 首次单次真实调用执行报告（结论 PASS）：唯一一次 deepseek-flash 调用成功、计数与水位一致、C 盘备份与 D 盘锚点 SHA-256 复核一致、隔离恢复演练 allOk=true、13 项验收通过；完成后强制停止，未授权第二次调用 |
| [phase6-step5-s3c-001-audit-addendum.md](./phase6-step5-s3c-001-audit-addendum.md) | S3-C-001 首次单次真实调用的审计补充说明，记录验证器源码留档、退出码证据和 latencyMs 输出三个保留事项，不替代原始执行报告。 |
| [phase6-step5-s3c-002-offline-verification-report.md](./phase6-step5-s3c-002-offline-verification-report.md) | S3-C-002 阶段 A/B/C 离线验证：验证器源码与 EXE 可追溯、退出码独立证据、llmprobe stdout latencyMs 修复、离线测试与构建结果，真实调用仍待单独授权。 |
| [phase6-step5-s3c-002-d-001-execution-report.md](./phase6-step5-s3c-002-d-001-execution-report.md) | S3-C-002-D-001 单次真实调用执行报告（结论 PASS）：唯一一次 deepseek-flash 调用成功（seq=2）、stdout 与 counter latencyMs 一致（1159）、父进程实际退出码 0、C 盘备份与 D 盘锚点 SHA-256 复核一致、隔离恢复演练 allOk=true；完成后强制停止，未授权第二次调用。 |
| [phase6-step5-s3c-002-acceptance-report.md](./phase6-step5-s3c-002-acceptance-report.md) | S3-C-002 阶段验收报告（结论 PASS 附保留项）：阶段 A/B/C 与 S3-C-002-D-001 逐项验收、单次真实调用证据链、6 项保留项与后续边界声明，不替代原始报告。 |
| [phase6-step5-s3d-001-preflight-review.md](./phase6-step5-s3d-001-preflight-review.md) | Step 5 S3-D-001 生产 AIService 接入前置审查报告（结论 GO，仅限制定下一阶段任务书）：生产调用链、Thinking FAIL、CallCounter 未接入、预算口径不兼容、健康上下文与用户隔离、Mock 隔离、测试副作用、离线测试设计、P0/P1/P2/INFO 风险分级；未发真实请求、未执行测试、未改源码。 |
| [phase6-step5-s3d-101-task.md](./phase6-step5-s3d-101-task.md) | Step 5 S3-D-101 任务书：生产请求参数单一构造、Thinking 强制 disabled、模型与 Base URL 白名单三元组（deepseek / deepseek-flash / https://api.deepseek.com/v1）启动期 fail-closed；Gate 0 待评审，未授权实施、未发真实请求、未改源码。 |


## 环境

| 组件 | 版本 | 备注 |
| --- | --- | --- |
| Go | 1.27.4 | `backend/go.mod` 声明 `go 1.27.4`；容器镜像 `golang:1.27-alpine` |
| Node.js | 22.x | 与 `frontend/Dockerfile` 的 `node:22-alpine` 一致 |
| MySQL / Redis | 8.0 / 7 | 由 `deploy/docker-compose.yml` 提供 |
| Docker Compose | v2 | 编排 api / web / mysql / redis / migrate |

Swagger 由 `swag init -g cmd/api/main.go -o docs` 生成，产物为 `docs/docs.go`、`docs/swagger.json`、`docs/swagger.yaml`。
生成后在 `cmd/api/main.go` 注册 `/swagger/*any` 路由即可访问 `http://127.0.0.1:8080/swagger/index.html`。
