<template>
  <div class="document-reader">
    <AnnotationLinks ref="links" :tree="annotationTree" :expanded="expanded" @activate="activate" />
    <header class="reader-head">
      <div class="document-heading">
        <BackLink :to="{ name: 'materials', query: { folder: route.query.folder } }" />
        <h1 :title="detail?.filename">{{ detail?.filename || '文档阅读' }}</h1>
        <small v-if="detail" style="flex:none" title="累计前台阅读时长">阅读 {{ duration(detail.id) }}</small>
      </div>
      <button v-if="detail" type="button" class="control" :aria-expanded="!collapsed" aria-controls="reader-margin"
        @click="collapsed = !collapsed">{{ collapsed ? '展开批注' : '收起批注' }}</button>
      <a v-if="detail" class="control" :href="studyOriginalUrl(detail.id)" download>下载原件</a>
    </header>

    <p v-if="detailError" class="notice" role="alert">{{ detailError }}</p>
    <p v-else-if="!detail" class="notice" role="status">正在加载文档…</p>
    <main v-else class="reader-body" :class="{ collapsed }">
      <section class="preview">
        <div class="preview-tools">
          <div class="zoom-tools">
            <span>{{ detail.format }} · 第 {{ page }} {{ unit }}</span>
            <button class="control" aria-label="缩小" :disabled="!hasPreview || mode === 50" @click="zoom(-1)">−</button>
            <select v-model="mode" class="control" aria-label="缩放模式" title="100% 为阅读区宽度">
              <option value="auto">自动适配</option>
              <option value="width">适应宽度</option>
              <option value="page">适应整页</option>
              <option v-for="n in zoomSteps" :key="n" :value="n">{{ n }}%</option>
            </select>
            <button class="control" aria-label="放大" :disabled="!hasPreview || mode === 300" @click="zoom(1)">+</button>
          </div>
          <nav class="pagination" aria-label="文档页码">
            <select aria-label="跳转到页码" :value="page" :disabled="asking" @change="go(Number($event.target.value))">
              <option v-for="n in detail.pageCount" :key="n" :value="n">
                第 {{ n }} / {{ detail.pageCount }} {{ unit }}{{ counts.get(n) ? ' · ' + counts.get(n) + ' 条批注' : '' }}
              </option>
            </select>
          </nav>
          <div class="controls">
            <button type="button" class="control ask-page" :disabled="!hasPreview || asking" @click="pickWholePage">整页问 AI</button>
            <button
              type="button" class="control outline" :disabled="!hasPreview || asking" :aria-pressed="selecting"
              @click="toggleRegion"
            >{{ selecting ? '取消框选' : '框选问 AI' }}</button>
          </div>
        </div>
        <p v-if="cacheNotice" class="selection-hint" role="status">{{ cacheNotice }}</p>
        <p v-if="selecting" class="selection-hint" role="status">在图像上拖动，框住要让 AI 阅读的区域。</p>
        <div ref="previewBox" class="desk" @wheel="onPageWheel">
          <button type="button" class="control turn" aria-label="上一页" :disabled="page === 1 || asking" @click="go(page - 1)">‹</button>
          <div v-if="hasPreview" ref="viewport" class="page-scroll" @scroll="savePosition">
            <StudyPagePreview
              ref="pagePreview" :style="{ width: sheetWidth }" :key="detail.id + ':' + page"
              :canvas="pageCanvas" :display-canvas="sharpCanvas" :label="'第 ' + page + ' ' + unit + '预览'"
              :selecting="selecting" :region="shownRegion" :saved-regions="savedRegions" @region="pickRegion"
              :text-boxes="pageText ? textBoxes : []" :page-text="pageText" :text-range="shownTextRange" :ranges="ranges" @pick="links.choose($event)"
              :text-selection-disabled="asking" @text-selection="setPreviewSelection"
            >
              <div
                v-if="previewSelection" class="slide-ask" :class="{ 'slide-ask-open': inlineQuestion }"
                :style="inlineQuestionPosition" @pointerdown.stop @keydown.esc.prevent.stop="closePreviewQuestion"
              >
                <p v-if="previewSelection.quote.length > MAX_TEXT_QUOTE" class="slide-ask-limit" role="status">
                  最多引用 {{ MAX_TEXT_QUOTE }} 字，请缩小选区。
                </p>
                <button v-else-if="!inlineQuestion" type="button" class="control send slide-ask-trigger" @click="pickPreviewText">
                  问 AI
                </button>
                <form v-else class="inline-composer" @submit.prevent="submit">
                  <div class="section-head">
                    <label for="slide-question">问 AI</label>
                    <button type="button" class="text-action" :disabled="asking" @click="closePreviewQuestion">取消</button>
                  </div>
                  <blockquote class="citation">{{ previewSelection.quote }}</blockquote>
                  <textarea
                    id="slide-question" ref="inlineQuestionBox" v-model="question" @keydown="askKey($event, submit)" rows="2" maxlength="500" :disabled="asking"
                    aria-label="就选中文字提问" placeholder="你想了解什么？Enter 发送，Shift + Enter 换行"
                  ></textarea>
                  <p v-if="askError" class="error" role="alert">{{ askError }}</p>
                  <button type="submit" class="control send" :disabled="!question.trim() || asking">
                    {{ asking ? '正在生成批注…' : '发送' }}
                  </button>
                </form>
              </div>
            </StudyPagePreview>
          </div>
          <p v-else-if="previewError" class="notice" role="alert">{{ previewError }}</p>
          <div v-else-if="pdfDownload" class="notice pdf-download">
            <span>{{ pdfDownloadLabel }}</span>
            <progress aria-label="PDF 下载进度" :value="pdfDownload.total ? pdfDownload.loaded : undefined"
              :max="pdfDownload.total || 1"></progress>
          </div>
          <div v-else-if="previewLoading" class="notice pdf-download">
            <span role="status">{{ detail.format === 'PDF' ? '正在绘制页面…' : '正在准备课件预览，首次打开需要转换…' }}</span>
            <progress aria-label="正在准备页面预览"></progress>
            <span>已等待 {{ previewSeconds }} 秒</span>
          </div>
          <button type="button" class="control turn" aria-label="下一页" :disabled="page === detail.pageCount || asking" @click="go(page + 1)">›</button>
        </div>
      </section>

      <aside v-show="!collapsed" id="reader-margin" ref="margin" class="margin" aria-label="本页文字与批注">
        <section class="text-panel">
          <div class="section-head">
            <h2>本页文字</h2>
            <button
              v-if="draftSelection" type="button" class="text-action" :disabled="asking"
              @pointerdown.prevent @click="pickText()"
            >引用所选文字 →</button>
          </div>
          <p v-if="textLoading" class="hint">正在提取文字…</p>
          <p v-else-if="textError" class="hint" role="alert">{{ textError }}</p>
          <p v-else-if="!pageText" class="hint">这页没有可选文字，可用整页或框选提问。</p>
          <template v-else>
            <p class="hint">选中文字后，点击「引用所选文字」。</p>
            <div
              ref="textBox" class="page-text" tabindex="0" aria-label="可选中的页面文字"
              @pointerup="readSelection" @keyup="readSelection"
            ><template v-for="(segment, i) in textSegments" :key="i"><mark v-if="segment.hit" :data-notes="segment.ids.join(',')">{{ segment.text }}</mark><template v-else>{{ segment.text }}</template></template></div>
          </template>
          <p v-if="!choice && askError" class="error" role="alert">{{ askError }}</p>
        </section>

        <form v-if="choice && !inlineQuestion && !choice.parentId" class="composer" @submit.prevent="submit">
          <div class="section-head">
            <label for="document-question">问 AI</label>
            <button type="button" class="text-action" :disabled="asking" @click="clearChoice">清除引用</button>
          </div>
          <blockquote class="citation">{{ choice.quote }}</blockquote>
          <textarea
            id="document-question" ref="questionBox" v-model="question" @keydown="askKey($event, submit)" rows="3" maxlength="500" :disabled="asking"
            placeholder="你想了解什么？Enter 发送，Shift + Enter 换行"
          ></textarea>
          <p v-if="askError" class="error" role="alert">{{ askError }}</p>
          <button type="submit" class="control send" :disabled="!question.trim() || asking">
            {{ asking ? '正在生成批注…' : '发送' }}
          </button>
        </form>

        <section class="annotations" @pointerup="readFollowUpSelection" @keyup="readFollowUpSelection">
          <div class="section-head">
            <h2>本页批注</h2>
            <span class="count">{{ pageAnnotations.length }}</span>
          </div>
          <p v-if="asking" role="status"><i class="study-spinner"></i> 正在思考… {{ question }}</p>
          <p v-if="annotationError" class="error" role="alert">{{ annotationError }}</p>
          <p v-if="annotationsLoading" class="hint">正在加载批注…</p>
          <p v-else-if="!annotationError && !pageAnnotations.length" class="hint">这页还没有批注。</p>
          <p v-if="pageAnnotations.length" class="hint">在批注答案里选中文字即可继续追问。</p>
          <div v-for="note in pageAnnotations" :key="note.id" class="saved-card">
            <button
              v-if="note.blockKey !== 'p-' + page + '-v'"
              type="button" class="text-action locate" :aria-pressed="activeAnnotation?.id === note.id"
              @click="locate(note)"
            >{{ Number.isInteger(textOffsetOf(note)) ? '定位文字' : '定位选区' }}</button>
            <AnnotationCard :annotation="note" :answer-limit="16000" @changed="loadAnnotations" @error="annotationError = $event">
              <template #answer="{ annotation }">
                <DocumentAnnotationAnswer :text="annotation.answer" :quotes="annotation.children.map(child => child.quote)" />
              </template>
            </AnnotationCard>
          </div>
        </section>
      </aside>
    </main>
    <form v-if="choice?.parentId" ref="followUpPanel" class="inline-composer follow-up-ask" :style="followUpPosition"
      @submit.prevent="submit" @keydown.esc.prevent.stop="cancelFollowUp">
      <div class="section-head">
        <label for="document-follow-up">在解释里追问</label>
        <button type="button" class="text-action" :disabled="asking" @click="cancelFollowUp">取消</button>
      </div>
      <blockquote class="citation">V{{ choice.parentVersion }} · {{ choice.quote }}</blockquote>
      <FollowupHints v-if="!question && !asking" @pick="question = $event" />
      <textarea id="document-follow-up" v-model="question" @keydown="askKey($event, submit)" rows="3" maxlength="500" :disabled="asking"
        placeholder="你想继续了解什么？"
      ></textarea>
      <p v-if="askError" class="error" role="alert">{{ askError }}</p>
      <button type="submit" class="control send" :disabled="!question.trim() || asking">
        {{ asking ? '正在追问…' : '追问' }}
      </button>
    </form>
  </div>
