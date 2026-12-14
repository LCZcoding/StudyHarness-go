import { computed, nextTick, ref, shallowRef, watch } from 'vue'

export const zoomSteps = [50, 75, 100, 125, 150, 175, 200, 225, 250, 275, 300]

function readPosition(key) {
  try {
    const data = key && JSON.parse(localStorage.getItem(key))
    if (typeof data === 'number') return { page: data }
    return data || {}
  } catch {
    return {}
  }
}

export function useReaderPosition(detail, account, route, collapsed) {
  const viewport = ref(null)
  const mode = ref('auto')
  const baseCanvas = shallowRef(null)
  const sharpCanvas = shallowRef(null)
  const key = computed(() => account.value && detail.value?.id
    ? 'study-reader-page:' + JSON.stringify([account.value, detail.value.id])
    : null)
  const saved = computed(() => readPosition(key.value))
  const page = computed(() => {
    const valid = n => Number.isInteger(n) && n >= 1 && n <= detail.value?.pageCount
    const requested = Number(route.query.page)
    if (valid(requested)) return requested
    return valid(saved.value.page) ? saved.value.page : 1
  })
  watch(key, () => {
    const value = saved.value.mode
    mode.value = ['width', 'page', ...zoomSteps].includes(value) ? value : 'auto'
  }, { flush: 'sync' })

  const sheetWidth = computed(() => {
    const canvas = baseCanvas.value
    const portrait = detail.value?.format === 'PDF' && canvas && canvas.height > canvas.width
    if (typeof mode.value === 'number') return mode.value + '%'
    if (mode.value === 'width' || (mode.value === 'auto' && portrait)) return '100%'
    return undefined
  })
  function zoom(direction) {
    const box = viewport.value
    if (!box) return
    const percent = Math.round(100 * box.firstElementChild.offsetWidth / box.clientWidth)
    mode.value = direction > 0
      ? zoomSteps.find(n => n > percent) ?? 300
      : zoomSteps.findLast(n => n < percent) ?? 50
  }

  let current = null
  function savePosition() {
    const box = viewport.value
    if (!box || !current || !key.value || !baseCanvas.value) return
    const range = box.scrollHeight - box.clientHeight
    current.top = range > 0 ? box.scrollTop / range : 0
    try {
      localStorage.setItem(key.value, JSON.stringify({ page: current.page, mode: mode.value, top: current.top }))
    } catch {
      // 存储不可用时仍可继续阅读。
    }
  }

  // 首次打开恢复进度，滚轮向上跨页时从上一页末尾接着读。
  watch(key, () => { current = null }, { flush: 'sync' })
  async function showPage(reader, number, canvas, signal, startAtBottom) {
    baseCanvas.value = canvas
    await nextTick()
    const box = viewport.value
    if (signal.aborted || !box) return
    const top = startAtBottom ? 1 : !current && saved.value.page === number ? saved.value.top : 0
    current = { page: number, top: 0 }
    box.scrollTop = (Number.isFinite(top) ? top : 0) * (box.scrollHeight - box.clientHeight)
    savePosition()

    // 缓存只保留普通预览。滚动、缩放期间沿用已有图像，新图就绪后再替换。
    let timer, render
    const observer = new ResizeObserver(([entry]) => {
      clearTimeout(timer)
      render?.abort()
      const width = Math.ceil(entry.contentRect.width * window.devicePixelRatio)
      if (width <= canvas.width) {
        sharpCanvas.value = null
        return
      }
      timer = setTimeout(async () => {
        const controller = new AbortController()
        render = controller
        try {
          const image = await reader.renderAtWidth(number, width, controller.signal)
          if (!controller.signal.aborted) sharpCanvas.value = image
        } catch {
          // 高分辨率重绘失败时继续使用已有预览。
        }
      }, 140)
    })
    observer.observe(box.firstElementChild)
    signal.addEventListener('abort', () => {
      observer.disconnect()
      clearTimeout(timer)
      render?.abort()
      sharpCanvas.value = null
    }, { once: true })
  }

  watch([mode, collapsed], async () => {
    const box = viewport.value
    if (!box || !current) return
    const y = current.top
    const x = (box.scrollLeft + box.clientWidth / 2) / box.scrollWidth
    await nextTick()
    if (box !== viewport.value) return
    box.scrollTop = y * (box.scrollHeight - box.clientHeight)
    box.scrollLeft = x * box.scrollWidth - box.clientWidth / 2
    savePosition()
  })

  return { page, viewport, mode, sheetWidth, zoom, baseCanvas, sharpCanvas, showPage, savePosition }
}
