<template>
  <div
    class="annotation-card"
    :class="{ 'is-stale': !!annotation.stale }"
    :data-annotation-id="annotation.id" :data-version="version"
  >
    <div class="card-head">
      <span class="quote-label">{{ depth === 0 ? '引用' : '追问引用' }}</span>
      <span class="quote" :title="annotation.quote">{{ annotation.quote }}</span>
      <span v-if="depth > 0" class="tag level">第 {{ depth + 1 }} 层</span>
      <span v-if="shown.edited" class="tag edited">已编辑</span>
      <span v-if="annotation.stale" class="tag stale">原文已修改</span>
    </div>

    <div class="question">{{ annotation.question }}</div>

    <!-- 默认答案继续用文本插值，文档阅读器提供自己的公式排版。 -->
    <div v-if="!editing" class="answer"><slot name="answer" :annotation="shown"><template v-for="(seg, i) in answerSegments" :key="i"><mark v-if="seg.hit" class="quote-hit">{{ seg.text }}</mark><template v-else>{{ seg.text }}</template></template></slot></div>
    <div v-else class="edit-box">
      <WidgetEditor v-if="hasWidgets" v-model="draft" :busy="busy" />
      <textarea v-else v-model="draft" rows="4" :maxlength="answerLimit" :disabled="busy"></textarea>
      <div class="edit-actions">
        <button class="link-btn" :disabled="busy" @click="cancelEdit">取消</button>
        <button class="primary" :disabled="busy || !draft.trim()" @click="saveEdit">
          {{ busy ? '保存中…' : '保存' }}
        </button>
      </div>
    </div>

    <template v-if="!editing">
      <div v-if="versions.length > 1" class="versions">
        <button aria-label="上一版" :disabled="busy || version === 1" @click="preview--">‹</button>
        <span>V{{ version }} / {{ versions.length }}</span>
        <button aria-label="下一版" :disabled="busy || version === versions.length" @click="preview++">›</button>
        <button :disabled="busy" @click="compare">对比</button>
        <span v-if="version === selected" class="accepted">✓ 已采纳</span>
        <button v-else class="accept" :disabled="busy" @click="choose(version)">采纳此版</button>
      </div>
      <details v-for="report in current?.reviews" :key="report.id" :open="report.id === latest" class="review">
        <summary>同模型审查 · {{ report.verdict }}</summary>
        <small>{{ report.model }} · {{ stamp(report.createdAt) }}</small>
        <DocumentAnnotationAnswer :text="report.report" />
        <button class="link-btn" :disabled="busy" @click="generate('correct', report.id)">生成修正版</button>
      </details>
      <div class="card-actions">
        <template v-if="operation">
          <span role="status">{{ operation }}</span>
          <button v-if="controller" class="link-btn" @click="controller.abort()">取消</button>
        </template>
        <template v-else>
          <button class="link-btn" :disabled="busy" @click="generate('regenerate')">重新生成</button>
          <button class="link-btn" title="用当前模型快速检查这一版" :disabled="busy" @click="generate('reviews')">审查</button>
          <button v-if="follow && depth < 7" class="link-btn" :disabled="busy" @click="follow(annotation, version, $event.currentTarget)">追问</button>
          <button class="link-btn" :disabled="busy" @click="startEdit">编辑</button>
          <button class="link-btn danger" :title="deleteHint" :disabled="busy" @click="removeSelf">删除</button>
        </template>
      </div>
      <p v-if="failure" role="alert">{{ failure }}</p>
      <dialog v-if="versions.length > 1" ref="dialog" aria-label="对比批注版本">
        <header class="compare-title">
          <svg width="21" height="21" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true">
            <rect x="2" y="4" width="20" height="16" rx="3"/><path d="M12 4v16M5 9h4m6 0h4M5 13h3m7 0h3"/>
          </svg>
          <strong>版本对比</strong>
          <span :title="annotation.question">{{ annotation.question }}</span>
          <button type="button" aria-label="关闭" @click="dialog.close()">
            <svg width="18" height="18" viewBox="0 0 20 20" stroke="currentColor" stroke-width="1.6" aria-hidden="true"><path d="M4 4l12 12M16 4L4 16"/></svg>
          </button>
        </header>
        <div class="comparison">
          <section v-for="(n,i) in pair" :key="i" :class="{ adopted: n === selected }">
            <div class="compare-tools">
              <div class="compare-row">
                <label class="picker">
                  <b>V{{ n }}</b>{{ kinds[versions[n-1].kind] }}
                  <svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true"><path d="M3 6l5 5 5-5"/></svg>
                  <select v-model="pair[i]" :aria-label="i ? '右侧版本' : '左侧版本'">
                    <option v-for="v in versions" :key="v.version" :value="v.version">V{{ v.version }} · {{ kinds[v.kind] }}</option>
                  </select>
                </label>
                <span v-if="n === selected" class="chosen">✓ 已采纳</span>
                <button v-else type="button" class="use-version" :disabled="busy" @click="choose(n)">采纳此版</button>
              </div>
              <div class="compare-meta">{{ [versions[n-1].model, stamp(versions[n-1].createdAt)].filter(Boolean).join('　·　') }}</div>
            </div>
            <div class="compare-text">
              <DocumentAnnotationAnswer :text="versions[n-1].answer" />
            <details v-for="r in versions[n-1].reviews" :key="r.id" class="review" :class="{ issue: r.verdict === '发现错误' }">
              <summary>审查结果 · {{ r.verdict }}</summary>
              <DocumentAnnotationAnswer :text="r.report" />
            </details>
            </div>
          </section>
        </div>
      </dialog>
    </template>

    <button
      v-if="descendantCount > 0"
      type="button"
      class="fold-toggle"
      :class="{ open }"
      :data-toggle-id="annotation.id"
      :aria-expanded="open"
      @click="toggle"
    >
      <span class="chev">{{ open ? '▾' : '▸' }}</span>
      <span>{{ foldLabel }}</span>
    </button>
  </div>

  <div v-if="open && kids.length" class="annotation-children" :data-children-of="annotation.id">
    <AnnotationCard
      v-for="kid in kids"
      :key="kid.id"
      :annotation="kid"
      :depth="depth + 1"
      :answer-limit="answerLimit"
      @changed="forwardChanged"
      @error="forwardError"
    >
      <template v-if="$slots.answer" #answer="answerProps"><slot name="answer" v-bind="answerProps" /></template>
    </AnnotationCard>
  </div>