</template>

<script setup>
import { useReadingTime, duration } from '../utils/readingTime.js'
import BackLink from '../components/BackLink.vue'
import AnnotationLinks from '../components/AnnotationLinks.vue'
import { askKey } from '../utils/askKey.js'
import { computed, provide, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import FollowupHints from '../components/FollowupHints.vue'
import AnnotationCard from '../components/AnnotationCard.vue'
import DocumentAnnotationAnswer from '../components/DocumentAnnotationAnswer.vue'
import StudyPagePreview from '../components/StudyPagePreview.vue'
import { getStudyDocument, studyOriginalUrl, studyPdfUrl } from '../api/studyDocuments.js'
import { ask, get as getAnnotations } from '../api/annotations.js'
import { currentUserId } from '../stores/auth.js'
import { messageOf, redirectOn401 } from '../utils/apiError.js'
import { computeAskPosition } from '../utils/annotationAskPosition.js'
import { provideExpandedIds } from '../utils/annotationExpand.js'
import { buildAnnotationTree, depthOf } from '../utils/annotationResolve.js'
import { loadCachedDocument, saveCachedDocument, watchDocumentEvents } from '../utils/documentCache.js'
import { useReaderPosition, zoomSteps } from '../utils/useReaderPosition.js'

const route = useRoute()
const router = useRouter()
const id = computed(() => route.params.documentId)
const detail = ref(null)
const detailError = ref('')
const unit = computed(() => detail.value?.format === 'PDF' ? '页' : '张')
const collapsed = ref(false)
const { page, viewport, mode, sheetWidth, zoom, baseCanvas: pageCanvas, sharpCanvas, showPage, savePosition } =
  useReaderPosition(detail, currentUserId, route, collapsed)

const cacheNotice = ref('')
const pagePreview = ref(null)
const hasPreview = computed(() => Boolean(pageCanvas.value))
const previewError = ref('')
useReadingTime(() => hasPreview.value && !previewError.value ? detail.value?.id : null, 'study')
const previewLoading = ref(false)
const previewSeconds = ref(0)
const pdfDownload = ref(null)
const mebibytes = (bytes) => (bytes / (1024 * 1024)).toFixed(1)
const pdfDownloadLabel = computed(() => {
  const { loaded, total } = pdfDownload.value
  if (total) return `正在下载完整 PDF（${mebibytes(loaded)} / ${mebibytes(total)} MB）`
  return loaded ? `正在下载完整 PDF（已下载 ${mebibytes(loaded)} MB）` : '正在下载完整 PDF…'
})
const pageText = ref('')
const textBoxes = ref([])
const textLoading = ref(false)
const textError = ref('')
const textBox = ref(null)
const previewBox = ref(null)
const margin = ref(null)
const questionBox = ref(null)
const inlineQuestionBox = ref(null)
const followUpPanel = ref(null)
const followUpPosition = ref({})
const selecting = ref(false)
const draftSelection = ref(null)
const previewSelection = ref(null)
const inlineQuestion = ref(false)
const choice = ref(null)
const question = ref('')
const asking = ref(false)
const askError = ref('')
const activeAnnotation = ref(null)
const annotations = ref([])
const expanded = provideExpandedIds()
const annotationError = ref('')
const annotationsLoading = ref(false)
let annotationRequest = 0
let pdfReader = null
const PREVIEW_NOTICE_DELAY_MS = 120
const MAX_TEXT_QUOTE = 300
let wheelBackTarget = null
let lastWheelTime = -Infinity
let wheelDistance = 0
let turnedDirection = 0

async function openPreview(document, userId, signal) {
  const started = performance.now()
  const [renderer, cached] = await Promise.all([import('../utils/pdfPreview.js'), loadCachedDocument(userId, document.id)])
  signal.throwIfAborted()
  const source = cached ? await cached.arrayBuffer() : studyPdfUrl(document.id)
  const opening = performance.now()
  const origin = cached ? '本地缓存' : '网络'
  const pdf = await renderer.openPdf(source, signal, cacheProgress)
  signal.throwIfAborted()
  console.info('[PDF] 文档就绪', origin, {
    准备耗时ms: Math.round(opening - started),
    初始化和解析含等数据ms: Math.round(performance.now() - opening)
  })
  pdfDownload.value = null
  // getDownloadInfo 只等待 PDF.js 自然下载完成，提前调用 getData 会强制请求所有缺失块。
  const downloaded = cached ? null : pdf.getDownloadInfo().then(({ length }) => {
    if (!signal.aborted) console.info('[PDF] 完整下载', { bytes: length, 从打开到下载完成ms: Math.round(performance.now() - opening) })
    return true
  }).catch(() => false)
  let saving = false
  async function cacheAfterDisplay() {
    if (!downloaded || !userId || saving) return
    saving = true
    const canSave = () => !signal.aborted && currentUserId.value === userId
    try {
      const complete = await downloaded
      if (!canSave()) return
      if (!complete) throw new Error('PDF 下载未完成')
      const data = await pdf.getData()
      if (canSave()) await saveCachedDocument(userId, document, new Blob([data], { type: 'application/pdf' }), canSave)
    } catch {
      if (canSave()) cacheNotice.value = '无法将预览存入浏览器，本次仍可在线阅读。'
    }
  }
  return { reader: renderer.createPdfPageReader(pdf, signal), cacheAfterDisplay }

  function cacheProgress({ loaded, total }) {
    if (!signal.aborted && !pageCanvas.value) pdfDownload.value = { loaded, total }
  }
}

const pageOf = (note) => Number(/^p-(\d+)(?:-|$)/.exec(note.blockKey)?.[1])
const textOffsetOf = (note) => Number(/^p-\d+-t-(\d+)$/.exec(note.blockKey)?.[1])
const annotationTree = computed(() => buildAnnotationTree(annotations.value))
const pageAnnotations = computed(() => [...annotationTree.value.values()]
  .filter(note => !note.parentId && pageOf(note) === page.value))
const counts = computed(() => {
  const result = new Map()
  for (const note of annotations.value) {
    if (note.parentId) continue
    const number = pageOf(note)
    result.set(number, (result.get(number) || 0) + 1)
  }
  return result
})
const savedTextRange = computed(() => {
  const note = activeAnnotation.value
  const offset = note ? textOffsetOf(note) : choice.value?.offset
  const quote = note?.quote || choice.value?.quote
  if (!Number.isInteger(offset) || !quote) return null
  if (pageText.value.startsWith(quote, offset)) return { offset, end: offset + quote.length, quote }
  return note ? findLegacyQuote(quote, pageText.value) : null
})
const shownTextRange = computed(() => previewSelection.value || savedTextRange.value)
const inlineQuestionPosition = computed(() => {
  const { x, y, height } = previewSelection.value
  const above = y > 0.55
  return { '--ask-x': `${x * 100}%`, '--ask-y': `${(above ? y : y + height) * 100}%`,
    '--ask-shift': above ? 'calc(-100% - 6px)' : '6px' }
})
const links = ref()
function activate(note) {
  if (pageOf(note) !== page.value) return
  collapsed.value = false
  activeAnnotation.value = note
}
const ranges = computed(() => pageAnnotations.value.flatMap(note => {
  const offset = textOffsetOf(note)
  if (!Number.isInteger(offset) || !pageText.value || !note.quote) return []
  const match = pageText.value.startsWith(note.quote,offset)
    ? {offset,end:offset+note.quote.length} : findLegacyQuote(note.quote,pageText.value)
  return match ? [{...match,id:note.id}] : []
}))
const textSegments = computed(() => {
  const text = pageText.value
  const all = [...ranges.value]
  if (savedTextRange.value) all.push(savedTextRange.value)
  const edges = [...new Set([0,text.length,...all.flatMap(r=>[r.offset,r.end])])].sort((a,b)=>a-b)
  return edges.slice(1).map((end,i)=>{
    const start = edges[i]
    const matches = all.filter(r=>r.offset<=start && r.end>=end)
    return {text:text.slice(start,end), hit:!!matches.length, ids:matches.map(r=>r.id).filter(Boolean)}
  })
})
watch([page,()=>detail.value?.id,()=>route.query.annotation],async()=>{
  await nextTick()
  const id=Number(route.query.annotation)
  if(pageOf(annotationTree.value.get(id)||{})===page.value) links.value?.focus(id)
})
function imageRegion(note) {
  const match = /^p-\d+-v-(\d+)-(\d+)-(\d+)-(\d+)$/.exec(note.blockKey)
  if (!match) return null
  const [, x, y, width, height] = match.map(Number)
  if (!width || !height || x + width > 1001 || y + height > 1001) return null
  return { x, y, width, height }
}
async function recoverImage(note) {
  if (!/^p-\d+-v(?:-|$)/.test(note.blockKey)) return
  const region = imageRegion(note)
  if (pageOf(note) !== page.value || (!region && !note.blockKey.endsWith('-v')) || !pagePreview.value)
    throw new Error('无法恢复原图，请重新打开批注所在页面')
  return pagePreview.value.capture(region)
}
provide('annotationImage', recoverImage)
provide('annotationFollow', (note, parentVersion, range) => {
  if (asking.value) return
  closePreviewQuestion()
  question.value = askError.value = ''
  choice.value = { key: note.blockKey, quote: '整条回答', parentId: note.id, parentVersion, range }
})
const shownRegion = computed(() => activeAnnotation.value
  ? imageRegion(activeAnnotation.value) : choice.value?.region)
const savedRegions = computed(() => {
  const regions = new Map()
  for (const note of pageAnnotations.value) {
    if (note.blockKey === activeAnnotation.value?.blockKey || regions.has(note.blockKey)) continue
    const region = imageRegion(note)
    if (region) regions.set(note.blockKey, region)
  }
  return [...regions.values()]
})

watch([id, currentUserId], async ([documentId, userId], _, onCleanup) => {
  const controller = new AbortController()
  const { signal } = controller
  const stopPreview = () => controller.abort()
  const unsubscribe = watchDocumentEvents(deletion => {
    if (deletion?.type !== 'document' || !userId || deletion.account !== userId || deletion.documentId !== documentId) return
    stopPreview()
    detail.value = null
    void router.replace({ name: 'materials', query: { folder: route.query.folder } })
  })
  onCleanup(() => {
    unsubscribe()
    stopPreview()
  })
  detail.value = null
  pdfReader = null
  pdfDownload.value = null
  cacheNotice.value = ''
  detailError.value = ''
  annotations.value = []
  expanded.clear()
  if (!documentId) return
  loadAnnotations()
  try {
    const document = await getStudyDocument(documentId)
    if (!signal.aborted) {
      pdfReader = openPreview(document, userId, signal)
      detail.value = document
    }
  } catch (e) {
    if (!signal.aborted && !redirectOn401(e, router, route)) {
      detailError.value = messageOf(e, '文档加载失败')
    }
  }
}, { immediate: true })

watch([() => detail.value?.id, page], ([documentId, number], _, onCleanup) => {
  const controller = new AbortController()
  const { signal } = controller
  let noticeTimer, elapsedTimer
  previewSeconds.value = 0
  onCleanup(() => {
    controller.abort()
    clearTimeout(noticeTimer)
    clearInterval(elapsedTimer)
  })
  pageCanvas.value = null
  previewError.value = ''
  previewLoading.value = false
  pageText.value = ''
  textBoxes.value = []
  textError.value = ''
  textLoading.value = !!documentId
  question.value = ''
  clearChoice()
  if (!documentId) return
  const startAtBottom = wheelBackTarget === number
  wheelBackTarget = null
  const startPreviewNotice = () => {
    const started = Date.now()
    noticeTimer = setTimeout(() => { previewLoading.value = true }, PREVIEW_NOTICE_DELAY_MS)
    elapsedTimer = setInterval(() => { previewSeconds.value = Math.floor((Date.now() - started) / 1000) }, 1000)
  }
  const finishPreview = () => {
    if (signal.aborted) return
    clearTimeout(noticeTimer)
    clearInterval(elapsedTimer)
    previewLoading.value = false
  }
  const showPreviewError = error => {
    if (!signal.aborted && !redirectOn401(error, router, route)) {
      if (detail.value?.format !== 'PDF' && error?.status === 503) {
        previewError.value = '课件预览服务不可用，请联系管理员检查 LibreOffice Impress。你可以先下载原件。'
      } else if (error?.status === 504) {
        previewError.value = '课件预览超时，请稍后重试，或先下载原件。'
      } else if (error?.status === 422) {
        previewError.value = '课件转换失败，请检查文件是否完整、加密或过大。'
      } else {
        previewError.value = '这一页无法预览。可尝试重新加载文档。'
      }
    }
  }
  startPreviewNotice()
  const requestedAt = performance.now()
  pdfReader.then(async ({ reader, cacheAfterDisplay }) => {
    if (signal.aborted) return
    const readyAt = performance.now()
    const canvas = await reader.show(number)
    if (signal.aborted) return
    await showPage(reader, number, canvas, signal, startAtBottom)
    if (signal.aborted) return
    finishPreview()
    console.info('[PDF] 页面显示', number, {
      等待阅读器ms: Math.round(readyAt - requestedAt),
      翻页到显示ms: Math.round(performance.now() - requestedAt)
    })
    void cacheAfterDisplay()
    void reader.warmNext(number)
    try {
      const { text, boxes } = await reader.textLayer(number)
      if (!signal.aborted) {
        pageText.value = text
        textBoxes.value = boxes
      }
    } catch {
      if (!signal.aborted) textError.value = '这一页的文字加载失败'
    }
  }).catch(showPreviewError).finally(() => {
    finishPreview()
    if (!signal.aborted) textLoading.value = false
  })
}, { immediate: true })

function findLegacyQuote(originalQuote, canonical) {
  // Java 服务端和 PDF.js 的文字换行可能不同。只定位能够唯一匹配的旧引用。
  const quote = originalQuote.replace(/\s/g, '')
  if (!quote) return null
  let text = ''
  const offsets = []
  for (let i = 0; i < canonical.length; i++) {
    if (/\s/.test(canonical[i])) continue
    text += canonical[i]
    offsets.push(i)
  }
  const position = text.indexOf(quote)
  if (position < 0 || text.indexOf(quote, position + 1) >= 0) return null
  const offset = offsets[position]
  const end = offsets[position + quote.length - 1] + 1
  return { offset, end, quote: canonical.slice(offset, end) }
}

async function loadAnnotations() {
  const documentId = id.value
  const request = ++annotationRequest
  annotationError.value = ''
  annotationsLoading.value = true
  try {
    const rows = await getAnnotations('DOCUMENT', documentId)
    if (request === annotationRequest && documentId === id.value) {
      annotations.value = rows
      activeAnnotation.value = rows.find(note => note.id === activeAnnotation.value?.id) || null
      if (choice.value?.parentId && !annotationTree.value.has(choice.value.parentId)) cancelFollowUp()
    }
  } catch (e) {
    if (request === annotationRequest && documentId === id.value && !redirectOn401(e, router, route)) {
      annotationError.value = messageOf(e, '批注加载失败')
    }
  } finally {
    if (request === annotationRequest) annotationsLoading.value = false
  }
}

function go(number) {
  router.replace({ query: { ...route.query, page: String(number) } })
}

const pageSteps = { ArrowUp: -1, ArrowLeft: -1, ArrowDown: 1, ArrowRight: 1 }
function onPageKey(event) {
  const step = pageSteps[event.key]
  if (!step || event.defaultPrevented || event.isComposing || event.altKey || event.ctrlKey ||
      event.metaKey || event.shiftKey || !detail.value || asking.value || selecting.value) return
  if (event.target.isContentEditable || event.target.closest?.('input, textarea, select, dialog, [role="textbox"]')) return
  event.preventDefault()
  const target = page.value + step
  if (target >= 1 && target <= detail.value.pageCount) go(target)
}
onMounted(() => window.addEventListener('keydown', onPageKey))
onUnmounted(() => window.removeEventListener('keydown', onPageKey))

function onPageWheel(event) {
  if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey || event.buttons ||
      Math.abs(event.deltaY) <= Math.abs(event.deltaX) || event.target.closest('.slide-ask')) return
  const direction = Math.sign(event.deltaY)
  const now = performance.now()
  // 触控板的惯性事件可能延续到新一页，同一方向的一次手势只翻一页。
  if (now - lastWheelTime > 180 || direction !== Math.sign(wheelDistance)) {
    wheelDistance = 0
    turnedDirection = 0
  }
  lastWheelTime = now
  if (turnedDirection === direction) {
    event.preventDefault()
    return
  }
  const box = viewport.value
  if (!box) return
  const unit = event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? box.clientHeight : 1
  const delta = event.deltaY * unit
  const remaining = direction > 0 ? box.scrollHeight - box.clientHeight - box.scrollTop : box.scrollTop
  if (remaining > 1) {
    wheelDistance = 0
    if (!box.contains(event.target)) {
      event.preventDefault()
      box.scrollTop += delta
    }
    return
  }
  const target = page.value + direction
  if (target < 1 || target > detail.value.pageCount || asking.value || selecting.value ||
      choice.value || margin.value?.querySelector('.edit-box')) return
  event.preventDefault()
  wheelDistance += delta
  if (Math.abs(wheelDistance) < 32) return
  turnedDirection = direction
  wheelBackTarget = direction < 0 ? target : null
  go(target)
}

