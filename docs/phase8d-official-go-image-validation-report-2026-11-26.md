# PHASE 8D OFFICIAL GO IMAGE VALIDATION REPORT

- 日期：2026-11-26（Asia/Shanghai）
- 授权：用户本轮明确授权拉取指定官方 digest、限定 `linux/amd64`、运行隔离一次性容器并按 ID 清理。
- 结论：**READY FOR BACKEND BUILD**（仅表示 Linux Go 工具链和模块代理环境前置条件通过；不构成项目编译授权或编译结果）
- 执行前分支/HEAD：`main` / `ef7859d655683f63aad939193440bad2ac6e6aa4`
- 执行前 Git status：177 项；结束时 178 项。所有原有状态保留；本报告为唯一新增文件。未执行 Git 写操作。

## 镜像来源与平台

- 拉取命令：`docker pull --platform=linux/amd64 docker.io/library/golang@sha256:8c4f7ee39e95f12739404475e5be21f2be462ddeb4470eb0f88f5edbd330a375`
- 退出码：0；Docker 输出 `Downloaded newer image`，返回完整 digest `sha256:8c4f7ee39e95f12739404475e5be21f2be462ddeb4470eb0f88f5edbd330a375`。
- 拉取后 `docker image inspect`：RepoDigest 与授权 digest 完全一致；Image ID 为 `sha256:8c4f7ee39e95f12739404475e5be21f2be462ddeb4470eb0f88f5edbd330a375`；`OS=linux`、`Architecture=amd64`。
- 镜像保留，没有删除。

## 一次性容器验证

- 创建命令使用授权 digest，`--pull=never`、`--platform linux/amd64`、默认隔离 bridge 网络；无挂载、无端口、无命名卷、无固定容器名、非 privileged。
- 容器 ID：`7b75af181ec7b9e1ec7ec5599de4f21e329e0cc594b78119da9bbab301054576`。
- 检查结果：

| 检查 | 结果 |
|---|---|
| `/etc/os-release` | Debian GNU/Linux 12 (bookworm) |
| `uname -s` / `uname -m` | `Linux` / `x86_64` |
| Go 绝对路径 | `/usr/local/go/bin/go` 存在且可执行；输出 `go version go1.27.4 linux/amd64` |
| 普通 PATH | `command -v go` → `/usr/local/go/bin/go`；`go version` → `go version go1.27.4 linux/amd64` |
| `go env GOOS GOARCH GOTOOLCHAIN GOPROXY` | `linux`、`amd64`、`local`、`https://goproxy.cn,direct` |
| 模块文件 HEAD | 对 `https://goproxy.cn/github.com/bytedance/sonic/@v/v1.11.6.mod` 请求；HTTP 状态 `200`；curl 成功，脚本退出码 0 |
| 容器退出 | `docker inspect` 显示 `STATUS=exited EXIT=0 MOUNTS=0 NETWORK=bridge PRIVILEGED=false` |
| 容器删除 | 只按上述完整容器 ID 执行 `docker rm`，退出码 0；删除后 ID 查询无结果 |

此前 PHASE 8B 使用 `sh -lc` 后出现 `go not found`；本阶段在官方镜像中同时验证绝对路径与普通 PATH 均正常，说明该先前结果与登录 shell 环境有关，不能作为镜像缺少 Go 的结论。

## 边界与未验证项

模块 HEAD 仅证明容器可访问所需代理上的目标模块文件，不代表依赖完整下载或项目编译成功。未执行项目编译、完整 `go mod download`、Go 测试、业务 Docker 镜像构建、Compose、数据库/Migration、DeepSeek 或业务服务操作。没有修改项目源代码、Dockerfile、Compose、`go.mod`、`go.sum`、系统/网络/代理配置；没有挂载工作区或缓存；没有 Git 写操作。

因此可开始申请后续 Linux 后端编译阶段授权；本报告本身不授权开展该工作。
