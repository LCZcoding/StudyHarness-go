import { getDocument, GlobalWorkerOptions, Util } from 'pdfjs-dist/legacy/build/pdf.mjs'
import workerUrl from 'pdfjs-dist/legacy/build/pdf.worker.min.mjs?url'

GlobalWorkerOptions.workerSrc = workerUrl

const MAX_SIDE = 1500
const PDF_PREVIEW_CACHE_PAGES = 4
const PDF_LOOKAHEAD = 2
const MAX_PREVIEW_TEXT = 80_000
const pdfAssets = `${import.meta.env.BASE_URL}pdf-assets/`
const wordBoundaries = typeof Intl.Segmenter === 'function'
  ? new Intl.Segmenter('zh-CN', { granularity: 'word' })
  : null

export function openPdf(source, signal, onProgress) {
  signal?.throwIfAborted()
  const task = getDocument({
    ...(typeof source === 'string' ? { url: source, withCredentials: true, rangeChunkSize: 1 << 20 } : { data: source }),
    cMapUrl: `${pdfAssets}cmaps/`,
    iccUrl: `${pdfAssets}iccs/`,
    standardFontDataUrl: `${pdfAssets}standard_fonts/`,
    wasmUrl: `${pdfAssets}wasm/`
  })
  if (onProgress) task.onProgress = onProgress
  signal?.addEventListener('abort', () => void task.destroy().catch(() => {}), { once: true })
  return task.promise
}

export async function renderPdfPage(pdf, number, signal, targetWidth = 0) {
  const started = performance.now()
  const page = await pdf.getPage(number)
  signal.throwIfAborted()
  const rendering = performance.now()
  const kind = targetWidth ? '高清' : '预览'
  console.info('[PDF] 获取页面', number, kind, { 耗时ms: Math.round(rendering - started) })
  const size = page.getViewport({ scale: 1 })
  const longest = Math.max(size.width, size.height)
  // 仅当前页按屏幕密度重绘，限制大屏、高倍缩放时的画布内存。
  const scale = targetWidth
    ? Math.min(targetWidth / size.width, 8192 / longest, Math.sqrt(12_000_000 / (size.width * size.height)))
    : Math.min(3, MAX_SIDE / longest)
  const viewport = page.getViewport({ scale })
  const canvas = document.createElement('canvas')
  canvas.width = Math.max(1, Math.round(viewport.width))
  canvas.height = Math.max(1, Math.round(viewport.height))
  const task = page.render({ canvas, viewport })
  const cancel = () => task.cancel()
  signal.addEventListener('abort', cancel, { once: true })
  try {
    await task.promise
    console.info('[PDF] 绘制完成', number, kind, { 耗时ms: Math.round(performance.now() - rendering) })
    return canvas
  } finally {
    signal.removeEventListener('abort', cancel)
  }
}

// PDF 字体描述中的 ascent 可能包含很大的行间留白。横排汉字按基线和
// 浏览器测得的字形边界定位，保留 PDF 的横向坐标和原始引用偏移。
function textBand(ctx, style, transform, value, pageHeight) {
  const em = Math.hypot(transform[2], transform[3])
  const baseline = transform[5]
  let above = style?.ascent ?? 0.8
  let below = 1 - above
  if (ctx && !style?.vertical && transform[1] === 0 && /\p{Script=Han}/u.test(value)) {
    ctx.font = `100px ${style?.fontFamily || 'sans-serif'}`
    const metrics = ctx.measureText(value)
    const ascent = metrics.actualBoundingBoxAscent / 100
    const descent = metrics.actualBoundingBoxDescent / 100
    if (ascent + descent > 0.5 && ascent + descent < 1.3) {
      above = ascent + 0.04
      below = descent + 0.04
    }
  }
  const top = Math.max(0, baseline - em * above)
  const bottom = Math.min(pageHeight, baseline + em * below)
  return { y: top / pageHeight, height: Math.max(0, bottom - top) / pageHeight }
}

