# 第八阶段：全业务集成与 Docker 交付验收报告

- 日期：2026-11-26（Asia/Shanghai）
- Canonical Prompt：用户本轮提供的《第八阶段 Prompt：全业务集成与 Docker 交付验收》附件 `已粘贴的文本.txt`
- 基线：分支 `main`，HEAD `ef7859d655683f63aad939193440bad2ac6e6aa4`
- 结论：**BLOCKED**（当前环境无法构建后端镜像；冻结的预算文件挂载设计也未能从现有部署配置中确认）

## 状态摘要

| 范围 | 状态 | 证据/限制 |
|---|---|---|
| 前端生产构建 | PASS | `frontend` 下 `npm run build` 成功，退出码 0 |
| 后端 Go 编译/测试 | BLOCKED | Docker 镜像构建在 `go mod download` 阶段因连接 `proxy.golang.org` 被拒绝终止；编译未开始。未重试此前 Windows 临时目录失败路径 |
| Docker API 镜像 | BLOCKED | `docker build -t aihealth-api:phase8-check -f Dockerfile .` 退出码 1；依赖下载网络错误，镜像未生成 |
| Docker Compose 启动 | NOT VERIFIED | 未运行 `compose up`；Compose 使用固定容器名、默认端口及命名持久卷，直接运行会有碰撞/复用风险 |
| MySQL/Redis/迁移/健康检查 | NOT VERIFIED | 未启动服务、未连接数据库、未执行 Migration |
| 全业务 HTTP 集成/隔离/Agent 安全边界 | NOT VERIFIED | 未能运行后端测试或启动应用 |
| 数据库结构/Migration 变更 | 未发生 | 未执行数据库操作，未修改 Migration |
| DeepSeek/外部模型 | NOT VERIFIED | 未调用真实 API |

## 发现的部署阻塞

1. `backend/internal/ai/callcounter/epoch.go` 固定生产 Epoch 路径为 `/app/budget/epoch.json`；Compose 未见该文件的只读挂载，也未见 Ledger、Anchor、Watermark 和锁文件所在持久化目录挂载。按 `AGENTS.md` 中冻结规则，Epoch 只读、宿主机脚本为唯一写入者，状态文件由 API 身份按需写入。当前 UID/GID、挂载路径和管理脚本配置没有可靠证据，故未自行补路径或权限；API Docker 启动和权限验收受阻。
2. Compose 使用固定 `container_name`（`aihealth-*`）、默认端口（80/8080/3306/6379）及默认命名卷。当前 Docker 主机已存在名为 `kafka_demo_kafka_data` 的卷（无容器运行）。为避免卷与端口/容器名冲突或意外复用，不启动 Compose。
3. `deploy/docker-compose.yml` 的迁移任务通过 root 凭据运行 `migrate up`。只读检查未发现启动时 AutoMigrate；但隔离空库迁移未实际验证。

## 工作区与执行记录

- 执行前后分支和 HEAD 均为 `main` / `ef7859d655683f63aad939193440bad2ac6e6aa4`。
- 开始前工作区已有 50 个已跟踪修改项和大量未跟踪文件/目录（包括受保护的 `go_newcache/`）；未清理或覆盖这些内容。
- 本阶段仅新增本报告；未修改业务代码、部署配置或 Migration，未执行 Git 写操作。
- `docker version`：Docker Desktop 4.67.0，Linux Engine 29.3.1。
- Go：`go1.27.4 windows/amd64`；Node：`v24.14.1`；npm：`11.11.0`。
- 镜像构建过程加载约 503 MB build context；Dockerfile 的依赖下载阶段访问 `https://proxy.golang.org/github.com/bytedance/sonic/@v/v1.11.6.mod` 时网络连接被拒绝。未改用代理或镜像源。
- Docker 容器列表为空；Compose 未启动。Docker 卷列表中见既有 `kafka_demo_kafka_data`，未操作该卷。

## 交付判断

当前没有证据证明项目已达到全业务交付目标或具备实际 Docker 部署能力。未确认 P0/P1 业务漏洞；部署验收存在明确阻塞，但因后端编译/集成测试未启动，不能据此宣称无 P0/P1。前端构建通过仅证明前端类型检查和生产打包成功。

继续验收前的最小条件：在允许访问 Go 模块源的 Linux 构建环境完成后端镜像构建；提供已冻结预算文件和运行状态目录的权威宿主机路径、UID/GID 及脚本身份；再以隔离 Compose project、唯一容器名/端口和新测试卷执行迁移、启动、健康检查、核心接口、权限及重建持久化验收。不能用默认配置替代上述权限决策。
