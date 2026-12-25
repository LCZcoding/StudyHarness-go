<script setup>
import { onUnmounted, ref, useId } from 'vue'

defineProps({ group: Object, guides: Object, disabled: Boolean, ready: Boolean, canImport: Boolean, maxMb: Number })
defineEmits(['start', 'rename', 'import'])

const formats = [
  { view: 'notes', name: '知识点总结', description: '逐条查看知识点、公式和例题讲解，可跳回原文或继续追问。', icon: 'M12 6Q7 3 2 5v14q5-2 10 1 5-3 10-1V5q-5-2-10 1v14' },
  { view: 'map', name: '思维导图', description: '按文件、主题和知识点展开导图，点击节点可查看讲解和出处。', icon: 'M2 9h6v6H2z M16 3h6v6h-6z M16 15h6v6h-6z M8 12h4 M16 6h-4v12h4' },
]
const tipId = useId()
const tip = ref(null)
let timer

function hideTip() {
  clearTimeout(timer)
  tip.value = null
  window.removeEventListener('scroll', hideTip, true)
  window.removeEventListener('resize', hideTip)
  window.removeEventListener('keydown', dismiss)
}

function dismiss(event) {
  if (event.key === 'Escape') hideTip()
}

function tipAttrs(format) {
  function show(event) {
    if (event.pointerType === 'touch') return
    const target = event.currentTarget
    hideTip()
    window.addEventListener('scroll', hideTip, true)
    window.addEventListener('resize', hideTip)
    window.addEventListener('keydown', dismiss)
    timer = setTimeout(() => {
      const rect = target.getBoundingClientRect()
      if (!rect.width) return hideTip()
      const above = rect.top > window.innerHeight - rect.bottom
      tip.value = {
        format,
        style: {
          '--anchor-right': (window.innerWidth - rect.right) + 'px',
          [above ? 'bottom' : 'top']: (above ? window.innerHeight - rect.top : rect.bottom) + 8 + 'px',
        },
      }
    }, 300)
  }
  return {
    'aria-describedby': tip.value?.format.view === format.view ? tipId : undefined,
    onPointerenter: show, onPointerleave: hideTip, onFocus: show, onBlur: hideTip,
    onPointerdown: hideTip,
  }
}
onUnmounted(hideTip)
</script>

<template>
  <span class="folder-actions">
    <button v-if="group.folder" type="button" class="rename" :aria-label="'重命名此文件夹，' + group.name"
      @click.stop.prevent="$emit('rename')">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 16 16 4a2.8 2.8 0 0 1 4 4L8 20l-5 1zM14 6l4 4"/></svg>
      重命名
    </button>
    <span v-if="guides?.latest" class="read-set">
      <RouterLink v-for="f in formats" :key="f.view" :class="['read', f.view]" draggable="false" v-bind="tipAttrs(f)"
        :to="{ name: 'study-guide', params: { guideId: guides.latest.id }, query: { view: f.view } }"
        @click.stop>
        <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="f.icon"/></svg>
        阅读{{ f.name }}
      </RouterLink>
    </span>
    <span v-else-if="group.items.length && ready" class="create-set">
      <button class="make notes" type="button"
        :disabled="disabled" v-bind="tipAttrs(formats[0])"
        @click.stop.prevent="$emit('start', 'notes')">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 4v16M4 12h16"/></svg>
        <span>根据文件生成知识点和思维导图<wbr><span class="cost">（该功能会大量消耗token）</span></span>
      </button>
    </span>
    <button type="button" class="import-file" :disabled="!canImport"
      :aria-label="'导入文件到' + group.name"
      :title="'可多选，支持 .pdf、.ppt、.pptx，最多 ' + maxMb + ' MB / 200 页；.md、.markdown、.txt 最多 5 MB'"
      @click.stop.prevent="$emit('import')">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 16V3m-5 5 5-5 5 5M4 15v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4"/></svg>
      导入文件
    </button>
  </span>
  <Teleport to="body">
    <div v-if="tip" :id="tipId" role="tooltip" class="guide-tip" :style="tip.style">
      <template v-if="guides?.latest">
        <strong>阅读已生成的{{ tip.format.name }}</strong>
        <span>{{ tip.format.description }}</span>
      </template>
      <template v-else>
        <strong>一次生成讲义和思维导图</strong>
        <span>AI 会逐份分析本文件夹的全部资料，提炼重点、易错点和例题，再比对知识点之间的联系和相似题型。</span>
        <span>生成后先打开{{ tip.format.name }}，可随时切换。</span>
        <small>按需使用 DeepSeek OCR，文字识别和模型调用按用量计费。</small>
      </template>
    </div>
  </Teleport>
</template>

<style scoped>
.guide-tip {
  position: fixed;
  z-index: 10000;
  pointer-events: none;
  display: grid;
  gap: 5px;
  box-sizing: border-box;
  --tip-width: min(320px, 100vw - 24px);
  width: var(--tip-width);
  right: clamp(12px, var(--anchor-right), 100vw - var(--tip-width) - 12px);
  padding: 12px 15px;
  background: light-dark(#222735, #f5f6fc);
  color: light-dark(#fff, #191d29);
  border-radius: 11px;
  box-shadow: 0 6px 20px #11182a30;
  font-size: 13px;
  line-height: 1.6;
}
.guide-tip strong { font-size: 14px; }
.guide-tip small { opacity: .8; font-size: 12px; }

.folder-actions, .create-set, .read-set {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 7px;
}
.folder-actions { flex: 1 0 auto; max-width: 100%; min-width: 0; justify-content: flex-end; }
.notes { --tone: #146960; }
.map { --tone: #6043a6; }
.rename { --tone: var(--ink-soft); margin-right: auto; }
button, .read {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  padding: 0 13px;
  min-height: 32px;
  border-radius: 9px;
  border: 1px solid var(--line);
  color: var(--tone);
  background: var(--surface);
  line-height: 1.4;
  font-family: inherit;
  font-weight: 500;
  font-size: 13px;
  text-decoration: none;
  cursor: pointer;
}
.make {
  white-space: normal;
  padding-block: 6px;
  color: var(--ink-soft);
}
.make .cost { font-size: 11.5px; color: var(--ink-dim); }
.rename { border-color: transparent; padding-inline: 6px; }
.import-file {
  background: var(--ui-primary);
  border-color: transparent;
  color: white;
  font-weight: 600;
}
.read { background: var(--tone); border-color: transparent; color: white; border-radius: 24px; }
svg { width: 15px; height: 15px; fill: none; stroke: currentColor; stroke-linecap: round; stroke-linejoin: round; stroke-width: 1.8; }
button:enabled:hover, .read:hover { filter: brightness(.91); }
button:disabled { opacity: .55; cursor: wait; }
@media (max-width: 800px) {
  .folder-actions { justify-content: flex-start; }
  .rename { margin-right: 0; }
  button, .read { min-height: 36px; padding-inline: 8px; }
}
@media (max-width: 700px) {
  .folder-actions { display: contents; }
  .rename { grid-column: 2; grid-row: 1; }
  .import-file { grid-column: 1 / -1; }
  .create-set { grid-column: 1 / -1; }
  .make { width: 100%; }
  .read-set { grid-column: 1 / -1; display: grid; grid-template-columns: 1.1fr 1fr; }
  button, .read { font-size: 12px; padding-inline: 3px; gap: 3px; }
  svg { width: 13px; height: 13px; }
}
</style>
