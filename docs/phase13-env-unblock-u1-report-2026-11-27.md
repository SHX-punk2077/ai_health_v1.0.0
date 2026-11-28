# PHASE 13-ENV-UNBLOCK-U1 报告 — 最小 Docker 容器执行通道验证

- 执行日期：2026-11-27（Asia/Shanghai）
- 阶段编号：PHASE 13-ENV-UNBLOCK-U1
- 报告路径：docs/phase13-env-unblock-u1-report-2026-11-27.md
- 执行授权：用户通过会话问答 id u1-readonly-approval 明确选择“批准执行（推荐）”，批准执行本阶段最小容器验证；Prompt m01096 第 8 节明确要求另行批准后才执行。
- 阶段结论：**PASS**

## 1. 阶段目标及授权范围

本阶段只回答一个问题：当前 DSH/Codex 执行环境是否允许创建一次全新的、最小化、无项目挂载的 Docker 临时容器，并在其中执行一条无副作用命令。

允许范围：使用本机已有 Playwright 镜像创建一个唯一命名的临时容器，使用非特权用户执行 printf 命令，记录创建、执行、退出码和清理结果，交付本报告。

明确不包含：Go 构建/测试、项目后端构建或运行、前端/Playwright 浏览器启动、Docker build/pull/compose、MySQL/Redis/SQL/Migration、项目目录挂载、项目服务访问、系统/网络/防火墙/WSL/Docker 配置修改、Git 写操作。

## 2. 预检基线

预检时间：2026-11-27T13:53:42.643+08:00。

| 项目 | 结果 |
|---|---|
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 |
| Git status --porcelain -uall | 7085 行：54 tracked modified + 7031 untracked |
| Git status --porcelain（折叠） | 203 行 |
| Git status SHA-256（完整） | BD8E01A3C605D97801C5F851AECDB038F7D443137378437A864E5F9C1C80696F |
| Git status SHA-256（折叠） | 21694C9B98C9F3506781E62E9CD71DBF78A86B3A40C005ACBD2AC4BAD747D5DE |
| 目标报告文件 | 不存在 |
| Docker client/server | 29.3.1 / 29.3.1，API 1.54 |
| Docker Engine 平台 | linux/amd64 |
| 既有容器 | 1 个：114c608b3d0a（elegant_poitras，golang:1.27.4-bookworm，Exited (0)） |
| 容器名称占用检查 | aihealth-p13-u1-20261127 未被占用 |
| 卷数量 | 24 |
| 网络数量 | 4（bridge、canal-network、host、none；本项目未创建网络） |
| 镜像数量 | 3 |

预检还观察到：既有容器 114c608b3d0a 的 StartedAt=2026-11-27T05:52:33.07367098Z、FinishedAt=2026-11-27T05:52:33.33759293Z（ExitCode 0，RestartPolicy=no，RestartCount=0），即在 U1 预检前约 1 分钟曾被启动并很快退出。本阶段未对该容器执行任何 start/stop/rm/exec/logs 操作，也未读取其文件；该既有容器状态变化的来源未能在本阶段归因，详见第 9 节。

## 3. 镜像身份和本地存在性证据

固定镜像：mcr.microsoft.com/playwright:v1.56.1-noble

| 字段 | 值 |
|---|---|
| 镜像 ID | sha256:f1e7e01021efd65dd1a2c56064be399f3e4de00fd021ac561325f2bfbb2b837a |
| RepoTags | mcr.microsoft.com/playwright:v1.56.1-noble |
| RepoDigests | mcr.microsoft.com/playwright@sha256:f1e7e01021efd65dd1a2c56064be399f3e4de00fd021ac561325f2bfbb2b837a |
| 平台 | linux/amd64 |
| 大小 | 920,800,687 B |

镜像在预检时已存在；本阶段未 pull、未 build、未删除镜像，镜像身份在清理后复核未变。

## 4. 容器创建与命令执行

容器名称：aihealth-p13-u1-20261127。创建前再次只读检查该名称未被占用。

实际执行命令（仅使用 --name、--pull=never、--user pwuser，未使用挂载、端口、卷、特权、host 网络或项目网络参数）：

    docker run --name aihealth-p13-u1-20261127 --pull=never --user pwuser mcr.microsoft.com/playwright:v1.56.1-noble sh -lc "printf 'P13_U1_EXECUTION_OK\n'"

| 项目 | 结果 |
|---|---|
| 容器短 ID / 完整 ID | 0c2b9f24474f / 0c2b9f24474f2d5bf34c0cbd636eb9f7727efba88da8099e5aa7e2287c275133 |
| 创建/开始时间 | 2026-11-27T13:54:07.627+08:00 |
| 命令结束时间 | 2026-11-27T13:54:08.190+08:00 |
| docker run 退出码 | 0 |
| 标准输出 | P13_U1_EXECUTION_OK |
| docker logs 内容 | P13_U1_EXECUTION_OK |
| 容器状态（清理前） | Exited (0) |

Docker events 记录：create、attach、start、die、destroy；容器完整 ID 与上表一致。die 前正常退出，退出码 0。

## 5. 清理结果及清理后确认

执行清理：

    docker rm -f aihealth-p13-u1-20261127

| 项目 | 结果 |
|---|---|
| docker rm -f 退出码 | 0 |
| 输出 | aihealth-p13-u1-20261127 |
| 清理后名称过滤 | 无结果 |
| 清理后 docker container inspect | 返回 No such container: aihealth-p13-u1-20261127（预期） |
| 清理后容器总数 | 1（仅既有 114c608b3d0a，本阶段容器不存在） |
| 清理后卷数量 | 24（与预检相同） |
| 清理后网络数量 | 4（与预检相同） |
| 清理后镜像数量 | 3（与预检相同） |