function selectionContext(text, offset, quote) {
  let start = Math.max(0, offset - 300)
  let end = Math.min(text.length, offset + quote.length + 300)
  // 与选区一样使用 UTF-16 下标，避免截断补充平面汉字和 emoji。
  if (/[\uDC00-\uDFFF]/.test(text.charAt(start))) start++
  if (/[\uDC00-\uDFFF]/.test(text.charAt(end))) end--
  return { start, text: text.slice(start, end) }
}

function readSelection() {
  const selection = window.getSelection()
  const container = textBox.value
  draftSelection.value = null
  if (!selection?.rangeCount || selection.isCollapsed || !container?.contains(selection.anchorNode)
      || !container.contains(selection.focusNode)) return
  const range = selection.getRangeAt(0)
  const raw = range.toString()
  const quote = raw.trim()
  if (!quote) return
  const prefix = document.createRange()
  prefix.selectNodeContents(container)
  prefix.setEnd(range.startContainer, range.startOffset)
  const offset = prefix.toString().length + raw.length - raw.trimStart().length
  draftSelection.value = { quote, offset }
}

function readFollowUpSelection(event) {
  if (asking.value || event.target.closest?.('button, textarea, input')) return
  const selection = window.getSelection()
  if (!selection?.rangeCount || selection.isCollapsed) return
  const answerOf = node => (node instanceof Element ? node : node?.parentElement)?.closest('.answer')
  const answer = answerOf(selection.anchorNode)
  if (!answer || answer !== answerOf(selection.focusNode) || !event.currentTarget.contains(answer)) return

  const parentId = Number(answer.closest('[data-annotation-id]')?.dataset.annotationId)
  const parent = annotationTree.value.get(parentId)
  const quote = selection.toString().trim()
  if (!parent || !quote) return
  if (quote.length > MAX_TEXT_QUOTE || depthOf(annotations.value, parentId) >= 8) {
    annotationError.value = quote.length > MAX_TEXT_QUOTE
      ? '选中的文字最多 300 字，请选短一点'
      : '追问链最多 8 层'
    return
  }

  const range = selection.getRangeAt(0).cloneRange()
  selection.removeAllRanges()
  closePreviewQuestion()
  selecting.value = false
  draftSelection.value = null
  annotationError.value = ''
  askError.value = ''
  question.value = ''
  choice.value = { key: parent.blockKey, quote, parentId, parentVersion: Number(answer.closest('[data-annotation-id]').dataset.version), range }
}

