# 第五阶段运动建议草稿闭环验收报告

- 日期：2026-11-26（Asia/Shanghai）
- 结论：**CONDITIONAL PASS**
- 授权：用户明确授权接入现有运动建议草稿查询/确认/丢弃流程、修正对应 HTTP 测试、执行运动定向测试和 `frontend npm run build`；禁止数据库/Migration、真实 LLM、Docker、部署及 Git 写操作。
- 基线：分支 `main`，HEAD `ef7859d655683f63aad939193440bad2ac6e6aa4`。
- 工作区说明：目标前后端文件和运动测试在本阶段开始前均已是 untracked；`sport_service.go` 等运动相关文件也已有 dirty 状态。修改严格限于授权列出的四个前端文件和 `sport_advice_http_test.go`，未覆盖其它工作区内容。报告完成时 `git status --short` 共 165 条（46 条 modified、119 条 untracked，含目录条目和本报告）；HEAD 未变，未执行 Git 写操作。

## 1. 变更

| 文件 | 修改 |
|---|---|
| `frontend/src/api/sport.ts` | 添加草稿读取、确认、丢弃 API，复用现有后端路由。 |
| `frontend/src/types/sport.ts` | 补充草稿状态、draftId 和过期时间类型；区分待确认草稿与最终历史记录。 |
| `frontend/src/views/sport/SportAdviceView.vue` | 接入查询/刷新、确认保存、丢弃；处理过期、失败及已在其它请求中确认的状态，失败后提示先刷新状态。 |
| `frontend/src/components/sport/RecommendationView.vue` | 展示待确认/已丢弃状态和确认/丢弃/刷新按钮；区分因缺少配置或风险/数据状态而不生成草稿的未保存结果。 |
| `backend/internal/router/sport_advice_http_test.go` | 更新接口期望并增加待确认不入历史、草稿查询、跨用户隔离、确认后入历史、重复确认幂等及丢弃不入历史断言。 |

没有修改后端 Service/Repository/Handler/Router，也没有修改 `sport_risk.go`、Migration 或数据库结构。未增加依赖。

## 2. 验证

| 检查 | 命令/结果 |
|---|---|
| 前端构建与类型检查 | 在 `frontend/` 执行 `npm run build`；`vue-tsc --noEmit` 通过，Vite 生产构建完成，退出码 0。 |
| Go 运动定向测试 | `go test ./internal/router ./internal/service -run 'Sport(Draft|Recommendation|Risk|Config)|HTTPSport(Recommendation|Config)' -count=1` 未能启动：Go 在系统临时路径创建 `go-build` 返回 `Access is denied`。 |
| Go 临时目录 fallback | 使用既有仓库 `.tmp` 设置 `GOTMPDIR` 后再次执行同一测试；创建 `.tmp/go-build...` 仍返回 `Access is denied`。停止重试。测试代码未编译/运行，不能报告通过。 |
| Go 测试辅助器外部连接 | `AIH_TEST_MYSQL_DSN` 与 `AIH_TEST_REDIS_ADDR` 在测试进程中置空；未连接 MySQL/Redis。相关 HTTP 集成测试按现有设置会跳过；此次因 Go work dir 创建失败，连跳过结果也未到达。 |
| Go 格式 | `gofmt -d internal/router/sport_advice_http_test.go` 无输出。 |
| 浏览器端到端 | 未执行；本轮授权检查为 Go 定向测试与前端构建，且没有启动服务或连接数据库。 |

原始 Go 启动失败的环境证据：系统临时目录 `C:\Users\32951\AppData\Local\Temp\go-build3138130258` 与 `.tmp\go-build1023183188` 均拒绝创建目录。fallback 仅调整此次 Go 进程的临时目录，未更改权限、系统配置或缓存；两个路径等价地用于 Go 临时构建目录，但都失败。未清理缓存或临时文件。

## 3. 验收边界与遗留

- 前端确认成功后才显示已保存；草稿读取为 CONFIRMED 时通过现有幂等确认接口取最终历史记录。丢弃和过期状态不进入建议历史。
- 服务端身份、所有权、草稿事务与确认语义复用既有实现；本次源码未显示新增后端业务行为。因 Go 测试无法启动，后端接口运行行为为 **NOT VERIFIED**。
- 无 MySQL/Redis 联调、浏览器端到端或 Docker 验收。Migration/数据库未检查或修改。
- `medium` 风险规则、运动风险逻辑及医学阈值保持不变。
- 需在可创建 Go work dir 的受支持环境中重新执行表中运动定向测试；该验证缺口是 CONDITIONAL PASS 的原因。

## 4. 本阶段停止范围

本阶段仅完成现有运动草稿接口的前端闭环和定向验收准备，不进入其它业务或部署阶段。未运行数据库/Migration、Redis、真实 LLM、Docker；未执行 Git 写操作。
