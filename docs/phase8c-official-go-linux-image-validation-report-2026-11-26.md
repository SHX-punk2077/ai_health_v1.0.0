# PHASE 8C OFFICIAL GO LINUX IMAGE VALIDATION REPORT

- 日期：2026-11-26（Asia/Shanghai）
- 结论：**BLOCKED**（当前本地镜像 digest 与 Docker Hub 当前标签 index 不同，无法在禁止拉取的范围内证明本地平台 manifest 与当前官方镜像一致）
- 执行前后 Git：分支 `main`，HEAD `ef7859d655683f63aad939193440bad2ac6e6aa4`
- 执行前 status：176 条；结束 status：177 条。已有内容未变；本报告为本次唯一新增文件。未执行 Git 写操作。

## Docker Engine 与本地镜像

- Docker Engine：可用，`OSType=linux Architecture=x86_64`，命令退出码 0。
- 本地标签：`golang:1.27.4-bookworm`。
- 本地 Image ID：`sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34`。
- 本地 RepoDigest：`golang@sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34`。
- 本地元数据：`OS=linux`，`Architecture=amd64`；Cmd 为 `bash`。镜像配置 Env 显示 PATH 含 `/usr/local/go/bin`，`GOTOOLCHAIN=local`；Entrypoint 键缺失（相当于没有配置 entrypoint）。
- 直接只读查询 `docker buildx imagetools inspect docker.io/library/golang:1.27.4-bookworm` 失败：请求 Docker Registry manifest 的 TCP 连接超时。未拉取镜像。

## 官方来源与 digest

Docker Hub `library/golang` 官方页面标明该仓库为 Docker Official Image，并列出 `1.27.4-bookworm` 标签。当前页面索引摘要给出当前 manifest index digest `sha256:b754301872c53d3dff666ec39e3fae971dc6f5ecd5a9b01fdefabbebb0f59901`；`linux/amd64` 平台专属 manifest digest 为 `sha256:8c4f7ee39e95f12739404475e5be21f2be462ddeb4470eb0f88f5edbd330a375`。[Docker Hub 官方 golang tags](https://hub.docker.com/_/golang/tags)；[Docker Hub 官方 1.27.4-bookworm amd64 manifest 详情](https://hub.docker.com/layers/library/golang/1.27.4-bookworm/images/sha256-8c4f7ee39e95f12739404475e5be21f2be462ddeb4470eb0f88f5edbd330a375)

Docker Hub 标签页当前摘要列出的 index digest 与本地 RepoDigest `ce59...` 不同；本地 digest 是完整 64 位十六进制 SHA，但不是当前 index digest。当前平台专属 digest 与本地镜像是否对应，未能通过 Registry API 验证。因此官方来源可确认，当前 tag 的官方平台信息可查询，但本地镜像和当前平台 manifest 的 digest 一致性不能确认。

## 上次 `go not found` 诊断

PHASE 8B 曾以 `sh -lc` 执行 `go version`，返回 `go: not found`、退出码 127。现在镜像 PATH 元数据显示 `/usr/local/go/bin` 存在于 PATH，提示登录 shell 可能重设 PATH；但当前按停止条件未在该镜像创建新容器，故 `/usr/local/go/bin/go` 文件是否存在、可执行，绝对路径运行结果、普通 `go` 运行结果及 Go 版本均未验证。

## 容器、代理与清理

- PHASE 8C 未创建容器，因此无容器启动/退出/删除操作；无挂载、项目网络、端口映射或卷操作。
- 当前 Go 版本、GOOS/GOARCH、容器 GOPROXY 主机名和 HTTP HEAD 状态均 `NOT VERIFIED`。
- 上阶段停止的用户容器未操作；本阶段未执行 Docker 清理。镜像保留。
- 无业务编译、完整模块下载、测试、业务镜像构建、Compose/数据库/DeepSeek 操作。

## 后续条件

本阶段不授权拉取镜像。建议后续用户单独授权使用已查明的精确平台 digest 拉取 `docker.io/library/golang@sha256:8c4f7ee39e95f12739404475e5be21f2be462ddeb4470eb0f88f5edbd330a375`（linux/amd64，Go 1.27.4，Bookworm），随后复核拉取后的 RepoDigests、OS、Architecture，再创建一次性隔离容器检查绝对路径与普通 PATH 下的 Go 版本，以及 `goproxy.cn` HEAD。即使该阶段通过，也不自动授权项目编译、依赖完整下载、测试或业务镜像构建。