watch(() => choice.value?.range, (range, _, onCleanup) => {
  if (!range || !followUpPanel.value) return
  const position = () => {
    const selection = range.getBoundingClientRect()
    const rail = margin.value.getBoundingClientRect()
    const panel = followUpPanel.value.getBoundingClientRect()
    const { left, top } = computeAskPosition({
      viewport: { width: window.innerWidth, height: window.innerHeight }, selection, rail, panel
    })
    followUpPosition.value = { left: `${left}px`, top: `${top}px` }
  }
  position()
  followUpPanel.value.querySelector('textarea')?.focus({ preventScroll: true })
  window.addEventListener('scroll', position, true)
  window.addEventListener('resize', position)
  onCleanup(() => {
    window.removeEventListener('scroll', position, true)
    window.removeEventListener('resize', position)
  })
}, { flush: 'post' })

function cancelFollowUp() {
  if (asking.value) return
  choice.value = null
  question.value = ''
  askError.value = ''
}

function choose(selection, besidePreview = false) {
  if (!besidePreview) {
    collapsed.value = false
    closePreviewQuestion()
  }
  if (choice.value?.parentId) cancelFollowUp()
  choice.value = selection
  selecting.value = false
  draftSelection.value = null
  activeAnnotation.value = null
  askError.value = ''
  nextTick(() => (besidePreview ? inlineQuestionBox : questionBox).value?.focus())
}

