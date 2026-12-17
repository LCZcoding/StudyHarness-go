<template>
  <div
    class="sheet"
    :class="{ picking: selecting }"
    :style="{ '--page-ratio': pageRatio }"
    @pointerdown="start"
    @pointermove="track"
    @pointerup="finish"
    @pointercancel="cancel"
    @lostpointercapture="cancel"
  >
    <div v-if="canvas" ref="canvasHost" role="img" :aria-label="label"></div>
    <img v-else ref="image" :src="src" :alt="label" draggable="false" @load="updatePageRatio" />
    <StudyPageTextLayer
      v-if="!selecting && textBoxes.length" :boxes="textBoxes" :text="pageText" :range="textRange" :ranges="ranges" @pick="emit('pick', $event)"
      :disabled="textSelectionDisabled" @selection="emit('text-selection', $event)"
    />
    <div v-for="(area, i) in savedRegions" :key="i" class="saved-region" :style="regionStyle(area)" aria-hidden="true"></div>
    <div v-if="visibleRegion" class="region" :style="regionStyle(visibleRegion)" aria-hidden="true"></div>
    <slot />
  </div>
</template>

<script setup>
import { computed, ref, watch, watchPostEffect } from 'vue'
import StudyPageTextLayer from './StudyPageTextLayer.vue'

const props = defineProps({
  src: { type: String, default: '' },
  canvas: { type: Object, default: null },
  displayCanvas: { type: Object, default: null },
  label: { type: String, required: true },
  selecting: Boolean,
  savedRegions: { type: Array, default: () => [] },
  region: { type: Object, default: null },
  textBoxes: { type: Array, default: () => [] },
  pageText: { type: String, default: '' },
  ranges: Array,
  textRange: { type: Object, default: null },
  textSelectionDisabled: Boolean
})
const emit = defineEmits(['region', 'text-selection', 'pick'])
const drag = ref(null)
const pageRatio = ref(1)
const canvasHost = ref(null)
const image = ref(null)
const visibleRegion = computed(() => drag.value ? rectangle(drag.value.start, drag.value.end) : props.region)
function regionStyle({ x, y, width, height }) {
  return { left: x / 10 + '%', top: y / 10 + '%', width: width / 10 + '%', height: height / 10 + '%' }
}

watch(() => props.selecting, selecting => {
  if (!selecting) drag.value = null
})

watchPostEffect(() => {
  if (canvasHost.value && props.canvas) {
    const { width, height } = props.canvas
    pageRatio.value = width / height
    canvasHost.value.replaceChildren(props.displayCanvas || props.canvas)
  }
})

async function capture(region) {
  const source = props.canvas || image.value
  const width = source?.naturalWidth ?? source?.width
  const height = source?.naturalHeight ?? source?.height
  if (!width || !height) throw new Error('页面图像尚未加载')
  const left = region ? Math.floor(width * region.x / 1000) : 0
  const top = region ? Math.floor(height * region.y / 1000) : 0
  const right = region ? Math.ceil(width * (region.x + region.width) / 1000) : width
  const bottom = region ? Math.ceil(height * (region.y + region.height) / 1000) : height
  const canvas = document.createElement('canvas')
  canvas.width = right - left
  canvas.height = bottom - top
  canvas.getContext('2d', { alpha: false }).drawImage(source, left, top, canvas.width, canvas.height,
    0, 0, canvas.width, canvas.height)
  return new Promise((resolve, reject) => {
    canvas.toBlob(blob => blob ? resolve(blob) : reject(new Error('无法生成提问截图')), 'image/jpeg', 0.83)
  })
}

defineExpose({ capture })

function updatePageRatio(event) {
  const { naturalWidth, naturalHeight } = event.currentTarget
  if (naturalHeight) pageRatio.value = naturalWidth / naturalHeight
}

function point(event) {
  const box = event.currentTarget.getBoundingClientRect()
  const unit = value => Math.round(Math.max(0, Math.min(1, value)) * 1000)
  return { x: unit((event.clientX - box.left) / box.width), y: unit((event.clientY - box.top) / box.height) }
}

function rectangle(start, end) {
  return {
    x: Math.min(start.x, end.x),
    y: Math.min(start.y, end.y),
    width: Math.abs(start.x - end.x),
    height: Math.abs(start.y - end.y)
  }
}

function start(event) {
  if (event.button !== 0 || drag.value) return
  if (!props.selecting) {
    if (!props.textSelectionDisabled) emit('text-selection', null)
    return
  }
  event.preventDefault()
  const start = point(event)
  event.currentTarget.setPointerCapture(event.pointerId)
  drag.value = { pointerId: event.pointerId, start, end: start }
}

function track(event) {
  if (drag.value?.pointerId === event.pointerId) drag.value.end = point(event)
}

function finish(event) {
  if (drag.value?.pointerId !== event.pointerId) return
  const region = rectangle(drag.value.start, point(event))
  drag.value = null
  if (region.width >= 10 && region.height >= 10) emit('region', region)
}

function cancel(event) {
  if (drag.value?.pointerId === event.pointerId) drag.value = null
}
</script>

<style scoped>
.sheet {
  position: relative;
  width: min(100%, calc(var(--preview-max-height) * var(--page-ratio)));
  margin-inline: auto;
  background: #fff;
  box-shadow: 0 1px 3px #342d261f, 0 14px 36px #342d2616;
}
.sheet img, .sheet :deep(canvas) {
  width: 100%;
  height: auto;
  display: block;
  user-select: none;
}
.sheet.picking {
  cursor: crosshair;
  touch-action: none;
}
.saved-region, .region {
  position: absolute;
  pointer-events: none;
  box-sizing: border-box;
  background: #ffdc493d;
  border: 1px solid #c48b18ad;
}
.region {
  border: 2px solid #98600d;
  background: #ffdc4959;
  outline: 1px solid #fff9;
}
</style>
