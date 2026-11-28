# PHASE 8B DOCKER LINUX ENVIRONMENT REPORT

- 日期：2026-11-26（Asia/Shanghai）
- 范围：本地镜像检查及一个无挂载一次性容器环境探测；没有项目编译、测试或业务镜像构建
- 结论：**BLOCKED**
- 执行前后分支/HEAD：`main` / `ef7859d655683f63aad939193440bad2ac6e6aa4`
- Git status：执行前 175 条，执行后 176 条；此前内容均保留；新增项仅本报告。没有 Git 写操作。

## 验证证据

| 检查项 | 结果 | 证据 |
|---|---|---|
| Docker Engine | PASS | Linux Engine 可用，`OSType=linux Architecture=x86_64` |
| 本地候选镜像 | PASS（镜像存在） | `golang:1.27.4-bookworm`，image ID `sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34`，digest 相同；`OS=linux`，`Architecture=amd64` |
| 项目 Go 版本 | 已确认 | `backend/Dockerfile` 使用 `golang:1.27-alpine`；Windows Go 为 `go1.27.4 windows/amd64` |
| 一次性容器运行 | 启动但环境检查失败 | 创建容器 ID `e1152ff683d1089ef49105aa48b64e56c80621026ebd619a934169ab4a23f2cd`，无挂载、无端口、无命名卷、bridge 网络、非 privileged；执行 `/etc/os-release` 成功，显示 Debian GNU/Linux 12 (bookworm)，随后 `go version` 返回 `sh: 1: go: not found`，容器退出码 127 |
| Linux Go 版本/GOOS/GOARCH | BLOCKED | 因 `go` 命令缺失，未继续执行 `go env` |
| 容器代理连通性 | BLOCKED | Go 缺失，且预置 `curl` 检查未执行；未安装任何工具 |
| Windows 当前代理主机 | 已确认 | 只显示主机名 `goproxy.cn`；代理 URL/凭据未输出 |
| HTTP HEAD | NOT VERIFIED | 容器内没有执行 HEAD；Windows 上此前 HTTP 200 不是容器连通性证据 |

## 容器资源处置

启动前创建的唯一容器 ID 已核对为 `e1152ff6...a23f2cd`。退出后 `docker inspect` 显示 `Status=exited`、`ExitCode=127`、`Mounts=0`、`Network=bridge`。随后只对该 ID 执行 `docker rm`，退出码 0；`docker ps -a --filter id=<该 ID>` 无结果。镜像保留；未操作其他容器、镜像、卷或 Docker 缓存。

## 后续判断

- 当前不能开始后端编译：一次性容器虽基于匹配 Go 1.27 的标签，但运行时未找到 `go`，Linux 工具链事实不成立。
- 当前不能确认容器能访问 `goproxy.cn`。
- 需先由用户单独授权选择下一项：验证镜像实际内容/路径（仍可能需另建一次性容器），或拉取一个已核验来源和 digest 的官方 Go Linux 镜像。拉取/创建新容器均不在本 Prompt 授权范围，当前不执行。
- 环境验证不是 Go 编译、依赖下载、项目测试或 Docker 业务镜像构建证据。

### 用户提示后的复查（补充）

用户表示已手动启动该镜像并要求重试后，复查 `docker ps` 未发现运行中的容器；`docker ps -a` 找到容器 `114c608b3d0a556ce7bad3b82d7474d62ab5f528866185e6f140bc5d6ea88da6`，镜像为 `golang:1.27.4-bookworm`，状态 `Exited (0)`，无挂载、bridge 网络、非 privileged。因为它已停止，无法在其内执行 `docker exec`；没有重启或删除该用户启动的容器，也没有创建替代容器。需用户将该容器保持运行后再通知，或单独授权创建一次性检查容器。

## 范围记录

未挂载工作区、Go 缓存或数据库目录；未连接项目网络；未映射端口；未创建卷；未构建镜像、未启动业务服务；未下载 Go 模块、未执行项目编译/测试；未修改项目、Docker、网络或代理配置；未读取秘密文件；未清理受保护缓存；未执行 Git 写操作。
