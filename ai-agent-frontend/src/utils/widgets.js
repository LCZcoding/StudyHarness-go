const names = new Map([
  ['quiz', '随堂检测'], ['flashcard', '记忆卡片'], ['function_plot', '函数图像'],
  ['gradient_descent', '梯度下降'], ['pca', 'PCA 投影']
])

function validText(value) {
  return typeof value === 'string' && value.trim() && value.length <= 800
}

function decode(source) {
  try {
    // Some model replies put the component fields alongside the envelope.
    const { version, type, title, props: nested, ...fields } = JSON.parse(source)
    const props = nested === undefined ? fields : nested
    if (version !== 1 || !names.has(type) || !props || typeof props !== 'object' || Array.isArray(props)) return null
    if (type === 'quiz' && !(validText(props.question) && Array.isArray(props.options) &&
      props.options.length >= 2 && props.options.length <= 6 && props.options.every(validText) &&
      Number.isInteger(props.answer) && props.answer >= 0 && props.answer < props.options.length &&
      (!props.explanation || validText(props.explanation)))) return null
    if (type === 'flashcard' && !(validText(props.front) && validText(props.back))) return null
    if (type === 'function_plot' && !['quadratic','sin','sigmoid','linear'].includes(props.function)) return null
    if (type === 'gradient_descent' && props.function && props.function !== 'quadratic') return null
    return { type, title: validText(title) ? title : names.get(type), props }
  } catch { return null }
}

// Only top-level fences outside other code examples are executable as Vue components.
export function answerBlocks(text) {
  const blocks = []
  let start = 0, fence = '', widgetStart = -1, bodyStart = 0
  const lines = /^ {0,3}(`{3,}|~{3,})([^\n]*)/gm
  for (const match of text.matchAll(lines)) {
    const [, marker, info] = match
    if (!fence) {
      fence = marker
      if (marker[0] === '`' && info.trim() === 'study-widget') {
        widgetStart = match.index
        bodyStart = match.index + match[0].length
      }
    } else if (marker.startsWith(fence) && !info.trim()) {
      fence = ''
      if (widgetStart < 0) continue
      const end = match.index + match[0].length
      if (start < widgetStart) blocks.push({ type: 'text', text: text.slice(start, widgetStart) })
      blocks.push({ type: 'widget', text: text.slice(widgetStart, end), widget: decode(text.slice(bodyStart, match.index)) })
      widgetStart = -1
      start = end
    }
  }
  if (widgetStart >= 0) {
    if (start < widgetStart) blocks.push({ type: 'text', text: text.slice(start, widgetStart) })
    blocks.push({ type: 'widget', text: text.slice(widgetStart), pending: true })
  } else if (start < text.length) blocks.push({ type: 'text', text: text.slice(start) })
  return blocks
}
