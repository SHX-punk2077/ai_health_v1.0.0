# 本地 Mock 与问安离线问答部署说明

## 行为

- Go 后端 Provider 工厂固定构造本地 Mock；宿主机或 Compose 环境中的旧模型变量不能切换 Provider。
- `/api/v1/ai/offline/chat` 走 Go RAG Client、本地 Python FastAPI 检索与规则/模板答案，不依赖模型 Key。
- 普通 Compose 不注入模型 Provider、远程模型地址或 API Key。
- Compose 仍使用 MySQL、JWT 和 Go/RAG 双向通信所需的六个 Secret；配置见 [SECRETS.md](SECRETS.md)。

## 静态门禁

在仓库根目录运行 `deploy/verify-mock-gate.ps1`。该脚本使用合成环境变量调用 `docker compose config`，不启动、停止或重建容器；默认跳过运行中容器检查可使用 `-SkipRuntimeCompare`。缺少 `AIH_SECRETS_DIR` 的场景应配置失败。

脚本只验证 Compose 展开结果和部署变量边界。Go 固定 Mock 行为由 `backend/internal/config` 与 `backend/internal/ai/llm` 单元测试验证；这两类证据都不代表已启动部署或实际 RAG 服务运行成功。
