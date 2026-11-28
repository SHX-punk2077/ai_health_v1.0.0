# PHASE 8A LINUX BUILD ENVIRONMENT REPORT

- 日期：2026-11-26（Asia/Shanghai）
- 范围：只读诊断现有 WSL、Go 模块代理和 Docker Engine 条件；未编译/构建项目
- 结论：**PARTIALLY READY**
- 执行前后：分支 `main`；HEAD `ef7859d655683f63aad939193440bad2ac6e6aa4`
- Git status：执行前 174 条，执行后 175 条。已有 174 条 dirty/untracked 内容均保留；新增项仅本报告。未执行 Git 写操作。

## 检查结果

| 检查 | 状态 | 证据 |
|---|---|---|
| WSL 状态 | PARTIAL | `wsl --status` 成功，默认版本 2；`wsl --list --verbose` 显示 Ubuntu-24.04 与 docker-desktop 均 Running、版本 2 |
| WSL Ubuntu 命令入口 | BLOCKED | 本轮尝试 `wsl -d Ubuntu-24.04 -- sh -lc ...` 后返回 WSL localhost 通信错误；发行版未能执行 shell 命令 |
| WSL 服务 | RUNNING | `Get-Service WslService,LxssManager` 显示 WslService Running、Automatic；LxssManager 未返回独立服务项 |
| 是否安全重启服务 | 未确认，未执行 | 两个 WSL 发行版均显示 Running；无法确认其中无用户任务或服务，因此没有重启 WslService 或关闭发行版 |
| Windows Go | PASS（仅环境存在） | `go version go1.27.4 windows/amd64` |
| 当前代理 | 已确认主机名 | `go env GOPROXY` 主机名提取为 `goproxy.cn`；未输出完整 URL 或凭据 |
| 项目模块缓存 | 已确认目标缓存存在 | `C:\Users\32951\go\pkg\mod\cache\download\github.com\bytedance\sonic\@v\v1.11.6.mod` 存在 |
| Windows 到当前代理网络 | PASS（网络检查，不代表构建） | 对 `https://goproxy.cn/github.com/bytedance/sonic/@v/v1.11.6.mod` 执行 `curl.exe -I --max-time 12`，HTTP 200；curl 退出码 0 |
| Linux Go 版本 | BLOCKED | Ubuntu shell 无法进入，不能确认是否安装 Go 或其版本 |
| Linux 到当前模块源 | BLOCKED | 无法在 Linux shell 发起请求；本阶段未下载模块 |
| Docker Linux Engine | PASS（Engine 可用） | `docker info --format ...` 返回 `OSType=linux Architecture=x86_64`，退出码 0 |
| 容器到当前模块源 | NEEDS SEPARATE AUTHORIZATION | Docker 当前没有可用运行容器；Prompt 明确禁止创建一次性容器。未运行 `docker ps` 以外的容器操作，也未构建镜像 |

## WSL 恢复判断

诊断确认 WSL 服务在运行，但 Ubuntu 和 docker-desktop 发行版也都显示 Running。WSL 命令通道返回 localhost 通信错误，不能据此断定发行版文件系统损坏。由于无法确认这些运行中发行版内没有用户任务，按 Prompt 停止恢复尝试；没有重启服务、终止发行版、重置、注销、重装或修改 WSL/Windows 配置。Linux 命令入口仍为 BLOCKED。

## 后续构建条件

1. 先恢复现有 Ubuntu shell 的可用进入方式；在其中确认 Go 版本及代理主机（只输出主机名），再对项目当前使用的 `github.com/bytedance/sonic` 模块文件做一次 HTTP HEAD。
2. 若 WSL 仍不可用，需用户单独授权所需的其他环境恢复方案；本轮不改 WSL 服务或系统设置。
3. Docker Engine 容器网络验证需要单独授权创建一次性容器。建议命令和所需镜像应在获得授权时给出并确认；本轮没有拉取镜像或创建资源。
4. 只有 Linux 模块源连通性确认后，才能将后端编译列为可开始；仍须另行获得编译/测试阶段授权。容器网络验证通过也不能替代镜像构建结果。

## 范围记录

未修改项目代码、Dockerfile、Compose、数据库或 Migration；未执行数据库操作、Go 编译、后端测试、Docker 构建、容器启动/停止、镜像拉取、卷操作、代理修改或系统权限修改。未读取秘密文件；未清理工作区或 Go 缓存目录。
