# PHASE 8 UNBLOCK REPORT

- 日期：2026-11-26（Asia/Shanghai）
- 范围：第八阶段解除阻塞 Prompt；只读环境、权限与 Compose 核实
- 结论：**PARTIALLY READY**
- 基线/结束：分支 `main`，HEAD `ef7859d655683f63aad939193440bad2ac6e6aa4`
- Git status：开始和结束均 173 条状态项；未执行 Git 写操作。该状态包含已有修改和未跟踪成果，本报告为本次唯一新增文件。

## A. Go/Linux 环境与模块源

| 检查项 | 结果 | 证据 |
|---|---|---|
| Docker Linux Engine | 可用，但不等同于 Go 构建已通过 | Docker Desktop 4.67.0；Engine 29.3.1；`docker info` 显示 `OSType=linux Architecture=x86_64` |
| WSL Linux | 安装了 Ubuntu-24.04；当前不能从本机命令正常进入 | `wsl --list --verbose` 显示 Ubuntu-24.04 为 Running；`wsl -d Ubuntu-24.04` 返回 WSL localhost 通信错误，退出码 0 但实际命令没有进入发行版 |
| Windows Go | 存在 | `go version go1.27.4 windows/amd64`；不能作为 Linux 编译证据 |
| Linux Go 版本 | 未确认 | 没有可用 shell 进入现有 WSL；无运行中容器 |
| 当前 Go 模块代理 | `goproxy.cn`（只报告主机名，不输出凭据或完整配置） | `go env GOPROXY` 主机名提取 |
| 当前模块代理连通性 | PASS（仅网络探测） | 对 `https://goproxy.cn/github.com/bytedance/sonic/@v/v1.11.6.mod` 执行 `curl -I --max-time 12`，HTTP 200，curl 退出码 0 |
| Windows 模块缓存 | 目标模块文件已缓存 | `GOMODCACHE=C:\Users\32951\go\pkg\mod`；sonic v1.11.6 `.mod` 文件存在 |
| Linux/容器模块源连通性 | BLOCKED / 未确认 | 上轮获准镜像构建曾在 Docker 内连接 `proxy.golang.org` 被拒；当前没有运行容器可复测，且本 Prompt 禁止构建和启动容器 |
| 后端编译准备度 | PARTIAL | Windows 有 Go、缓存且当前代理可连；Linux Go 与容器网络当前未证实。网络探测不代表编译通过 |

## B. Epoch 与运行状态设计

| 项目 | 事实/状态 | 依据 |
|---|---|---|
| Epoch 容器路径 | 已确认 `/app/budget/epoch.json` | `backend/internal/ai/callcounter/epoch.go` 的 `ProductionEpochPath` |
| Epoch 宿主机路径 | `NEEDS_USER_CONFIRMATION` | 仓库部署文件没有权威路径记录 |
| Epoch Compose 只读挂载 | 未配置 | `deploy/docker-compose.yml` API 服务无 budget 挂载 |
| Epoch 唯一写入者脚本 | `NEEDS_USER_CONFIRMATION` | `rg --files` 未发现预算管理脚本；文档中也未找到宿主机脚本身份或路径 |
| Ledger 默认容器路径 | `data/llm-callcounter.jsonl`（相对 API 工作目录 `/app`，推定解析为 `/app/data/llm-callcounter.jsonl`，仍需以运行验证确认） | `backend/internal/bootstrap/app.go` 默认路径分支 |
| Ledger 可配置路径 | `AIH_AI_CALLCOUNTER_PATH` | 同文件；Epoch 路径不允许环境变量覆盖 |
| Anchor 路径 | `<ledger>.anchor.json` | `backend/internal/ai/callcounter/anchor.go` |
| Watermark 路径 | `<ledger>.watermark`；原子替换临时文件 `<watermark>.tmp` | `backend/internal/ai/callcounter/counter.go` |
| 锁文件路径 | 当前代码搜索未发现独立锁文件；计数器使用平台文件锁实现 | `backend/internal/ai/callcounter/counter.go`；Linux 锁文件/锁机制及运行身份仍需验收确认 |
| 持久化挂载 | 缺失 | Compose API 未挂载上述运行状态路径 |
| 容器 API UID/GID | 镜像定义 Linux UID 10001，GID 未明示/未验证 | `backend/Dockerfile` 创建 app 用户并 `USER app`；不能把它直接认作已批准部署映射 |
| 宿主机路径、UID/GID 映射、目录权限、脚本身份 | 均 `NEEDS_USER_CONFIRMATION` | 无权威部署记录；不得猜测 |

