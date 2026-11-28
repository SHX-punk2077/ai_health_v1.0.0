# PHASE 13-TOOLING-R1 — PLAYWRIGHT VERSION-PINNED RUNTIME VALIDATION REPORT

- 报告日期：2026-11-27（Asia/Shanghai）
- 项目目录：D:\GoLand_workspace\Projects\ai_health
- 阶段：PHASE 13-TOOLING-R1（Playwright 固定版本与启动验证）
- 授权依据：用户消息 m00915/m00918 的阶段规格；用户消息 m00921：“授权 PHASE 13-TOOLING-R1，按该规格执行”
- 报告路径：docs/phase13-tooling-r1-playwright-runtime-report-2026-11-27.md
- 写入前检查：目标文件不存在；未覆盖任何已有报告。

## 1. 阶段结论

**PASS**

本阶段在一次性临时 Docker 容器内成功安装 playwright@1.56.1，版本严格匹配；Playwright 成功启动 Chromium，打开 about:blank，读取 URL 与空标题，并正常关闭 Page、Context、Browser。临时容器已删除，官方镜像保留，项目文件与 Git HEAD 未发生非预期变化。

| 验收项 | 结果 |
|---|---|
| 镜像 ID 与既有报告一致 | PASS |
| 临时容器创建成功 | PASS |
| Playwright 安装版本严格为 1.56.1 | PASS |
| Chromium 启动成功 | PASS |
| Playwright 成功打开 about:blank | PASS |
| 页面 URL 和标题读取成功 | PASS |
| 浏览器正常关闭 | PASS |
| 临时容器删除成功 | PASS |
| 官方镜像保留 | PASS |
| 项目文件和 Git 状态无非预期变化 | PASS |

## 2. 执行时间

- 只读预检：2026-11-27 07:40:02 +08:00
- 临时容器启动：2026-11-27 07:40:17 +08:00（容器 StartedAt 2026-11-26T23:40:17.329597057Z）
- 临时容器删除：2026-11-27 07:40:48 +08:00
- 清理后 Git 复核：2026-11-27 07:40:56 +08:00
- 报告写入：2026-11-27 07:41 左右

## 3. Git 基线

| 项目 | 值 |
|---|---|
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 |
| 执行前 git status --porcelain -uall | 7072 条（54 tracked modified + 7018 untracked） |
| 执行前折叠状态 | 190 条 |
| 执行前状态 SHA-256 | 7A7506FDE4FE7BBC532A60EA0B62D06555D36EBBFCAC6F0A423DD4D76E3BAAC3 |
| 目标报告是否存在 | 否 |
| AGENTS.md SHA-256 | CADBC9E62BDBF4FD632CE9F0ACEACFCF015AAF1422B901851EF68950C355899B |
| CODEX-AUTONOMOUS-DEVELOPMENT.md SHA-256 | AB68D5A146C6FEAA370C8C99B1F98E8CD7458DC5B18F5AF83390265D10E05773 |

Git 状态 SHA-256 的计算方式：对 git status --porcelain -uall 的每一行以换行符连接后，以 UTF-8 编码计算 SHA-256；执行前后使用同一方式。

## 4. Docker 与镜像

| 项目 | 值 |
|---|---|
| Docker CLI / Server | 29.3.1 / 29.3.1 |
| Context | desktop-linux |
| Engine OS / Arch / Driver | linux / x86_64 / overlayfs |
| 镜像名称 | mcr.microsoft.com/playwright:v1.56.1-noble |
| 镜像版本 | 1.56.1 |
| Image ID | sha256:f1e7e01021efd65dd1a2c56064be399f3e4de00fd021ac561325f2bfbb2b837a |
| RepoDigest | mcr.microsoft.com/playwright@sha256:f1e7e01021efd65dd1a2c56064be399f3e4de00fd021ac561325f2bfbb2b837a |
| 架构 | linux/amd64 |
| 镜像是否重新拉取 | 否；仅使用既有镜像 |
| 镜像是否保留 | 是；未执行 docker rmi |