export function createPdfPageReader(pdf, signal) {
  const previews = new Map()
  let activePage = 0

  function discard(number, entry) {
    previews.delete(number)
    entry.controller.abort()
  }

  function load(number) {
    let entry = previews.get(number)
    if (entry) {
      previews.delete(number)
      previews.set(number, entry)
      return entry.ready
    }
    const controller = new AbortController()
    entry = { controller, rendered: false, ready: null }
    entry.ready = renderPdfPage(pdf, number, controller.signal).then(canvas => {
      entry.rendered = true
      return canvas
    }).catch(error => {
      if (previews.get(number) === entry) previews.delete(number)
      throw error
    })
    previews.set(number, entry)
    if (previews.size > PDF_PREVIEW_CACHE_PAGES) {
      for (const [oldPage, oldEntry] of previews) {
        if (oldPage !== activePage && oldPage !== number) {
          discard(oldPage, oldEntry)
          break
        }
      }
    }
    return entry.ready
  }

  signal.addEventListener('abort', () => {
    for (const [number, entry] of previews) discard(number, entry)
  }, { once: true })

  return {
    renderAtWidth(number, width, renderSignal) {
      return renderPdfPage(pdf, number, renderSignal, width)
    },
    show(number) {
      signal.throwIfAborted()
      activePage = number
      const ready = previews.get(number)?.rendered
      console.info('[PDF] 请求页面', number, ready ? '命中缓存' : previews.has(number) ? '等待预加载' : '新请求')
      for (const [pendingPage, entry] of previews) {
        if (!entry.rendered && pendingPage !== number && (!ready || pendingPage < number || pendingPage > number + PDF_LOOKAHEAD)) {
          discard(pendingPage, entry)
        }
      }
      return load(number)
    },
    async warmNext(number) {
      const last = Math.min(pdf.numPages, number + PDF_LOOKAHEAD)
      for (let next = number + 1; next <= last; next++) {
        if (signal.aborted || activePage !== number || document.hidden) return
        try {
          await load(next)
        } catch {
          return
        }
      }
    },
    async textLayer(number) {
      const page = await pdf.getPage(number)
      const viewport = page.getViewport({ scale: 1 })
      const { items, styles } = await page.getTextContent()
      const measure = document.createElement('canvas').getContext('2d')
      let text = ''
      const boxes = []
      for (const [i, item] of items.entries()) {
        if (text.length >= MAX_PREVIEW_TEXT) break
        if (!item.str?.trim()) {
          if (item.hasEOL && text) text += '\n'
          continue
        }
        const value = item.str.slice(0, MAX_PREVIEW_TEXT - text.length)
        if (!value) break
        const transform = Util.transform(viewport.transform, item.transform)
        const band = textBand(measure, styles[item.fontName], transform, value, viewport.height)
        const start = text.length
        // PDF.js 可能把连续汉字逐字拆开。仅省略片段间人为补的空格，
        // 保留原文空白与换行，并在计算下一个选区偏移前完成拼接。
        const joinHan = /\p{Script=Han}$/u.test(value) && /^\p{Script=Han}/u.test(items[i + 1]?.str ?? '')
        text += value + (item.hasEOL ? '\n' : joinHan ? '' : ' ')
        const x = transform[4] / viewport.width
        const width = item.width / viewport.width
        for (const { index, segment } of wordBoundaries?.segment(value) ?? [{ index: 0, segment: value }]) {
          if (!segment.trim()) continue
          boxes.push({
            start: start + index, end: start + index + segment.length,
            x: Math.max(0, x + width * index / item.str.length),
            width: width * segment.length / item.str.length, ...band
          })
        }
      }
      return { text: text.trimEnd(), boxes }
    }
  }
}

async function pageText(page) {
  const { items } = await page.getTextContent()
  return items.map(item => item.str == null ? '' : item.str + (item.hasEOL ? '\n' : ' ')).join('').trim()
}

export async function extractPdfText(file) {
  const controller = new AbortController()
  try {
    const pdf = await openPdf(await file.arrayBuffer(), controller.signal)
    const pages = []
    let length = 0
    for (let number = 1; number <= pdf.numPages; number++) {
      const page = await pdf.getPage(number)
      const text = await pageText(page)
      length += text.length + 2
      if (length > 200_000) return null
      pages.push(text)
      page.cleanup()
    }
    return pages.join('\n\n').trim()
  } finally {
    controller.abort()
  }
}
