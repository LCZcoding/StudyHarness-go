import '../styles/markdown.css'
import { renderMarkdown } from './markdown.js'
import { answerBlocks } from './widgets.js'

// 流式更新只重算正文变化的消息。会话切换后，旧消息和渲染结果可以一起回收。
const segmentCache = new WeakMap()
export function renderedSegments(message) {
  const { content } = message
  const cached = segmentCache.get(message)
  if (cached?.content === content) return cached.segments

  const segments = answerBlocks(content).flatMap(b => b.type === 'text' ? parseAiContent(b.text) : [b])
  for (const segment of segments) {
    if (segment.type === 'text') segment.html = renderMarkdown(segment.text)
  }
  segmentCache.set(message, { content, segments })
  return segments
}

/**
 * 解析 AI 气泡内容：把 "Step N: ..." 拆成独立步骤段，
 * 其余文本（最终回答）作为普通段落，便于视觉上明显区分。
 * 纯文本回答（无 Step 标记）会被当作一个普通段落。
 */
function parseAiContent(content) {
  if (!content) return []
  const lines = content.split('\n')
  const segs = []
  let cur = null
  for (const line of lines) {
    const m = line.match(/^Step\s+(\d+):\s?(.*)$/)
    if (m) {
      cur = { type: 'step', num: m[1], text: m[2] }
      segs.push(cur)
    } else {
      if (cur && cur.type === 'step') {
        cur.text += `\n${line}`
      } else {
        if (!cur || cur.type !== 'text') {
          cur = { type: 'text', text: '' }
          segs.push(cur)
        }
        cur.text += cur.text ? `\n${line}` : line
      }
    }
  }
  return segs
}
