<template>
  <svg
    class="slide-text-layer" viewBox="0 0 1 1" preserveAspectRatio="none" aria-hidden="true"
    @pointerdown.stop="start" @pointermove="move" @pointerup="finish"
    @pointercancel="cancel" @lostpointercapture="cancel"
  >
    <rect
      v-for="box in boxes" :key="box.start" class="slide-text-hit" :data-hover-notes="hits.get(box.start)?.join(',')" :class="{ annotated: hits.has(box.start) }"
      :data-text-offset="box.start" :x="box.x" :y="box.y" :width="box.width" :height="box.height"
    />
    <rect
      v-for="box in highlightedBoxes" :key="'m'+box.start" :data-notes="hits.get(box.start)?.join(',')" class="slide-text-highlight"
      :x="box.x" :y="box.y" :width="box.width" :height="box.height"
    />
  </svg>
</template>

<script setup>
import { computed, shallowRef, watch } from 'vue'

const props = defineProps({
  boxes: { type: Array, required: true },
  text: { type: String, required: true },
  ranges: {type:Array, default:()=>[]},
  range: { type: Object, default: null },
  disabled: Boolean
})
const emit = defineEmits(['selection','pick'])
const gesture = shallowRef(null)
const indexedBoxes = computed(() => new Map(props.boxes.map(box => [box.start, box])))
const visibleRange = computed(() => gesture.value?.last
  ? makeRange(gesture.value.first, gesture.value.last)
  : props.range)
const hits = computed(() => {
  const map = new Map()
  for (const r of props.ranges) {
    for (const box of props.boxes) {
      if (box.start >= r.end) break
      if (box.end <= r.offset) continue
      if (!map.has(box.start)) map.set(box.start, [])
      map.get(box.start).push(r.id)
    }
  }
  return map
})
const highlightedBoxes = computed(() => {
  const range = visibleRange.value
  return props.boxes.filter(box => hits.value.has(box.start) || (range && box.start < range.end && box.end > range.offset))
})

watch(() => props.disabled, disabled => {
  if (disabled) gesture.value = null
})

function makeRange(first, last) {
  const offset = Math.min(first.start, last.start)
  const end = Math.max(first.end, last.end)
  return { offset, end, quote: props.text.slice(offset, end), x: last.x, y: last.y, height: last.height }
}

function nearestBox(event) {
  const bounds = event.currentTarget.getBoundingClientRect()
  const x = (event.clientX - bounds.left) / bounds.width
  const y = (event.clientY - bounds.top) / bounds.height
  let nearest = null
  let distance = Infinity
  for (const box of props.boxes) {
    const dx = Math.max(box.x - x, x - box.x - box.width, 0) * bounds.width
    const dy = Math.max(box.y - y, y - box.y - box.height, 0) * bounds.height
    const squared = dx * dx + dy * dy
    if (squared < distance) {
      nearest = box
      distance = squared
    }
  }
  return nearest
}

function start(event) {
  if (props.disabled || event.button !== 0 || gesture.value) return
  const offset = event.target.getAttribute('data-text-offset')
  const first = offset === null ? null : indexedBoxes.value.get(Number(offset))
  if (!first) return

  event.preventDefault()
  event.currentTarget.setPointerCapture(event.pointerId)
  gesture.value = { pointerId: event.pointerId, first, last: null, x: event.clientX, y: event.clientY }
  emit('selection', null)
}

function move(event) {
  const drag = gesture.value
  if (drag?.pointerId !== event.pointerId) return
  if (!drag.last && Math.hypot(event.clientX - drag.x, event.clientY - drag.y) < 3) return
  const last = nearestBox(event)
  if (last !== drag.last) gesture.value = { ...drag, last }
}

function finish(event) {
  move(event)
  const drag = gesture.value
  if (drag?.pointerId !== event.pointerId) return
  gesture.value = null
  if (drag.last) emit('selection', makeRange(drag.first, drag.last))
  else if (hits.value.has(drag.first.start)) emit('pick', hits.value.get(drag.first.start))
}

function cancel(event) {
  if (gesture.value?.pointerId === event.pointerId) gesture.value = null
}
</script>

<style scoped>
.slide-text-layer {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  pointer-events: none;
}
.slide-text-hit {
  fill: transparent;
  pointer-events: fill;
  cursor: text;
  touch-action: none;
}
.slide-text-hit.annotated {cursor:pointer}
.slide-text-highlight {
  fill: #efb84a70;
  pointer-events: none;
}
</style>