## C. Compose 隔离部署评估

已核实 `deploy/docker-compose.yml`：固定 Compose 名称 `ai-health`；服务有固定 `container_name`；默认发布 80/8080/3306/6379；MySQL 和 Redis 使用命名卷 `mysql-data`、`redis-data`；MySQL root/应用口令带默认值；API 使用业务账号连接 MySQL、Redis 以 `redis:6379` 连接；服务依赖 MySQL 健康后迁移、Redis 健康后 API；API 健康检查访问 `/healthz`；API Dockerfile 以 UID 10001 非 root 运行；无 Epoch/运行状态挂载。

没有运行 `docker compose up`，没有启动或停止容器，也没有创建/修改/删除卷。当前 Compose 不具备已证实的隔离部署条件：固定名称/默认端口可能冲突，命名卷可能复用项目卷，且预算状态挂载缺失。下次获授权的最小方案是指定独立 project name、唯一容器名称（或移除固定名称）、明确未占用的宿主机端口映射、独立全新测试数据卷，并按确认后的 Epoch/状态目录只读/读写挂载；在获授权前不生成或执行该配置。

迁移服务配置为 root 执行 `migrate up`。此处只核对配置，没有连接 MySQL 或执行迁移。

## D. 已确认事实与待确认参数

已确认：Linux Docker Engine 可用；当前 Windows Go 模块代理主机可访问；Windows 模块缓存有目标 `.mod` 文件；Epoch 固定容器路径、Ledger 默认容器路径、Anchor/Watermark 派生关系、API Dockerfile UID 10001；Compose 缺少预算状态挂载且包含固定名称/默认端口/命名卷。

`NEEDS_USER_CONFIRMATION`：

1. Epoch 宿主机绝对路径及只读挂载源。
2. Epoch 宿主机管理脚本的位置、唯一写入者身份及运行方式。
3. 运行状态宿主机绝对路径及持久化策略。
4. Ledger 是否固定在默认 `/app/data/llm-callcounter.jsonl`，或批准使用哪个 `AIH_AI_CALLCOUNTER_PATH`。
5. API 的部署 UID/GID 与宿主机/用户命名空间映射；镜像 UID 10001 是否适用于目标主机。
6. 状态目录和文件的属主、权限及重建后保持方式。
7. 隔离测试使用的端口与 project 名称（后续可由 Lead 只读核对占用后提出）。
8. 可用 Linux Go 工具链及容器内 Go 模块源连通性。

## E. 最小解除阻塞路径与授权边界

1. 提供或确认可用 Linux 构建执行环境；核实 Go 版本及其当前模块代理主机连通性，不改代理配置。
2. 在单独授权的后续阶段执行 Linux 后端编译和定向测试；此前网络探测不是编译证据。
3. 用户确认 Epoch/运行状态宿主机路径、唯一写入脚本身份、UID/GID 映射和权限语义。
4. 在单独授权的配置变更范围内，准备隔离 Compose 覆盖配置；本阶段不修改现有 Compose。
5. 分别取得镜像构建、容器启动、隔离测试数据库/Migration/测试数据操作授权后，执行完整 Docker 验收。

本阶段授权仅为只读检查和本报告。后续配置修改、镜像构建、容器启动、数据库迁移及测试数据操作均需单独确认授权。未读取秘密文件、未修改文件（除新增报告）、未执行数据库/容器/卷操作、未修改 Go 代理或系统权限，未执行 Git 写操作。