镜像 ID 与 PHASE 13-TOOLING 报告记录一致，预检通过后才继续。

## 5. 临时容器

| 项目 | 值 |
|---|---|
| 容器名称 | aihealth-p13-r1-20261127 |
| 容器 ID | 3780afe1668c713a32fc9d05ca8f13cf4f85f6703aef103663d412d5e8fdb1dc |
| 创建/运行用户 | pwuser（普通非 root 用户） |
| 状态 | running（验证期间） |
| Privileged | false |
| NetworkMode | bridge |
| 挂载数量 | 0（Mounts=[]） |
| 端口映射 | 无（PortBindings={}） |
| ShmSize | 1073741824 bytes（1 GiB） |
| 项目目录挂载 | 无 |
| 用户目录挂载 | 无 |
| Docker socket 挂载 | 无 |
| 持久化卷 | 未创建 |
| 自定义网络 | 未创建 |

创建命令：

    docker run -d --name aihealth-p13-r1-20261127 --user pwuser --network bridge --shm-size=1g mcr.microsoft.com/playwright:v1.56.1-noble sleep infinity

只读 inspect 结果确认：Privileged=false、Mounts=[]、PortBindings={}、Config.User=pwuser、NetworkMode=bridge、ShmSize=1073741824。

## 6. Node.js、npm 与 Playwright

| 项目 | 值 |
|---|---|
| Node.js | v22.20.0 |
| npm | 10.9.3 |
| 安装目录 | /tmp/pw-r1（容器内部临时目录） |
| 安装命令 | PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1 npm install --no-save --no-audit --no-fund playwright@1.56.1 |
| npm 安装结果 | exit 0；added 2 packages in 4s |
| Playwright 实际版本 | 1.56.1 |
| Playwright 入口 | /tmp/pw-r1/node_modules/playwright/index.js |
| 是否使用 npx | 否 |
| 是否安装 @playwright/test | 否 |
| 是否使用宿主机 npm 缓存/配置 | 否；容器无宿主机挂载 |
| 是否修改项目 package.json/锁文件 | 否 |

说明：设置 PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1 是为了复用官方镜像自带的 /ms-playwright 浏览器，避免在容器内重复下载浏览器。该环境变量不改变安装包版本，也不写入项目。

版本校验使用 node -e 等价执行（未使用 npx）：

    node -e "console.log('PLAYWRIGHT_VERSION=' + require('playwright/package.json').version); console.log('PLAYWRIGHT_ENTRY=' + require.resolve('playwright'))"

输出：

    PLAYWRIGHT_VERSION=1.56.1
    PLAYWRIGHT_ENTRY=/tmp/pw-r1/node_modules/playwright/index.js

## 7. Chromium 启动与 about:blank 验证

使用 Node.js 脚本直接调用 Playwright，执行以下步骤：

1. require("playwright")
2. chromium.launch({ headless: true })
3. browser.newContext()
4. context.newPage()
5. page.goto("about:blank")
6. page.url() 与 page.title()
7. page.close()、context.close()、browser.close()

实际输出：

    BROWSER_VERSION=141.0.7390.37
    EXECUTABLE_PATH=/ms-playwright/chromium-1194/chrome-linux/chrome
    URL=about:blank
    TITLE=""
    CLOSED

结果说明：

- Chromium 成功启动，版本 141.0.7390.37。
- 页面 URL 严格为 about:blank。
- 页面标题读取成功，返回空字符串；about:blank 的空标题属于正常结果。
- Page、Context、Browser 均正常关闭，脚本 exit 0。
- 未访问任何外部网站、健康 API、RAG 服务或真实业务服务。
- 唯一外部网络访问为 npm 官方 registry 下载 playwright@1.56.1。

## 8. 容器清理与最终 Docker 状态

