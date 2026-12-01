import assert from 'node:assert/strict'
import {
  CHAT_REVEAL_TICK_MS,
  CHAT_REVEAL_TARGET_MS,
  CHAT_THINKING_DELAY_MS,
  revealFrames,
} from '../src/utils/chat-reveal.ts'

// 冻结的呈现节奏：思考 2 秒，再约 1.6 秒显示完整回答。
assert.equal(CHAT_THINKING_DELAY_MS, 2000)
assert.equal(CHAT_REVEAL_TICK_MS, 24)
assert.equal(CHAT_REVEAL_TARGET_MS, 1600)

// 空回答不产生任何帧，避免出现空动画。
assert.deepEqual(revealFrames(''), [])

const answer =
  '高血压人群在日常生活中需要注意：减少钠盐摄入，保持规律作息，必要时按医嘱服药。\n如果出现胸痛、呼吸困难等症状请及时就医。'

const frames = revealFrames(answer)
assert.ok(frames.length > 1, '长回答应分成多帧')
assert.equal(frames[frames.length - 1], answer, '最后一帧必须等于原文')
for (let i = 1; i < frames.length; i += 1) {
  assert.ok(frames[i].startsWith(frames[i - 1]), '每一帧都必须是上一帧的严格前缀')
  assert.ok(frames[i].length > frames[i - 1].length, '每一帧都必须比上一帧更长')
}

// 帧数受目标时长限制，长回答不会无限拖长。
const longAnswer = '健'.repeat(1000)
const longFrames = revealFrames(longAnswer)
assert.ok(
  longFrames.length <= Math.round(CHAT_REVEAL_TARGET_MS / CHAT_REVEAL_TICK_MS) + 1,
  '帧数不应超过目标时长对应的上限',
)
assert.equal(longFrames[longFrames.length - 1], longAnswer)

// 极短回答只产生一帧。
assert.deepEqual(revealFrames('好'), ['好'])

// 自定义节奏（用于测试或后续调整）。
assert.deepEqual(revealFrames('abcdef', { tickMs: 100, targetMs: 100 }), ['abcdef'])
assert.equal(revealFrames('abcdef', { tickMs: 100, targetMs: 200 })[0], 'abc')

console.log('chat-reveal frames contract passed')
