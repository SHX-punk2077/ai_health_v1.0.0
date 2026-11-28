// 纯逻辑回归：Node 24 可直接执行 TypeScript（仅类型擦除，无额外依赖）。
import assert from 'node:assert/strict'
import {
  HEALTH_DRINKING_OPTIONS,
  HEALTH_EXERCISE_OPTIONS,
  HEALTH_SMOKING_OPTIONS,
  bloodPressureMessage,
  buildHealthProfilePayload,
  buildHealthRecordPayload,
  emptyHealthProfileForm,
  emptyHealthRecordForm,
  hasAnyRecordMetric,
  healthEnumLabel,
  isValidDateText,
  recordToForm,
  trendRangeMessage,
} from '../src/utils/health.ts'

let passed = 0
function test(name: string, fn: () => void) {
  fn()
  passed += 1
  console.log('ok - ' + name)
}

test('吸烟、饮酒、运动枚举与数据库列注释一致', () => {
  assert.equal(healthEnumLabel(0, HEALTH_SMOKING_OPTIONS), '不吸烟')
  assert.equal(healthEnumLabel(1, HEALTH_SMOKING_OPTIONS), '吸烟')
  assert.equal(healthEnumLabel(2, HEALTH_SMOKING_OPTIONS), '已戒烟')
  assert.equal(healthEnumLabel(1, HEALTH_DRINKING_OPTIONS), '饮酒')
  assert.equal(healthEnumLabel(1, HEALTH_EXERCISE_OPTIONS), '偶尔运动')
  assert.equal(healthEnumLabel(null, HEALTH_SMOKING_OPTIONS), '未记录')
})

test('档案载荷把空白整数/枚举转成 null，保留小数字符串', () => {
  const form = emptyHealthProfileForm()
  form.realName = ' 张三 '
  form.heightCm = ' 165.40 '
  form.age = '31'
  form.gender = '2'
  form.smokingStatus = '2'
  form.dailyWaterMl = '1800'
  const payload = buildHealthProfilePayload(form)
  assert.equal(payload.realName, '张三')
  assert.equal(payload.heightCm, '165.40')
  assert.equal(payload.age, 31)
  assert.equal(payload.gender, 2)
  assert.equal(payload.smokingStatus, 2)
  assert.equal(payload.dailyWaterMl, 1800)
  assert.equal(payload.weightKg, '')
  assert.equal(payload.heartRate, null)
  assert.equal(payload.birthDate, '')
})

test('新增记录空小数转 null；编辑记录空小数传空串以清空', () => {
  const form = emptyHealthRecordForm()
  form.measuredAt = '2026-11-26T10:20:30'
  form.weightKg = '56.00'
  form.systolicPressure = '120'
  form.diastolicPressure = '80'
  const created = buildHealthRecordPayload(form, 'create')
  assert.equal(created.heightCm, null)
  assert.equal(created.weightKg, '56.00')
  assert.equal(created.systolicPressure, 120)
  assert.equal(created.source, 'manual')
  assert.equal(created.remark, null)

  const edited = buildHealthRecordPayload(form, 'edit')
  assert.equal(edited.heightCm, '')
  assert.equal(edited.weightKg, '56.00')
  assert.equal(edited.remark, '')
  assert.equal(edited.source, undefined)
})

test('新增记录测量时间转换为 RFC3339；非法时间不伪造', () => {
  const form = emptyHealthRecordForm()
  form.measuredAt = '2026-11-26T10:20:30'
  form.weightKg = '56.00'
  const created = buildHealthRecordPayload(form, 'create')
  assert.equal(Date.parse(created.measuredAt), Date.parse(form.measuredAt))
  assert.match(created.measuredAt, /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z$/)

  form.measuredAt = 'not-a-date'
  assert.equal(buildHealthRecordPayload(form, 'create').measuredAt, '')
})

test('记录转表单可保留小数文本和整数文本', () => {
  const form = recordToForm({
    id: '1',
    userId: '2',
    measuredAt: '2026-11-26T10:20:30Z',
    source: 'device',
    heightCm: '165.40',
    weightKg: '56.00',
    systolicPressure: 120,
    diastolicPressure: 80,
    smokingStatus: 0,
    dailyWaterMl: 1800,
    remark: '晨起',
  } as never)
  assert.equal(form.heightCm, '165.40')
  assert.equal(form.weightKg, '56.00')
  assert.equal(form.systolicPressure, '120')
  assert.equal(form.smokingStatus, '0')
  assert.equal(form.dailyWaterMl, '1800')
  assert.equal(form.remark, '晨起')
  assert.match(form.measuredAt, /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/)
})

test('血压关系校验只在两个值都填写时生效', () => {
  assert.equal(bloodPressureMessage('120', '80'), null)
  assert.equal(bloodPressureMessage('120', ''), null)
  assert.equal(bloodPressureMessage('80', '80'), '收缩压必须大于舒张压')
  assert.equal(bloodPressureMessage('80', '120'), '收缩压必须大于舒张压')
})

test('至少一项指标校验不会把 0 当成未填写', () => {
  const form = emptyHealthRecordForm()
  assert.equal(hasAnyRecordMetric(form), false)
  form.smokingStatus = '0'
  assert.equal(hasAnyRecordMetric(form), true)
  form.smokingStatus = ''
  form.remark = '仅备注'
  assert.equal(hasAnyRecordMetric(form), false)
})

test('趋势区间最多 366 个自然日，含首尾', () => {
  assert.equal(trendRangeMessage('2026-01-01', '2026-01-01'), null)
  assert.equal(trendRangeMessage('2026-01-01', '2027-01-01'), null)
  assert.equal(trendRangeMessage('2026-01-01', '2027-01-02'), '趋势查询最多 366 天（含首尾）')
  assert.equal(trendRangeMessage('2026-01-02', '2026-01-01'), '开始日期不能晚于结束日期')
  assert.equal(trendRangeMessage('2026-02-30', '2026-03-01'), '日期格式无效')
})

test('日期文本必须真实存在', () => {
  assert.equal(isValidDateText('2024-02-29'), true)
  assert.equal(isValidDateText('2026-02-29'), false)
  assert.equal(isValidDateText('2026-02-30'), false)
  assert.equal(isValidDateText('2026/02/03'), false)
})

console.log('\n' + passed + ' health frontend checks passed')