function pickText(selection = draftSelection.value, besidePreview = false) {
  if (!selection) return
  const { quote, offset } = selection
  if (quote.length > MAX_TEXT_QUOTE) {
    askError.value = `一次最多引用 ${MAX_TEXT_QUOTE} 字，请缩小选中文字的范围。`
    return
  }
  window.getSelection()?.removeAllRanges()
  choose({ quote, offset, key: ['p', page.value, 't', offset].join('-') }, besidePreview)
}

function setPreviewSelection(selection) {
  if (asking.value) return
  closePreviewQuestion()
  previewSelection.value = selection
  if (selection) activeAnnotation.value = null
}

function pickPreviewText() {
  inlineQuestion.value = true
  pickText(previewSelection.value, true)
}

function closePreviewQuestion() {
  if (asking.value) return
  if (inlineQuestion.value) {
    choice.value = null
    askError.value = ''
  }
  inlineQuestion.value = false
  previewSelection.value = null
}

function toggleRegion() {
  closePreviewQuestion()
  selecting.value = !selecting.value
}

function pickWholePage() {
  choose({ quote: '整页图像', key: 'p-' + page.value + '-v' })
}

function pickRegion(region) {
  choose({
    quote: '框选图像',
    key: ['p', page.value, 'v', region.x, region.y, region.width, region.height].join('-'),
    region
  })
}