| 项目 | 结果 |
|---|---|
| 清理命令 | docker rm -f aihealth-p13-r1-20261127 |
| 清理 exit code | 0 |
| 清理输出 | aihealth-p13-r1-20261127 |
| 本阶段容器残留 | 无；按名称过滤结果为空 |
| 当前容器总数 | 1 |
| 既有容器 | 114c608b3d0a elegant_poitras，镜像 golang:1.27.4-bookworm，仍为 Exited (0) |
| 既有容器操作 | 未启动、未停止、未重启、未 exec |
| 官方 Playwright 镜像 | 保留，ID 与执行前一致 |
| 卷数量 | 24，与执行前一致 |
| 网络 | 未创建/删除自定义网络 |
| Docker Compose | 未执行 |

本阶段只删除了自己创建的 aihealth-p13-r1-20261127；未删除或清理其他容器、镜像、卷、网络或缓存。

## 9. 项目、数据库、系统配置与 Git 变化

| 项目 | 结果 |
|---|---|
| 项目源代码 | 未修改 |
| 测试代码/E2E 文件 | 未新增、未修改 |
| package.json / 锁文件 | 未修改 |
| Playwright 项目配置 | 未新增 |
| Dockerfile / Compose / nginx | 未修改 |
| 系统/Docker/WSL 配置 | 未修改 |
| 数据库/Migration | 未连接、未修改 |
| 健康 API / 账号登录 | 未调用 |
| MySQL / Redis / 后端 / 前端 / RAG | 未启动、未连接 |
| Go 构建/测试/依赖下载 | 未执行 |
| DeepSeek/RAG 调用 | 未执行 |
| Git 写操作 | 未执行 |
| 本阶段新增文件 | 仅本报告 |

## 10. Git 前后对照

| 时点 | 条目 | tracked modified | untracked | 折叠 | 状态 SHA-256 | HEAD |
|---|---:|---:|---:|---:|---|---|
| 执行前 07:40:02 | 7072 | 54 | 7018 | 190 | 7A7506FDE4FE7BBC532A60EA0B62D06555D36EBBFCAC6F0A423DD4D76E3BAAC3 | ef7859d... |
| 清理后 07:40:56 | 7072 | 54 | 7018 | 190 | 7A7506FDE4FE7BBC532A60EA0B62D06555D36EBBFCAC6F0A423DD4D76E3BAAC3 | ef7859d... |
| 报告写入后 07:41:19 | 7073 | 54 | 7019 | 191 | FC2D26990590E109AFF5903EF7B711AC426D24731C6E5FCA99E13AA46067E742 | ef7859d... |

说明：报告写入后预计仅新增 1 个 untracked 文件；实际值在上表补充。未执行 git add、git commit、git reset、git checkout、git clean、git stash 或其他 Git 写操作。

## 11. 未完成事项与限制

1. 本阶段仅验证 about:blank 最小浏览器自动化；未访问真实页面，未执行健康业务 E2E。
2. 未验证后端/前端服务、专用测试数据库、两个测试账号的数据隔离或测试数据清理。
3. PHASE 13 健康业务运行时验收仍为 BLOCKED；本阶段不解除该阻塞。
4. PHASE 8E 仍为 BLOCKED；本阶段未执行 Go 构建、测试或依赖下载。
5. 本阶段未进行浏览器安全加固、网络隔离或生产级 E2E 测试；容器仅用于一次性验证。

本阶段未发现执行错误。npm 输出的新版本提示属于 notice，不是安装错误。

## 12. 最终判定

- PHASE 13-TOOLING-R1：PASS。
- Playwright 固定版本：1.56.1，严格匹配。
- Chromium：141.0.7390.37，成功启动并受 Playwright 控制。
- about:blank：URL 正确，标题读取成功（空字符串），浏览器正常关闭。
- 临时容器：已删除；官方镜像保留。
- 项目、数据库、系统配置与 Git HEAD：无非预期变化。
- 不自动进入 PHASE 13；不解除 PHASE 8E。

本报告不包含密钥、密码、令牌或其他敏感信息。
