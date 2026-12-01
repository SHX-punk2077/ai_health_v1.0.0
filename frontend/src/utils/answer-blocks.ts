/** 问安回答正文的结构化解析。
 *
 * 后端离线回答是以 "- " 开头的行为项目符号、以“提示：/以上内容来自”结尾为注释的纯文本
 * （backend/internal/service/offline_answer.go），前端若直接按纯文本渲染，项目符号会退化成
 * 一行行以短横线开头的句子。这里只把文本切成块，不引入 markdown 依赖，也不改写任何文字。
 */

export type AnswerBlock =
  | { kind: 'paragraph'; text: string }
  | { kind: 'list'; items: string[] }
  | { kind: 'note'; text: string }

const BULLET = /^[-•]\s+(.*)$/
const NOTE_PREFIX = /^(提示|注意|说明|以上内容)[：:]/

function isNoteLine(line: string): boolean {
  return NOTE_PREFIX.test(line) || line.startsWith('以上内容')
}

/**
 * 将回答正文切成段落 / 项目符号列表 / 注释块。
 *
 * 规则保持保守：只识别 "- "、"• " 开头的项目符号，以及“提示：”等固定前缀的注释行；
 * 其余内容原样保留（段落内换行不丢），不会把普通句子误判成列表。
 */
export function parseAnswer(raw: string): AnswerBlock[] {
  const text = (raw ?? '').replace(/\r\n/g, '\n')
  const blocks: AnswerBlock[] = []
  let paragraph: string[] = []

  const flushParagraph = () => {
    if (!paragraph.length) return
    blocks.push({ kind: 'paragraph', text: paragraph.join('\n') })
    paragraph = []
  }

  for (const line of text.split('\n')) {
    const trimmed = line.trim()
    if (!trimmed) {
      flushParagraph()
      continue
    }

    const bullet = BULLET.exec(trimmed)
    if (bullet) {
      flushParagraph()
      const last = blocks[blocks.length - 1]
      const item = bullet[1].trim()
      if (last && last.kind === 'list') last.items.push(item)
      else blocks.push({ kind: 'list', items: [item] })
      continue
    }

    if (isNoteLine(trimmed)) {
      flushParagraph()
      blocks.push({ kind: 'note', text: trimmed })
      continue
    }

    paragraph.push(trimmed)
  }

  flushParagraph()
  return blocks
}

/** 纯文本回退：用于无障碍标签或复制场景，保证与原文逐字一致。 */
export function answerToPlainText(blocks: AnswerBlock[]): string {
  return blocks
    .map((block) => {
      if (block.kind === 'list') return block.items.map((item) => '- ' + item).join('\n')
      return block.text
    })
    .join('\n\n')
}
