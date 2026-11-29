# 智能健康管理平台

面向个人健康管理的毕业设计项目：健康档案、健康记录、运动建议与「问安」AI 健康助手。

本项目不是医疗器械，不提供诊断、处方或治疗建议；健康建议不能替代医生诊断。

## 1. 项目简介

智能健康管理平台是一个前后端分离的 Web 系统，围绕个人健康数据提供：

- 注册、登录与个人资料管理；
- 健康档案、健康记录、概览与 90 天趋势；
- 运动目标配置、规则风险评估、运动建议草案与建议历史；
- 问安离线知识问答：本地 RAG（FAISS + BM25 + RRF）+ 规则/模板回答，不调用本地大语言模型；
- 问安在线咨询：每注册账号终身累计最多 3 次，复用在线 Provider 与全局预算；当前运行 Provider 为 Mock；
- 引用来源、无证据拒答、个人健康数据逐次双授权；
- Docker Compose 六服务部署（web / api / rag / mysql / redis / migrate）。

## 2. 核心功能

| 模块 | 功能 |
| --- | --- |
| 账户与权限 | 注册、登录、刷新、退出；JWT + Redis 白名单；RBAC |
| 健康档案 | 档案建档/读取/编辑；档案与记录分离 |
| 健康记录 | 记录新增、列表、详情、编辑、删除；7 类指标 |
| 概览/趋势 | 最近指标、90 天趋势、来源标识 |
| 运动管理 | 配置、风险规则、建议草案、确认/丢弃、建议历史、运动知识库 |
| 问安离线 | 本地混合检索 + 相关性门控 + 模板答案 + 引用；无证据拒答 |
| 问安在线 | 每账号终身 3 次；单次 Generate；来源记录 |
| 历史会话 | 会话列表/新建/详情/消息/删除 |
| 知识库/RAG | 文档/切片/索引版本；FAISS + BM25 + RRF |
| 部署 | Docker Compose、Migration、健康检查、持久化卷 |

## 3. 技术栈

- 前端：Vue 3、TypeScript、Vite、Vue Router、Pinia、Element Plus、Axios
- 后端：Go 1.27、Gin、GORM、JWT
- 数据库：MySQL 8.0
- 缓存/会话：Redis 7
- RAG：Python 3.12、FastAPI、FAISS、BM25（jieba）、RRF；本地 embedding 模型 bge-small-zh-v1.5
- 部署：Docker Compose

## 4. 系统架构

    浏览器
      │
      ▼
    web: nginx（Vue SPA + /api 反向代理）
      │
      ▼
    api: Go / Gin
      ├── MySQL 8（业务数据与知识库元数据）
      ├── Redis 7（JWT 白名单、限流）
      └── rag: FastAPI（内部 18082；FAISS + BM25 + RRF）
            └── 本地索引与 embedding 模型（只读挂载）

在线咨询路径会经过在线 Provider；当前默认 Provider 为 Mock。离线问答不经过在线 Provider、在线额度或全局预算。

## 5. Docker 部署

准备 secret 目录（不要提交到仓库），按 deploy/README.md 生成：

    $env:AIH_SECRETS_DIR="<secrets-dir>"
    docker compose -f deploy/docker-compose.yml up -d

启动顺序：MySQL/Redis healthy → migrate 执行 000001–000007 → API → RAG/Web。RAG 不对外暴露 18082；索引/模型只读挂载；数据卷持久化。

## 6. 环境变量

- 后端敏感配置通过 *_FILE 只读文件注入，不写入环境明文。
- 前端仅使用公开构建变量，见 frontend/.env.example。
- 不要把真实 API Key、数据库密码、JWT Secret 或内部令牌写进仓库。
- 当前普通部署固定 provider=mock；真实在线 Provider 需要单独授权、Key 注入与验收。

## 7. 数据库 Migration

    cd backend
    go run ./cmd/migrate -path migrations -database "mysql://USER:PASSWORD@tcp(127.0.0.1:3306)/ai_health?multiStatements=true" up

Migration 000001–000007 包含基础表、RBAC、运动建议、知识库、运动草案、问安在线额度与回答来源列。

## 8. AI 问答说明

- 离线：本地知识库检索 → 相关性门控 → 模板组织答案 + 引用；不调用大模型，不占在线额度/全局预算；无可靠证据时明确拒答。
- 在线：每账号终身最多 3 次；条件 UPDATE 原子预占；单次 Generate；耗尽返回 60008；离线仍可用。
- 来源：新消息记录 answer_source（offline/online）；旧消息来源未记录时显示历史回答（来源未记录）。
- 当前状态：在线 Provider 为 Mock，真实 DeepSeek 调用尚未完成验收；Mock 回答会明确标注为演示。

## 9. 安全与隐私

- 身份只认 JWT uid；数据按用户隔离。
- 个人健康咨询需要读取授权 + 第三方发送授权两项同时为真；逐次授权、最小必要指标、历史正文脱敏。
- 公共知识问答不拼接个人数据；高危症状优先提示就医。
- Secret 不入仓；日志不输出 Key/Token；生产部署请自行配置 TLS、KMS 和备份。

## 10. 已知限制

- 真实 DeepSeek 调用未完成验收；当前在线 Provider 为 Mock。
- 物理断网未单独模拟，不能宣称已完成物理断网验收。
- 四篇历史知识文档的来源 URL 尚未核实；运动强度资料存在口径冲突，离线答案已做保守处理。
- 管理员前端未实现；部分移动端体验有限。
- 历史旧消息来源为 NULL。
- RAG 模型、FAISS/BM25 索引和知识库数据不随仓库发布；首次运行需在 rag/data 下准备本地模型与索引（该目录已被 .gitignore 排除）。
- 本项目为毕业设计/教学项目，不是生产医疗系统。

## 11. License

本项目采用 MIT License，详见 [LICENSE](LICENSE)。

---

技术文档：[docs/architecture.md](docs/architecture.md)、[docs/api.md](docs/api.md)、[docs/database.md](docs/database.md)、[docs/ai.md](docs/ai.md)、[docs/health-privacy.md](docs/health-privacy.md)。