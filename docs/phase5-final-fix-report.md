# 第五阶段收尾修复报告（Phase5-Final-Fix）

- 日期：2026-11-22
- 分支：`main`
- HEAD：`ca4f22e8deff3460fa4cc9bf835ca756cc463538`
- 范围：仅修复最终验收 B1、B2，不新增业务功能。
- 结论：B1、B2 已修复；前端类型检查、构建、新增逻辑测试通过；未执行 Git 提交，未修改后端、Entity、Migration，未写数据库。

## 1. B1 修复前后行为

### 修复前

`frontend/src/components/sport/RecommendationView.vue` 使用 `hasConfigSnapshot = rec.saved` 判断是否展示配置摘要，四个 `el-descriptions-item` 始终渲染。因此 high/unknown（以及 medium）只要结果已保存，就会展示运动目标、经验、每周目标、单次时长，容易被误读为系统已给出运动安排。

### 修复后

- `frontend/src/utils/sport.ts` 新增 `canShowSportConfigSummary`，复用 `canShowSportPlan`：仅 `riskLevel=low` 且 `plan` 非空时为 true。
- `RecommendationView.vue` 用 `configSummaryVisible` 控制运动目标/经验/每周目标/单次时长四项，非 low 或空计划时不渲染这些值。
- 计划卡片继续只由 `planVisible`（`canShowSportPlan`）控制；即使接口意外返回非空 `plan`，high/unknown/medium 也不会展示计划。
- `saved=true` 且无计划时，新增简短提示“已保存的运动配置仍然保留，本次没有生成可展示的运动计划”，不展示具体配置值，也不把配置包装成运动安排。
- low + 空计划仍展示“本次未生成可展示的运动计划”的空状态；high 保留红色安全提示，medium 保留谨慎提示，unknown 保留数据不足说明。
- `docs/api.md` 补充结果页展示约束，与前端行为一致。

## 2. B2 修复前后行为

### 修复前

`frontend/src/utils/request.ts` 的 `handleBusinessError` 使用 `code >= 20001 && code < 30000`，会把 20004（密码错误）、20005（无权限）等都当成登录失效，执行 `clearToken()` 和 `redirectToLogin()`。管理端 403 因此被误判为登录过期。

### 修复后

- 新增 `frontend/src/utils/request-error.ts`，把错误码到前端动作的映射抽成可测试的纯函数：
  - 只有 20001、20002、20003 返回 `logout`，调用方清除 Token 并跳转登录；
  - 20005 返回 `forbidden`，只提示“没有权限执行该操作”，不清除 Token、不跳登录；
  - 20004、10001、40010、50002 等其他业务码返回 `notice`，按原机制提示；
  - 无后端文案时分别有稳定兜底。
- `request.ts` 复用 `applyBusinessError`，不再使用 2xxxx 区间判断。
- 无响应体的 HTTP 403 增加“无权限”提示分支，仍保持 HTTP 403 语义，不清 Token、不跳登录；HTTP 401 的原有处理不变。

## 3. 修改文件清单

本次修复涉及：

| 文件 | 变更 |
| --- | --- |
| `frontend/src/components/sport/RecommendationView.vue` | 配置摘要改由风险等级 + 非空计划控制；增加“配置保留但本次无计划”提示 |
| `frontend/src/utils/sport.ts` | 新增 `canShowSportConfigSummary`，复用 `canShowSportPlan` |
| `frontend/src/utils/request.ts` | 认证失效改为仅 20001/20002/20003；20005 仅提示；403 无响应体不再登出 |
| `frontend/src/utils/request-error.ts` | 新增纯逻辑错误码映射与动作执行函数 |
| `frontend/scripts/sport-utils.test.ts` | 新增配置摘要展示门禁测试，补充 medium |
| `frontend/scripts/request-error.test.ts` | 新增认证失效/无权限/普通业务错误测试 |
| `docs/api.md` | 补充结果页 high/medium/unknown/low 展示约束 |
| `docs/phase5-final-fix-report.md` | 本报告 |

