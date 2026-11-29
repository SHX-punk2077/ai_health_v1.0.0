# 架构说明

## 分层与依赖方向

```
router  →  handler  →  service  →  repository  →  MySQL
              ↓            ↓
           dto        pkg(cache/jwt/aiclient)
```

| 层 | 目录 | 只允许做的事 |
| --- | --- | --- |
| router | `internal/router` | 路由注册、中间件编排 |
| handler | `internal/handler` | 参数绑定、校验、响应封装 |
| service | `internal/service` | 业务规则、事务、缓存读写 |
| repository | `internal/repository` | SQL / GORM 查询 |
| entity | `internal/model/entity` | 表结构映射，无业务方法 |

禁止反向依赖：repository 不 import service，entity 不 import dto。

## 关键决策

1. **不启用 AutoMigrate**：schema 唯一来源是 `migrations/`，由 golang-migrate 执行。
2. **手写 TableName()**：GORM 默认把 `SysUser` 映射成 `sys_users`，与脚本中的单数表名冲突。
3. **JWT 白名单**：access token 的 jti 同时写入 Redis（`aihealth:auth:access:{uid}:{jti}`），
   登出/封号可立即失效，不必等 TTL；权限则缓存 10 分钟，改权限后最多 10 分钟生效。
4. **ID 序列化为字符串**：BIGINT UNSIGNED 超过 JS `Number.MAX_SAFE_INTEGER`，
   出参统一用 `json:"id,string"`，前端类型定义为 `string`。
5. **DECIMAL 用 shopspring/decimal**：浮点会丢精度，健康指标必须精确。
6. **健康记录不软删**：`health_record` 无 `deleted_at`，删除即物理删除，符合数据留痕的最小实现。
7. **大模型供应商冻结为 DeepSeek**：客户端使用 OpenAI 兼容协议，但项目当前只允许 DeepSeek 作为真实供应商；
   `mock` 仅用于离线开发/测试。生产授权目标由配置校验限定，详见 [ai.md](ai.md)。
8. **敏感配置只经只读文件注入（部署安全）**：Compose 的 environment 只保留 `*_FILE` 路径，
   真实值由 `/run/secrets/*` 只读挂载提供（Docker Compose secrets）；Go 与 Python 均支持
   `NAME` / `NAME_FILE` 双来源，`_FILE` 优先、冲突即拒绝启动、文件缺失/为空即 fail-closed。
   MySQL 使用镜像原生 `MYSQL_*_PASSWORD_FILE`，healthcheck 改为免密 `mysqladmin ping`。
   运维见 [deploy/README.md](../deploy/README.md)。**局限**：本地文件 secrets 不等同于外部 KMS。

## AI 调用链

```
handler.Chat / AgentChat → service.AIService / AIAgentService → DeepSeek-compatible client
                                      ↓                 ↓
                              KnowledgeRetrieval     调用次数预算 / CallCounter
                      ↓
            ai_conversation + ai_message
```

- 普通知识问答使用已审核公共知识库检索结果；Agent 另有意图分类和按请求的授权门控。个人健康咨询采用「读取 + 第三方处理」双重逐次授权（2026-11-28 治理决策，实现见 [api.md](api.md) 的 `/agent/chat` 小节），任一项未授权即不读取、不发送，仅发送当前问题必要的指标（不含病史/过敏史），撤回仅停止后续读取与发送；`docs/health-privacy.md` 已同步该表述。
- 落库：user 消息与 assistant 消息同一事务写入，`sequence_no` 会话内自增；上游失败则不写半截消息。
- 限流：全局 300 req/min/IP，`/ai/chat` 和 `/ai/agent/chat` 另加 20 req/min/用户；预算按调用次数计，不按 Token/人民币费用计量。
- 2026-11-28 FINAL-DELIVERY：六服务 Compose（MySQL/Redis/migrate/api/rag/web）已运行；RAG 使用 `ai-health-rag:p16final-20261128`，active 索引 version 9；API↔RAG 内部检索与 docKey 已实测。早期版本E（Linux 独立构建通道）仍为 BLOCKED；真实 DeepSeek 仍未验收。
- 密钥只从 `AIH_AI_API_KEY_FILE`（推荐）或 `AIH_AI_API_KEY` 注入，日志与响应均不回显；
  Compose 中容器 environment 仅含 `_FILE` 路径（部署安全）。

## 中间件顺序

`RequestID → Logger → Recovery → CORS → (全局限流) → JWTAuth → RequirePerm`

CORS 必须在鉴权前，否则预检请求会因缺少 Authorization 被判 401。