function clearChoice() {
  inlineQuestion.value = false
  previewSelection.value = null
  choice.value = null
  selecting.value = false
  draftSelection.value = null
  activeAnnotation.value = null
  askError.value = ''
}

function locate(note) {
  links.value?.focus(note.id, false)
  closePreviewQuestion()
  if (choice.value?.parentId) cancelFollowUp()
  selecting.value = false
  activeAnnotation.value = note
  nextTick(() => {
    const region = previewBox.value?.querySelector('.region')
    const marks = [...(previewBox.value?.querySelectorAll('[data-notes]') || []),
      ...(textBox.value?.querySelectorAll('mark') || [])]
    const anchor = Number.isInteger(textOffsetOf(note))
      ? marks.find(el=>el.dataset.notes?.split(',').includes(String(note.id))) || textBox.value
      : region || previewBox.value
    anchor?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  })
}

async function submit() {
  if (!choice.value || !question.value.trim() || asking.value) return
  const documentId = id.value
  const number = page.value
  const originalScroll = margin.value?.scrollTop
  const { key, quote, parentId, parentVersion, offset } = choice.value
  const prompt = question.value.trim()
  asking.value = true
  askError.value = ''
  try {
    const image = await recoverImage({ blockKey: key })
    if (id.value !== documentId || page.value !== number) return
    const note = await ask({ targetType: 'DOCUMENT', targetId: documentId, blockKey: key, quote,
      pageContext: !parentId && Number.isInteger(offset) ? selectionContext(pageText.value, offset, quote) : undefined,
      question: prompt, parentId, parentVersion }, image)
    if (id.value !== documentId) return
    if (page.value === number) {
      const original = activeAnnotation.value
      question.value = ''
      clearChoice()
      activeAnnotation.value = parentId ? original : note
      if (parentId) expanded.openAll([parentId])
    }
    annotations.value = [...annotations.value.filter(row => row.id !== note.id), note]
    if (page.value === number) {
      await nextTick()
      links.value?.focus(note.id, margin.value?.scrollTop === originalScroll)
    }
    loadAnnotations()
  } catch (e) {
    if (id.value === documentId && !redirectOn401(e, router, route) && page.value === number) {
      askError.value = messageOf(e, '批注生成失败，请稍后重试')
    }
  } finally {
    asking.value = false
  }
}
</script>