</template>

<script setup>
import WidgetEditor from './WidgetEditor.vue'
import { answerBlocks } from '../utils/widgets.js'

import DocumentAnnotationAnswer from './DocumentAnnotationAnswer.vue'
import { computed, inject, ref, watch, onUnmounted } from 'vue'
import { patch, remove, historyOf, adopt, versionAction } from '../api/annotations.js'
import { messageOf } from '../utils/apiError.js'
import { ANNOTATION_EXPANDED_KEY, createExpandedIds } from '../utils/annotationExpand.js'
import { splitAnswerByQuotes } from '../utils/annotationResolve.js'

/**
 * 批注卡片，对应 plan.md 6.2 与 spec FR-08 / FR-09 / NFR-03。
 *
 * 视觉口径（2026-11-14 用户调整）：追问默认折叠成一条小横条，手动点开才渲染；
 * 展开后子卡片是**独立平铺**的兄弟节点，不再套在父卡片边框里、不再缩进，层级靠
 * 「第 N 层」标签表达。所以这里是多根 fragment：第一根是卡片本体，第二根是子卡片容器。
 *
 * 入参 annotation 是 T016 的 resolve() 组树后的节点：
 *   { id, parentId, blockKey, quote, question, answer, edited, createdAt,
 *     children: [], stale: false, groupKey: 'p-1' }
 * depth 由父级传入，顶层为 0；后端链深硬限 8。
 *
 * 折叠状态优先 inject 父组件（T016）按 id 共享的 Set；inject 不到时回落到局部状态，
 * 组件仍可独立渲染。折叠用 v-if 而非 CSS 隐藏，避免 T016 的选区委托
 * closest('[data-annotation-id]') 命中看不见的卡片。
 *
 * 卡片自己调 T014 的 patch / remove，成功后只 emit('changed') 让父组件重新拉列表；
 * 失败 emit('error', 中文文案)，由父组件统一展示。
 */
