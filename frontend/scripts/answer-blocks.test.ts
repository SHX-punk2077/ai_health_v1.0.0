import assert from 'node:assert/strict'
import { answerToPlainText, parseAnswer } from '../src/utils/answer-blocks.ts'

// 空回答不产生任何块。
assert.deepEqual(parseAnswer(''), [])
assert.deepEqual(parseAnswer('   \n\n '), [])

// 纯段落：段落内换行保留。
assert.deepEqual(parseAnswer('第一行\n第二行'), [{ kind: 'paragraph', text: '第一行\n第二行' }])

// 项目符号连续行合并为一个列表块。
const bullets = parseAnswer('要点如下：\n- 减少钠盐\n- 规律作息\n- 按医嘱服药')
assert.equal(bullets.length, 2)
assert.equal(bullets[0].kind, 'paragraph')
assert.deepEqual(bullets[1], { kind: 'list', items: ['减少钠盐', '规律作息', '按医嘱服药'] })

// 列表之后紧跟普通句子时，必须重新开始段落，不能并入列表。
const mixed = parseAnswer('- 结论一\n- 结论二\n以上为本次分析。')
assert.equal(mixed.length, 2)
assert.equal(mixed[0].kind, 'list')
assert.equal(mixed[1].kind, 'paragraph')

// 注释行单独成块。
const noted = parseAnswer('正文段落\n提示：不同资料口径存在差异。\n以上内容来自本地健康知识库。')
assert.deepEqual(
  noted.map((block) => block.kind),
  ['paragraph', 'note', 'note'],
)

// 普通句子即使以“提示”开头但没有冒号，也不能被当成注释。
assert.equal(parseAnswer('提示用户按时服药')[0].kind, 'paragraph')

// 圆点符号同样识别（•）。
assert.deepEqual(parseAnswer('• 条目一\n• 条目二'), [{ kind: 'list', items: ['条目一', '条目二'] }])

// 不丢字：解析结果能还原出原文的有效行。
const source = '关于血压管理：\n- 减少钠盐摄入\n- 保持规律作息\n\n提示：具体用药请遵医嘱。'
const plain = answerToPlainText(parseAnswer(source))
for (const line of ['关于血压管理：', '- 减少钠盐摄入', '- 保持规律作息', '提示：具体用药请遵医嘱。']) {
  assert.ok(plain.includes(line), '还原文本应包含：' + line)
}

console.log('answer-blocks contract passed')