<style scoped>
.document-reader {
  --paper: light-dark(#eef3fa, #10151f);
  --panel: var(--surface);
  --edge: var(--line);
  --muted: var(--ink-soft);
  height: 100%;
  overflow: clip;
  display: flex;
  flex-direction: column;
  color: var(--ink);
  background: var(--paper);
}
.reader-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px 16px;
  padding: 6px clamp(12px, 1.5vw, 24px);
  background: var(--panel);
  border-bottom: 1px solid var(--edge);
}
.document-heading :deep(.back-link) { flex: none; }
.document-heading { min-width: 0; flex: 1; display: flex; align-items: center; gap: 12px; }
h1 {
  margin: 0;
  font-size: 17px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pagination, .controls { display: flex; align-items: center; gap: 6px; }
.pagination, .pagination select { min-width: 0; }
.pagination select, .control {
  min-height: 36px;
  padding: 6px 11px;
  border: 1px solid var(--edge);
  border-radius: var(--reader-radius);
  background: var(--panel);
  color: var(--ink);
  font-size: 13px;
  transition: background-color .14s, border-color .14s;
}
.turn { flex: none; padding: 0; width: 32px; min-height: 44px; font-size: 24px; line-height: 1; }
.control:hover:enabled, .control[aria-pressed="true"] { background: var(--surface-soft); }
.control:disabled, .text-action:disabled { cursor: default; opacity: .5; }
.reader-body {
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr) clamp(360px, 30%, 620px);
  flex: 1;
}
.reader-body.collapsed { grid-template-columns: minmax(0, 1fr); }
.zoom-tools { display: flex; align-items: center; gap: 4px; }
.zoom-tools span { margin-right: 8px; }
.zoom-tools button { font-size: 18px; padding: 2px 9px; }
.zoom-tools select { padding-inline: 6px; }
/* 先以可用宽度定位课件与文字层，再让预览和批注一起移入。 */
@media (prefers-reduced-motion: no-preference) {
  .reader-body { animation: reveal-reader 440ms cubic-bezier(.22,.72,.18,1); }
}
@keyframes reveal-reader {
  from { opacity: .35; transform: translateX(min(5vw, 72px)); }
  to { opacity: 1; transform: none; }
}
.preview, .margin { min-width: 0; overflow: auto; }
.preview {
  container-type: inline-size;
  --preview-gutter: clamp(8px, 1vw, 16px);
  display: flex;
  flex-direction: column;
}
.preview-tools {
  display: grid;
  grid-template-columns: 1fr auto 1fr;
  align-items: center;
  gap: 8px;
  padding: 6px var(--preview-gutter);
  color: var(--muted);
  font-size: 13px;
}
.controls { justify-self: end; }
@container (max-width: 880px) {
  .zoom-tools span { display: none; }
}
@container (max-width: 640px) {
  .preview-tools { grid-template-columns: auto 1fr; }
  .pagination { grid-row: 2; grid-column: 1 / -1; justify-self: center; }
  .controls { flex-wrap: wrap; justify-content: end; }
  .turn { width: 28px; }
}
@container (max-width: 420px) {
  .preview-tools { gap: 6px; }
  .preview-tools .control { padding-inline: 7px; }
  .zoom-tools select { max-width: 84px; }
  .desk { gap: 3px; padding-inline: 3px; }
  .page-scroll { scrollbar-width: thin; }
}
@container (max-width: 345px) {
  .preview-tools { grid-template-columns: 1fr; justify-items: center; }
  .controls { justify-self: center; }
}
.outline { color: var(--accent); border-color: var(--edge); }
.desk {
  --preview-max-height: 100cqh;
  flex: 1;
  min-height: 0;
  container-type: size;
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-content: safe center;
  gap: 6px;
  padding: 4px 6px 8px;
}
.page-scroll {
  min-width: 0;
  max-height: var(--preview-max-height);
  overflow: auto;
  scrollbar-gutter: stable both-edges;
  overflow-anchor: none;
}
.desk > .turn { align-self: center; }
.desk > .turn:last-child { grid-column: 3; }
.slide-ask {
  --ask-width: 5rem;
  position: absolute;
  z-index: 1;
  left: clamp(0px, var(--ask-x), max(0px, calc(100% - var(--ask-width))));
  top: var(--ask-y);
  transform: translateY(var(--ask-shift));
  max-width: 100%;
}
.slide-ask-open { --ask-width: 18rem; width: min(100%, var(--ask-width)); }
.follow-up-ask {
  position: fixed;
  z-index: 5;
  width: min(340px, calc(100vw - 24px));
  max-height: calc(100dvh - 24px);
  overflow: auto;
}
.slide-ask-trigger { margin: 0; white-space: nowrap; box-shadow: 0 2px 8px #19335e26; }
.inline-composer, .slide-ask-limit {
  padding: 10px 12px;
  border: 1px solid var(--edge);
  border-radius: var(--reader-radius);
  background: var(--panel);
  box-shadow: 0 3px 14px #19335e26;
}
.slide-ask-limit { width: max-content; max-width: 13rem; margin: 0; color: var(--accent); font-size: 12px; }
.selection-hint, .notice { margin: 0; color: var(--muted); font-size: 13px; }
.selection-hint { padding: 4px var(--preview-gutter) 10px; }
.notice { padding: 22px 16px; text-align: center; }
.pdf-download { display: grid; justify-items: center; gap: 8px; }
.pdf-download progress { width: min(240px, 100%); }
.margin { background: var(--panel); border-left: 1px solid var(--edge); }
.margin > * { padding: 18px; border-bottom: 1px solid var(--edge); }
.section-head { display: flex; justify-content: space-between; align-items: center; gap: 6px; }
.section-head h2, .section-head label { margin: 0; font-size: 15px; font-weight: 700; }
.text-action { padding: 3px 0; color: var(--accent); font-size: 12px; text-decoration: underline; text-underline-offset: 3px; }
.hint, .error { margin: 7px 0 0; color: var(--muted); font-size: 12px; line-height: 1.5; }
.error { color: light-dark(#8a321c, #ff9589); }
.page-text {
  margin-top: 10px;
  padding: 9px 10px;
  max-height: 186px;
  overflow: auto;
  border: 1px solid var(--edge);
  border-radius: var(--reader-radius);
  background: var(--surface-soft);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  user-select: text;
  font-size: 13px;
  line-height: 1.65;
}
.page-text mark { background: light-dark(#cfddff, #344e89); color: inherit; }
.citation {
  margin: 10px 0 0;
  padding: 5px 0 5px 9px;
  border-left: 2px solid var(--accent);
  color: var(--accent);
  max-height: 76px;
  overflow: auto;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
  font-size: 12px;
}
.composer textarea, .inline-composer textarea {
  display: block;
  width: 100%;
  margin-top: 10px;
  padding: 8px 10px;
  border: 1px solid var(--edge);
  border-radius: var(--reader-radius);
  resize: vertical;
  background: var(--ui-surface);
  color: var(--ink);
  font-size: 13px;
}
.send { margin-top: 9px; }
.send, .ask-page { color: white; background: var(--ui-primary); border-color: var(--ui-primary); }
.send:hover:enabled, .ask-page:hover:enabled { background: var(--ui-primary-hover); }
.count { color: var(--muted); font-size: 12px; }
.saved-card { margin-top: 11px; --branch: light-dark(#bacbf5, #536791); }
.saved-card :deep(.answer), .saved-card :deep(.edit-box textarea) { font-size: 15px; }
.saved-card :deep(.edit-box textarea) {
  field-sizing: content;
  min-height: 9lh;
  max-height: max(12lh, 55dvh);
  overflow-y: auto;
}
.locate {
  display: block;
  margin: 0 0 6px auto;
  padding: 5px 12px;
  font-size: 13px;
  border-radius: var(--reader-radius);
  color: var(--accent);
  background: var(--surface-soft);
  border: 1px solid var(--edge);
  text-decoration: none;
}
.locate:hover, .locate[aria-pressed="true"] { border-color: currentColor; }

/* 子卡与其追问容器是兄弟节点，竖线要跨过展开的子树。 */
.saved-card :deep(.annotation-children) {
  position: relative;
  padding-left: 18px;
  display: flow-root;
}
.saved-card :deep(.annotation-children > .annotation-card) { position: relative; }
.saved-card :deep(.annotation-children > .annotation-card::before) {
  content: '';
  position: absolute;
  left: -11px;
  top: -11px;
  height: 32px;
  width: 10px;
  border-left: 2px solid var(--branch);
  border-bottom: 2px solid var(--branch);
  border-bottom-left-radius: 6px;
}
.saved-card :deep(.annotation-children > .annotation-card:has(~ .annotation-card)::after),
.saved-card :deep(.annotation-children > .annotation-children:has(~ .annotation-card)::after) {
  content: '';
  position: absolute;
  left: -11px;
  top: 0;
  bottom: -11px;
  border-left: 2px solid var(--branch);
}
.saved-card :deep(.annotation-children > .annotation-children:has(~ .annotation-card)::after) { left: -10px; }
@media (max-width: 900px) {
  .reader-body { display: block; overflow: auto; }
  .preview, .margin { overflow: visible; }
  .desk {
    --preview-max-height: 62dvh;
    flex: none;
    container-type: normal;
  }
  .margin { border-left: 0; border-top: 1px solid var(--edge); }
}
@media (max-width: 540px) {
  .document-heading { flex-basis: 100%; }
  .reader-head > a { margin-left: auto; }
}
</style>
