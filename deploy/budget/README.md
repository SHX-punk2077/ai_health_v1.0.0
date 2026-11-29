# 预算命名卷与 budgetctl helper（公开模板）

本目录提供预算命名卷的初始化、备份、恢复与校验脚本，以及 budgetctl helper 镜像说明。它们是部署运维工具，不是业务接口。

## 1. 背景

API 的在线调用预算使用固定命名卷保存 Epoch、Ledger、Anchor 等文件。Compose 将预算卷配置为 external，Compose 不会自动创建空卷；卷不存在时启动会失败，这是有意的 fail-closed 设计。

## 2. 卷

| 卷名 | 容器路径 | 用途 |
| --- | --- | --- |
| aihealth-budget-epoch | /app/budget | 权威 Epoch，API 只读 |
| aihealth-budget-data | /app/data | Ledger / Anchor / Watermark，API 读写 |
| aihealth-budget-export | /app/export | 导出包与包外锚点，API 不挂载 |

## 3. 使用顺序

1. 先阅读并执行 provision-volumes.ps1 创建并校验卷与权限。
2. 按需执行 backup-volumes.ps1 / restore-volumes.ps1；恢复前必须人工确认目标卷。
3. 使用 test-isolated-volumes.ps1 / test-restore-guard.ps1 做隔离测试。
4. 通过 build-helper.ps1 构建 budgetctl 镜像；该 helper 只在显式 profile 下运行。

## 4. 边界

- 破坏性操作（删除、覆盖、恢复、重命名卷）必须人工复核并由部署者执行。
- 本目录脚本不会自动初始化真实生产预算；首次初始化属于独立运维决策。
- 不要把预算文件、导出包或恢复产物提交到 Git。