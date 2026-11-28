// 纯前端逻辑回归：Node 24 可直接执行 TypeScript（仅类型擦除，无额外依赖）。
import assert from 'node:assert/strict'
import {
  bmiSourceLabel,
  buildConfigPayload,
  buildSymptomFlags,
  canShowSportConfigSummary,
  canShowSportPlan,
  diseaseRiskMeta,
  formatSymptomFlags,
  metricSourceLabel,
  preferredTypeNames,
  sportExperienceLabel,
  sportGoalLabel,
  sportRiskMeta,
  validateSymptomSelection,
} from '../src/utils/sport.ts'
import type { SportRecommendation, SportType } from '../src/types/sport.ts'

let passed = 0
function test(name: string, fn: () => void) {
  fn()
  passed += 1
  console.log('ok - ' + name)
}

test('四个风险等级使用固定文案，unknown 不伪装成 low', () => {
  assert.equal(sportRiskMeta('unknown').label, '数据不足')
  assert.equal(sportRiskMeta('unknown').showPlan, false)
  assert.equal(sportRiskMeta('low').label, '未发现已识别风险')
  assert.equal(sportRiskMeta('low').showPlan, true)
  assert.equal(sportRiskMeta('medium').showPlan, false)
  assert.equal(sportRiskMeta('high').tagType, 'danger')
  assert.equal(sportRiskMeta('not-a-level').showPlan, false)
})

test('只有 low 且 plan 非空才展示普通运动计划', () => {
  const base = { riskLevel: 'low', plan: [{ typeName: '步行' }] } as unknown as SportRecommendation
  assert.equal(canShowSportPlan(base), true)
  assert.equal(canShowSportPlan({ ...base, riskLevel: 'high' }), false)
  assert.equal(canShowSportPlan({ ...base, riskLevel: 'unknown' }), false)
  assert.equal(canShowSportPlan({ ...base, riskLevel: 'medium' }), false)
  assert.equal(canShowSportPlan({ ...base, plan: [] }), false)
})

test('配置摘要只随 low 且非空计划展示，异常等级即使带了计划也必须隐藏', () => {
  const withPlan = {
    riskLevel: 'low',
    plan: [{ typeName: '步行' }],
    saved: true,
    goal: 'general_health',
    experience: 'beginner',
    weeklyTarget: 3,
    sessionMinutes: 30,
  } as unknown as SportRecommendation
  assert.equal(canShowSportConfigSummary(withPlan), true)
  assert.equal(canShowSportConfigSummary({ ...withPlan, riskLevel: 'high' }), false)
  assert.equal(canShowSportConfigSummary({ ...withPlan, riskLevel: 'unknown' }), false)
  assert.equal(canShowSportConfigSummary({ ...withPlan, riskLevel: 'medium' }), false)
  assert.equal(canShowSportConfigSummary({ ...withPlan, plan: [] }), false)
})

test('症状三态：未填写省略字段、明确无症状为空数组', () => {
  assert.equal(buildSymptomFlags('unspecified', ['chest_pain']), undefined)
  assert.deepEqual(buildSymptomFlags('none', ['chest_pain']), [])
  assert.deepEqual(buildSymptomFlags('present', ['chest_pain', 'palpitation']), [
    'chest_pain',
    'palpitation',
  ])
})

test('症状选择去重，已选症状为空时阻止提交', () => {
  assert.deepEqual(
    buildSymptomFlags('present', ['chest_pain', 'chest_pain', 'dyspnea']),
    ['chest_pain', 'dyspnea'],
  )
  assert.match(validateSymptomSelection('present', []) ?? '', /至少一个症状/)
  assert.equal(validateSymptomSelection('unspecified', []), null)
  assert.equal(validateSymptomSelection('none', []), null)
})

test('未填写与明确无症状展示文案不同', () => {
  assert.equal(formatSymptomFlags(null), '未填写')
  assert.equal(formatSymptomFlags([]), '明确表示没有列出的症状')
  assert.equal(formatSymptomFlags(['chest_tightness']), '胸闷')
})

test('运动目标、经验与未知枚举有稳定兜底', () => {
  assert.equal(sportGoalLabel('lose_weight'), '减重')
  assert.equal(sportGoalLabel('unknown_goal'), 'unknown_goal')
  assert.equal(sportGoalLabel(null), '-')
  assert.equal(sportExperienceLabel('beginner'), '入门')
  assert.equal(sportExperienceLabel(undefined), '-')
})

test('偏好类型只按字典映射，不硬编码名称', () => {
  const types = [
    { id: '1', typeName: '步行' },
    { id: '2', typeName: '跑步' },
  ] as SportType[]
  assert.deepEqual(preferredTypeNames([2, 1], types), ['跑步', '步行'])
  assert.deepEqual(preferredTypeNames([99], types), ['类型 #99'])
  assert.deepEqual(preferredTypeNames(null, types), [])
})

test('快照来源区分健康档案与健康记录，支持组合来源', () => {
  assert.equal(metricSourceLabel('profile'), '健康档案信息')
  assert.equal(metricSourceLabel('record'), '健康记录')
  assert.equal(bmiSourceLabel('profile+record'), '健康档案信息 + 健康记录')
  assert.equal(metricSourceLabel(null), '-')
})

test('疾病字典风险等级有明确文案', () => {
  assert.equal(diseaseRiskMeta(1).label, '一般')
  assert.equal(diseaseRiskMeta(2).tagType, 'warning')
  assert.equal(diseaseRiskMeta(3).label, '需专业评估')
  assert.equal(diseaseRiskMeta(null).label, '未分级')
})

test('PUT 配置始终提交完整业务字段且不含保护字段', () => {
  const payload = buildConfigPayload({
    goal: ' lose_weight ',
    experience: 'beginner',
    weeklyTarget: 3,
    sessionMinutes: 30,
    preferredTypeIds: [2, 2, 1],
    limitations: ' 膝盖旧伤 ',
  })
  assert.deepEqual(payload, {
    goal: 'lose_weight',
    experience: 'beginner',
    weeklyTarget: 3,
    sessionMinutes: 30,
    preferredTypeIds: [2, 1],
    limitations: '膝盖旧伤',
  })
  assert.deepEqual(Object.keys(payload).sort(), [
    'experience',
    'goal',
    'limitations',
    'preferredTypeIds',
    'sessionMinutes',
    'weeklyTarget',
  ])
})

console.log('\n' + passed + ' frontend sport logic checks passed')
