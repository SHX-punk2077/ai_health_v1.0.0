import assert from 'node:assert/strict'
import {
  CHAT_FEATURE_ENTRIES,
  OFFLINE_CHAT_QUESTIONS,
  healthRecordCreateTarget,
} from '../src/utils/ux-entries.ts'

assert.equal(OFFLINE_CHAT_QUESTIONS.length, 1)
assert.equal(OFFLINE_CHAT_QUESTIONS[0].intent, 'KNOWLEDGE_QA')

const personalHealthEntry = CHAT_FEATURE_ENTRIES.find((entry) => entry.key === 'personal-health')
const sportAdviceEntry = CHAT_FEATURE_ENTRIES.find((entry) => entry.key === 'sport-advice')
assert.equal(personalHealthEntry?.kind, 'action')
assert.equal(sportAdviceEntry?.kind, 'route')
assert.equal(sportAdviceEntry?.path, '/sport/advice')

assert.deepEqual(healthRecordCreateTarget(), {
  path: '/health/profile',
  query: { tab: 'records', create: '1' },
})

console.log('UX-02 entry contracts passed')