const props = defineProps({
  annotation: { type: Object, required: true },
  depth: { type: Number, default: 0 },
  answerLimit: { type: Number, default: 16000 }
})
const emit = defineEmits(['changed', 'error'])

const shared = inject(ANNOTATION_EXPANDED_KEY, null)
const expanded = shared || createExpandedIds()
const open = computed(() => expanded.has(props.annotation.id))
function toggle() {
  expanded.toggle(props.annotation.id)
}

const editing = ref(false)
const draft = ref('')
const hasWidgets = computed(() => answerBlocks(shown.value.answer || '').some(b => b.type === 'widget'))
const busy = ref(false)

const follow = inject('annotationFollow', null)
const capture = inject('annotationImage', async () => undefined)
const versions = ref([])
const selected = ref(props.annotation.selectedVersion || 1)
const preview = ref(selected.value)
const version = computed(() => versions.value.length ? preview.value : props.annotation.selectedVersion || 1)
const current = computed(() => versions.value[version.value - 1])
const kids = computed(() => (props.annotation.children || []).filter(k => (k.parentVersion || 1) === version.value))
const shown = computed(() => ({
  ...props.annotation, children: kids.value,
  answer: current.value?.answer ?? props.annotation.answer,
  edited: current.value ? current.value.kind === 'edit' : props.annotation.edited
}))
const operation = ref('')
const controller = ref(null)
const latest = ref(null)
const failure = ref('')
const dialog = ref()
const pair = ref([])
const kinds = { initial: '首次回答', edit: '手动编辑', regenerate: '重新生成', correct: '审查修正' }
const stamp = date => new Date(date).toLocaleString()
function compare() {
  pair.value = [version.value, version.value === 1 ? 2 : 1]
  dialog.value.showModal()
}
let request = 0
async function refresh(n) {
  const token = ++request
  const data = await historyOf(props.annotation.id)
  if (token !== request) return
  versions.value = data.versions
  selected.value = data.selected
  preview.value = n || data.selected
}
watch(() => [props.annotation.id, props.annotation.versionCount, props.annotation.selectedVersion, props.annotation.reviewed],
  async (next, prev) => {
    if (prev && next.every((v,i) => v === prev[i])) return
    if (next[1] > 1 || next[3]) {
      try { await refresh(prev && selected.value === next[2] && next[1] === versions.value.length ? preview.value : undefined) } catch (e) { failure.value = messageOf(e, '读取历史失败') }
    }
  }, { immediate: true })
onUnmounted(() => controller.value?.abort())
async function generate(action, reviewId) {
  if (busy.value) return
  busy.value = true
  failure.value = ''
  operation.value = action === 'reviews' ? '正在审查…' : '正在生成…'
  controller.value = new AbortController()
  const n = version.value
  try {
    const image = await capture(props.annotation)
    const result = await versionAction(props.annotation.id, action, n, reviewId, image, controller.value.signal)
    latest.value = result.reviewId
    await refresh(result.version || n)
  } catch (e) {
    if (!controller.value.signal.aborted) failure.value = messageOf(e, '操作失败，请重试')
  } finally {
    controller.value = null
    operation.value = ''
    busy.value = false
  }
}
async function choose(n) {
  busy.value = true
  failure.value = ''
  dialog.value?.close()
  try {
    await adopt(props.annotation.id, n)
    selected.value = preview.value = n
    emit('changed')
  } catch (e) {
    failure.value = messageOf(e, '采纳失败')
  } finally { busy.value = false }
}

