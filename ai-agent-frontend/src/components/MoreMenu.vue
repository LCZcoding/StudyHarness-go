<template>
  <button class="more" :aria-label="label + ' 更多操作'" @click="show">···</button>
  <div ref="panel" popover @click="panel.hidePopover()"><slot /></div>
</template>
<script setup>
import { ref } from 'vue'
defineProps({ label: String })
const panel = ref()
function show(event) {
  const rect = event.currentTarget.getBoundingClientRect()
  const menu = panel.value
  menu.showPopover()
  menu.style.left = Math.max(6, rect.right - menu.offsetWidth) + 'px'
  menu.style.top = (rect.bottom + menu.offsetHeight > window.innerHeight ? rect.top - menu.offsetHeight : rect.bottom) + 'px'
}
</script>
<style scoped>
.more { color: var(--ink-soft); font-weight: 700; font-size: 17px; padding: 5px; }
[popover] { position: fixed; inset: auto; margin: 0; padding: 5px; background: var(--surface); color: var(--ink); border-radius: 12px; border: 1px solid var(--line); box-shadow: 0 8px 28px #0002; }
:slotted(button) { display: block; padding: 10px 16px; width: 100%; text-align: left; border-radius: 8px; }
:slotted(button:hover) { background: var(--surface-soft); }
:slotted(button:last-child) { color: var(--ui-error); }
</style>
