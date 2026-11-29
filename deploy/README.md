# 部署说明（模板）

本目录是公开部署模板，不包含真实 Secret。

## 1. 准备 Secret

在仓库外准备一个 secret 目录，至少包含：

- mysql_root_password
- mysql_password
- mysql_dsn
- jwt_secret
- rag_internal_token
- rag_go_internal_token

不要把该目录提交到 Git。生成方式由部署者自行决定；建议使用随机值并妥善保存。

## 2. 启动

    $env:AIH_SECRETS_DIR="<secrets-dir>"
    docker compose -f deploy/docker-compose.yml up -d

## 3. 检查

    docker compose -f deploy/docker-compose.yml ps
    docker logs aihealth-migrate --tail 20

预期：MySQL/Redis healthy，migrate 执行 000001–000007 后退出 0，API/RAG/Web 启动。

## 4. 安全提示

- 本模板默认把 MySQL/Redis 端口映射到本机；生产请修改端口绑定/网络策略。
- 普通部署默认 provider=mock；真实在线 Provider 必须单独授权并注入 Key。
- 生产环境需要自行补充 TLS、KMS、备份、监控和高可用。
## 5. 预算命名卷

Compose 使用 external 预算卷（aihealth-budget-epoch / data / export）。首次启动前必须按 deploy/budget/README.md 创建并校验卷；否则 Compose 会 fail-closed 拒绝启动。