/** 追问锚点高亮：只标「子批注在父答案里选中的词」，不标本卡片自己的引用词。
 *  children 由 resolve() 组好，追问折叠与否都不影响；stale 子批注的词找不到会自然跳过。 */
const answerSegments = computed(() =>
  splitAnswerByQuotes(shown.value.answer, kids.value.map(k => k.quote))
)

function countDescendants(node) {
  const children = Array.isArray(node?.children) ? node.children : []
  return children.reduce((n, child) => n + 1 + countDescendants(child), 0)
}
function visibleCount(node) {
  return (node.children || []).filter(k => (k.parentVersion || 1) === (node.selectedVersion || 1))
    .reduce((n, child) => n + 1 + visibleCount(child), 0)
}
const descendantCount = computed(() => visibleCount({ ...shown.value, selectedVersion: version.value }))
const total = computed(() => countDescendants(props.annotation))
const foldLabel = computed(() =>
  open.value ? '收起追问' : `展开 ${descendantCount.value} 条追问`)

/** FR-09：删除前必须提示「将同时删除 N 条追问」。按钮 title 也挂同一句，便于自检与悬停。 */
const deleteHint = computed(() => total.value > 0
  ? `将同时删除 ${total.value} 条追问，删除后不可恢复`
  : '删除这条批注，删除后不可恢复')

function startEdit() {
  draft.value = shown.value.answer || ''
  editing.value = true
}
function cancelEdit() {
  editing.value = false
  draft.value = ''
}

async function saveEdit() {
  const answer = draft.value.trim()
  if (!answer) {
    emit('error', '批注答案不能为空')
    return
  }
  if (answer.length > props.answerLimit) {
    emit('error', '批注答案最多 ' + props.answerLimit + ' 字')
    return
  }
  busy.value = true
  try {
    await patch(props.annotation.id, answer)
    editing.value = false
    emit('changed') // 父组件重新 get() + resolve()，edited/stale 才会刷新
  } catch (e) {
    // 失败保留编辑态，别把用户刚写的草稿弄丢
    emit('error', messageOf(e, '保存失败，请稍后重试'))
  } finally {
    busy.value = false
  }
}

async function removeSelf() {
  const n = total.value
  const ok = window.confirm((versions.value.length > 1 ? "将删除所有版本及审查记录。" : "") + (n > 0
    ? `将同时删除 ${n} 条追问，确定删除吗？`
    : '确定删除这条批注吗？'))
  if (!ok) return
  busy.value = true
  try {
    await remove(props.annotation.id)
    emit('changed')
  } catch (e) {
    emit('error', messageOf(e, '删除失败，请稍后重试'))
  } finally {
    busy.value = false
  }
}

// 递归子卡片的成功/失败事件要逐层转发，否则顶层 AnnotatableDoc 收不到
function forwardChanged() { emit('changed') }
function forwardError(msg) { emit('error', msg) }
</script>

