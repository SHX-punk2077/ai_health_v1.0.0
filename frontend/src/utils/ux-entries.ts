export const OFFLINE_CHAT_QUESTIONS = [
  {
    intent: 'KNOWLEDGE_QA',
    title: '健康知识问答',
    question: '高血压人群在日常生活中需要注意什么？',
    description: '问安会检索本地健康知识并展示可用引用。',
  },
] as const

export const CHAT_FEATURE_ENTRIES = [
  {
    key: 'personal-health',
    kind: 'action',
    title: '个人健康咨询',
    description: '在问安内继续；确认本次授权后才会读取相关数据。',
    question: '结合我的健康记录，我最近的血压情况需要注意什么？',
  },
  {
    key: 'sport-advice',
    kind: 'route',
    title: '运动建议',
    description: '前往运动建议页面，生成并确认保存建议。',
    path: '/sport/advice',
  },
] as const

export function healthRecordCreateTarget() {
  return {
    path: '/health/profile',
    query: { tab: 'records', create: '1' },
  } as const
}