未修改后端业务代码、Entity、Migration、Seed、数据库配置或依赖清单。

## 4. 新增测试及测试结果

执行命令（`frontend` 目录）：

```bash
node scripts/sport-utils.test.ts
node scripts/request-error.test.ts
```

结果：

- `sport-utils.test.ts`：11 项全部 PASS。
  - 覆盖 low + 非空计划展示、low + 空计划隐藏、high/unknown/medium 即使带非空计划也隐藏配置摘要。
- `request-error.test.ts`：5 项全部 PASS。
  - 20001/20002/20003：清除 Token、跳转登录各 1 次；
  - 20005：清除 0 次、跳转 0 次，提示无权限；
  - 20004：不误清除登录态；
  - 10001/40010/50002：不误清除 Token；
  - 无文案时兜底正确。

测试为纯逻辑测试，不依赖浏览器、Element Plus 或真实数据库；未引入 Vitest/Playwright 等新依赖。

## 5. 前端类型检查结果

```bash
npm run type-check
```

结果：exit code 0，无类型错误。

## 6. 前端构建结果

```bash
npm run build
```

结果：exit code 0；Vite 5.4.21，1725 modules transformed，构建耗时 6.15s；产物正常生成。

## 7. Git 工作区变更情况

- 分支 `main`，HEAD `ca4f22e8deff3460fa4cc9bf835ca756cc463538`。
- 当前 `git status --porcelain=v1 -uall`：56 条变更，其中 25 个已跟踪修改、31 个未跟踪文件。
- 第五阶段既有未提交修改全部保留；未执行 reset/checkout/switch/clean/stash/restore。
- 本次新增未跟踪文件：`frontend/src/utils/request-error.ts`、`frontend/scripts/request-error.test.ts`、`docs/phase5-final-fix-report.md`。
- `git diff --check`：exit code 0；仅 Git 的 LF→CRLF 提示，无空白错误。
- 未执行 `git add`、`git commit`、`git push`。

## 8. 是否存在新增问题

无新增阻断问题。

需要保留的已知边界：

- `medium` 风险等级仍已定义但当前后端规则引擎没有实际触发规则；本次只保证一旦出现 medium，前端不展示普通计划或配置摘要。
- 本次没有组件级 DOM 测试或浏览器回归；项目当前没有正式前端测试框架，按任务要求沿用轻量 Node 逻辑测试，并用 type-check/build 验证模板可编译。
- `docs/phase5-final-acceptance.md` 保留修复前的历史验收结论（有条件通过、B1/B2 未关闭），本报告作为修复后的最新状态说明。
- 开发库 `ai_health_dev` 仍未应用 000004 Migration；这不属于本次前端修复范围，正式联调前需单独授权迁移。
- 无权限 403 的提示属于前端通用请求层行为；本次未改后端错误码和 HTTP 状态码语义。

## 9. 本次未执行的操作

- 未修改后端业务代码、Entity、Migration、Seed。
- 未执行任何数据库写操作、Migration Up/Down、Seed Apply。
- 未清理 `ai_health_test`，未重置 Redis。
- 未安装 FAISS、RAG、LLM 或其他新依赖。
- 未启动第六阶段 RAG 实现。
- 未执行 Git commit/reset/checkout/switch/clean/stash/restore。

## 10. 是否建议正式进入第六阶段

建议进入第六阶段，但需同时满足两个前提：

1. 正式联调前，单独授权将 000004 Migration 应用到 `ai_health_dev`，并刷新演示数据；
2. RAG 阶段必须先实现受控健康上下文组装层，不能按 `backend/internal/service/ai_service.go` 现有 TODO 直接把完整健康档案或全部记录拼进第三方模型提示词。

修复后 B1、B2 已关闭，前端侧不再存在本轮验收记录的阻断项；第五阶段代码可以进入下一阶段设计。