本阶段只删除了自己创建的 aihealth-p13-u1-20261127，未停止、删除或修改其他容器、镜像、卷或网络。

## 6. 运行约束核查

| 约束 | 证据/结果 |
|---|---|
| 不挂载项目目录 | 实际命令无 -v、--mount、--volume、--volumes-from；无任何宿主机路径参数。 |
| 不发布端口 | 实际命令无 -p、--publish、--expose；无端口绑定。 |
| 不创建持久化卷 | 实际命令无卷参数；清理后卷数量仍为 24。 |
| 非特权 | 实际命令无 --privileged；指定 --user pwuser。 |
| 不使用 host 网络 | 实际命令无 --network host；使用 Docker 默认 bridge 网络。 |
| 不连接项目网络 | 未使用 canal-network 或其他项目网络；默认 bridge 不承载本项目服务。 |
| 不连接项目服务 | 容器内只执行 printf，未调用 MySQL、Redis、后端、前端、DeepSeek 或任何外部 API。 |
| 不运行 Go/构建 | 未执行任何 go 命令、Docker build、pull、compose。 |
| 不访问项目源码/缓存/凭据 | 无项目目录挂载；未读取 .env、凭据或缓存。 |

## 7. 执行工具策略拒绝与 Docker 错误的区分

- 未出现执行工具层拒绝：没有 Rejected(...blocked by policy)、没有执行工具异常、没有权限/策略提示。
- Docker 命令正常返回：docker run 退出码 0；容器内命令退出码 0；docker rm -f 退出码 0。
- 未出现 Docker daemon 错误：没有 daemon 连接失败、镜像缺失、名称冲突或容器创建失败。
- 清理后的 docker container inspect 返回 No such container 是删除后的预期结果，不是 Docker daemon 故障。
- 镜像身份、容器创建和命令执行均有真实运行时输出，不是静态推断。

## 8. 项目、系统配置、服务与 Git 不变性

| 项目 | 结果 |
|---|---|
| 项目文件 | 未修改；本阶段未写入任何项目文件（本报告除外）。 |
| 系统配置/权限 | 未修改 Windows、Docker、WSL、网络、代理或防火墙配置。 |
| 项目服务 | 本阶段未启动、停止或重启任何项目服务；既有 MySQL80 与 Redis 进程未触碰，后端、前端、Playwright 浏览器和 RAG 未启动。 |
| 数据库/Redis | 未执行 SQL、Migration、DDL、DML、Seed；未读取或修改 Redis 数据。 |
| Git | 未执行任何 Git 写操作；HEAD 未变。 |
| Git 执行后（报告写入前） | 7085 行：54 tracked modified + 7031 untracked；折叠 203 行；完整 status SHA-256 仍为 BD8E01A3C605D97801C5F851AECDB038F7D443137378437A864E5F9C1C80696F；折叠 SHA-256 仍为 21694C9B98C9F3506781E62E9CD71DBF78A86B3A40C005ACBD2AC4BAD747D5DE。 |
| Git 报告写入后 | 7086 行：54 tracked modified + 7032 untracked；折叠 204 行；完整 status SHA-256 28F6322D48D647A3744FC7FB6410EB0370BF253C9DBDC80E5463BB9368516DB2；折叠 SHA-256 65337BC38B6A5F969150F8ED82BB7C9DC12E3C4ACDABA7AA73C841EB7EDA0FB9；唯一新增文件为本报告。 |

## 9. 观察到的既有环境变化

U1 预检发现既有容器 114c608b3d0a 在 2026-11-27T13:52:33+08:00 附近曾启动并立即退出（ExitCode 0；RestartPolicy=no；RestartCount=0）。该容器创建于 2026-11-26T13:20:29Z，原状态为 Exited (0)。

- 本阶段未对 114c608b3d0a 执行 start、stop、rm、exec、logs 或任何文件访问。
- 本阶段创建和删除的容器只有 0c2b9f24474f。
- 该既有容器状态变化的来源未能在本阶段归因；不影响 U1 的最小容器创建/执行/清理结论，但建议在后续阶段对该变化单独做只读核查。

## 10. 阶段结论与后续解锁条件

### 10.1 结论

**PASS。**

U1 的验收项均满足：固定镜像身份确认；新容器成功创建；容器内命令退出码 0 且输出 P13_U1_EXECUTION_OK；容器成功清理；清理后确认不存在；没有挂载、端口、持久化卷、网络扩权或项目服务访问；项目文件、系统配置和 Git 状态未改变（本报告是唯一新增文件）。

### 10.2 证据限制

清理前计划用 docker inspect 采集容器 User/Mounts/PortBindings/Privileged 等字段，模板因对空 HostConfig.Binds 执行 len 返回 template parsing error，未取得该组字段；随后按计划删除容器。运行约束由实际执行的 docker run 参数（无挂载、端口、卷、特权、host 网络参数）和 Docker 默认 bridge 行为证明；该限制属于证据采集方法问题，不改变实际运行配置，也不构成本阶段运行约束失败。

### 10.3 不代表以下事项

本阶段 PASS 只证明本次最小容器操作成功，不代表：

- Go 构建容器一定可创建；
- 当前源码能够编译或运行；
- 后端 healthz、前端、API 代理或 Playwright 浏览器验收通过；
- MySQL、Redis 或 Schema 已通过运行验收；
- PHASE 8E 已解锁；
- PHASE 13 已获准启动。

后续若要构建当前源码，必须基于本阶段证据另行制定并取得明确的构建授权 Prompt；本阶段结束后立即停止，不自动进入构建、迁移、后端、前端或 PHASE 13。