<style scoped>
.annotation-card {
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: var(--reader-radius);
  padding: 12px 14px;
  margin: 0 0 10px;
  font-size: 13px;
  color: var(--ink);
  box-shadow: 0 4px 18px #193d8310;
}
.annotation-card.is-stale {
  border-style: dashed;
}
.card-head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 8px;
}
.quote-label {
  flex: none;
  font-size: 11px;
  color: var(--ink-dim);
}
.quote {
  min-width: 0;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 11.5px;
  color: var(--ink-soft);
  background: var(--surface-soft);
  border-radius: 4px;
  padding: 1px 6px;
}
.tag {
  flex: none;
  font-size: 10.5px;
  line-height: 1.6;
  padding: 0 6px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--line);
  color: var(--ink-dim);
}
.tag.edited { color: var(--accent); border-color: rgba(77, 107, 254, 0.35); }
.tag.stale { color: light-dark(#a5650b, #efbd73); border-color: rgba(165, 101, 11, 0.35); }
.tag.level { background: var(--surface-soft); }
.question {
  font-size: 15px;
  font-weight: 600;
  margin: 12px 0;
  word-break: break-word;
}
.answer {
  font-size: 13px;
  line-height: 1.65;
  color: var(--ink-soft);
  white-space: pre-wrap;
  word-break: break-word;
}
/* 与正文 .quote-hit 同一套荧光黄。正文那条是 scoped + .doc-body :deep()，
   管不到右栏卡片，所以这里单独补一份（不进全局样式，避免污染其它页面）。 */
.answer mark.quote-hit {
  background: light-dark(#faeeda, #373028);
  color: light-dark(#854f0b, #efbd73);
  border-bottom: 2px solid light-dark(#ef9f27, #efbd73);
  border-radius: 2px;
  padding: 1px 2px;
}
.versions { display:flex; align-items:center; gap:9px; margin-top:15px; flex-wrap:wrap }
.versions { border-top:1px solid var(--line); padding-top:8px; color:var(--ink-dim); font-size:12px }
.versions button { color:var(--accent); padding:3px 5px }
.accepted { font-weight: 600 }
.accepted,.accept { margin-left:auto; color:var(--accent) }
.review { margin-top:10px; padding:9px; background:var(--surface-soft); border-radius:var(--reader-radius); overflow-wrap:anywhere }
summary { cursor:pointer; font-weight:600 }
small { display:block; color:var(--ink-dim); margin:8px 0 }
[role=alert] { color:light-dark(#af362c,#ff9589) }
dialog {
  --tint: color-mix(in srgb, var(--accent) 7%, var(--surface));
  width: min(1070px, 95vw);
  max-height: 90dvh;
  padding: 0;
  margin: auto;
  border: 1px solid var(--line);
  border-radius: var(--reader-radius);
  background: var(--surface);
  box-shadow: 0 24px 80px #10241d30;
  color: var(--ink);
  text-align: left;
}
dialog::backdrop { background: #101d2a70; backdrop-filter: blur(3px) }
.compare-title, .compare-row, .picker, .compare-title button { display: flex; align-items: center }
.compare-title { padding: 16px 24px; gap: 10px; border-bottom: 1px solid var(--line) }
.compare-title > svg { color: var(--accent); flex: none }
.compare-title strong { font-size: 18px; white-space: nowrap }
.compare-title span { border-left: 1px solid var(--line); margin-left: 7px; padding-left: 16px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; color: var(--ink-soft); font-size: 14px }
.compare-title button { margin-left: auto; padding: 7px; border: 0; background: var(--surface-soft); border-radius: 50%; color: var(--ink-soft) }
.compare-title button:hover, .picker:hover { color: var(--accent) }
.comparison { display: grid; grid-template-columns: repeat(2,minmax(0,1fr)) }
.comparison section { min-width: 0; max-height: calc(90dvh - 70px); overflow: auto; overscroll-behavior: contain }
.comparison section + section { border-left: 1px solid var(--line) }
.compare-tools { position: sticky; top: 0; z-index: 2; padding: 18px 26px 15px; border-top: 3px solid transparent; background: var(--surface-soft); border-bottom: 1px solid var(--line) }
.adopted .compare-tools { border-top-color: var(--accent); background: var(--tint) }
.compare-row { justify-content: space-between; gap: 8px }
.picker { position: relative; gap: 9px; font-size: 15px; font-weight: 600; border-radius: 6px }
.picker b { font: 600 13px/26px Consolas,monospace; padding: 0 8px; border-radius: 6px; background: var(--surface); border: 1px solid var(--line) }
.adopted .picker b { background: var(--accent); color: var(--surface); border-color: transparent }
.picker select { position: absolute; inset: 0; width: 100%; height: 100%; opacity: 0; cursor: pointer }
.picker:focus-within { outline: 2px solid var(--accent); outline-offset: 3px }
.compare-meta { font-size: 12px; margin-top: 7px; color: var(--ink-soft); overflow-wrap: anywhere }
.chosen, dialog .use-version { font-size: 13px; font-weight: 600; line-height: 30px; color: var(--accent) }
dialog .use-version { padding: 0 14px; border-radius: var(--reader-radius); background: var(--accent); color: var(--surface); border: 0 }
dialog .use-version:hover { filter: brightness(1.12) }
.compare-text { padding: 20px 26px 24px; font-size: 14px; line-height: 1.8; overflow-wrap: anywhere }
.compare-text :deep(.markdown-body) { font-size: inherit; line-height: inherit; color: var(--ink-soft) }
.compare-text :deep(.markdown-body strong) { color: var(--ink) }
.compare-text :deep(.markdown-body p) { margin: 0 0 10px }
:is(.answer, .compare-text) :deep(.markdown-body table) { display: table; width: 100%; margin: 16px 0; border: 0; border-spacing: 0; border-collapse: separate; font-size: 13px; font-variant-numeric: tabular-nums }
:is(.answer, .compare-text) :deep(.markdown-body :is(th,td)) { text-align: center; padding: 8px 6px; border: 0; border-bottom: 1px solid var(--line); color: var(--ink); background: transparent }
:is(.answer, .compare-text) :deep(.markdown-body th) { background: var(--surface-soft); color: var(--ink-soft) }
:is(.answer, .compare-text) :deep(.markdown-body th:first-child) { border-radius: 8px 0 0 0 }
:is(.answer, .compare-text) :deep(.markdown-body th:last-child) { border-radius: 0 8px 0 0 }
.compare-text .review { padding: 10px 14px }
.compare-text .issue { color: light-dark(#a24225,#ffb494); background: light-dark(#fff3eb,#40281e) }
@media (min-width: 761px) {
  .compare-text :deep(.markdown-body p:has(+ table)) { min-height: 2lh }
}
@media (max-width: 760px) {
  .comparison { grid-template-columns: minmax(0,1fr) }
  .comparison section { max-height: none; overflow: visible }
  .compare-text { overflow-x: auto }
  .comparison .compare-tools { position: static }
  .comparison section + section { border-left: 0; border-top: 1px solid var(--line) }
  .compare-title, .compare-tools, .compare-text { padding: 14px }
}
.answer :deep(.markdown-body table) { font-size: 12px; margin: 10px 0 }
.answer :deep(.markdown-body :is(th,td)) { padding: 6px 2px }
.card-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 2px;
  margin-top: 8px;
}
.link-btn {
  padding: 4px 2px;
  font-size: 12px;
  white-space: nowrap;
  color: var(--ink-soft);
}
.card-actions .link-btn:first-child, .link-btn:hover { color: var(--accent); }
.link-btn.danger { color: light-dark(#ae4c44, #ff9589); }
.link-btn:hover:enabled, .versions button:hover:enabled { text-decoration: underline; text-underline-offset: 3px; }
.link-btn:disabled, .primary:disabled { opacity: 0.5; cursor: not-allowed; }
.edit-box textarea {
  width: 100%;
  resize: vertical;
  font-size: 13px;
  line-height: 1.6;
  padding: 8px;
  color: var(--ink);
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 6px;
}
.edit-actions {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  gap: 10px;
  margin-top: 6px;
}
.edit-actions .primary {
  font-size: 11.5px;
  padding: 4px 12px;
  border-radius: 6px;
  color: var(--ui-surface);
  background: var(--accent);
  border: 1px solid var(--accent);
}
.fold-toggle {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin-top: 10px;
  padding: 3px 10px;
  font-size: 11.5px;
  color: var(--accent);
  background: var(--surface-soft);
  border: 1px solid var(--line);
  border-radius: 6px;
  line-height: 1.6;
}
.fold-toggle:hover { background: var(--surface-soft); border-color: var(--accent); }
.fold-toggle:disabled { opacity: 0.5; cursor: not-allowed; }
.fold-toggle .chev { font-size: 12px; width: 9px; }
.annotation-children { margin: 0; }
</style>
