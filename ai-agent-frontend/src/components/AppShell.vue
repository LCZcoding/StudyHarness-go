<template>
  <div class="shell" :class="{ docked, reading }" @keydown.esc="dismiss">
    <AppTopBar ref="topBar" :open="open" :inert="drawer" @toggle="toggle" />
    <Transition name="shade">
      <div v-if="drawer" class="scrim" aria-hidden="true" @click="dismiss" />
    </Transition>
    <NavRail ref="rail" id="workspace-nav" :inert="!open" :open="open"
      :overlay="overlay" @dismiss="dismiss" />
    <div class="shell-body" :inert="drawer">
      <div v-if="target" class="navigation"><BackLink :to="target" /></div>
      <div class="view"><RouterView /></div>
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import BackLink from './BackLink.vue'
import AppTopBar from './AppTopBar.vue'
import NavRail from './NavRail.vue'

const route = useRoute()
const router = useRouter()

// 课件始终使用完整宽度。菜单临时覆盖阅读区，退出阅读时沿用之前的桌面偏好。
const topBar = ref(null)
const rail = ref(null)
const compactScreen = window.matchMedia('(max-width: 900px)')
const compact = ref(compactScreen.matches)
const reading = computed(() => route.name === 'study-document')
const overlay = computed(() => compact.value || reading.value)
const collapsed = ref(false)
const docked = computed(() => !overlay.value && !collapsed.value)
const drawer = ref(false)
const open = computed(() => docked.value || drawer.value)

function updateScreen() {
  compact.value = compactScreen.matches
}
compactScreen.addEventListener('change', updateScreen)
onBeforeUnmount(() => compactScreen.removeEventListener('change', updateScreen))

function dismiss(event) {
  if (!drawer.value || event?.target?.closest('dialog[open]')) return
  drawer.value = false
  nextTick(() => topBar.value?.focusToggle())
}

function toggle() {
  if (!overlay.value) {
    collapsed.value = !collapsed.value
    return
  }
  drawer.value = true
  nextTick(() => rail.value?.focusClose())
}

watch([() => route.fullPath, compact], () => dismiss())

// 仅恢复当前功能的有效来源，直接打开详情页时回到所属列表。
function source(names, fallback) {
  const back = router.options.history.state.back
  if (back?.startsWith('/') && !back.startsWith('//') && names.includes(router.resolve(back).name)) return back
  return fallback
}

const target = computed(() => {
  switch (route.name) {
    case 'guide':
    case 'guide-conversation':
    case 'materials':
    case 'study-guide':
    case 'study-document':
      return null
    case 'section-read':
      return { name: 'materials', query: { folder: route.query.folder } }
    case 'quiz':
      return source(['section-read', 'guide', 'guide-conversation', 'todo', 'materials'], '/materials')
    case 'note-detail':
      return source(['notes', 'guide', 'guide-conversation'], '/notes')
    default:
      return '/guide'
  }
})
</script>

<style scoped>
.shell {
  --nav-width: clamp(212px, 18.5vw, 264px);
  --nav-space: 0px;
  --bar-height: 62px;
  --slide: 360ms cubic-bezier(.22,.72,.18,1);
  position: relative;
  height: 100%;
  height: 100dvh;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  background: var(--ui-bg);
}
.docked { --nav-space: var(--nav-width); }
.shell-body {
  margin-inline-start: var(--nav-space);
  display: flex;
  flex-direction: column;
  transition: margin-inline-start var(--slide);
}
/* 课件直接按最终宽度渲染，入场只对预览做合成动画。 */
.reading .shell-body { transition: none; }
.scrim { position: absolute; inset: 0; background: #10244640; z-index: 80; }
.shade-enter-active, .shade-leave-active { transition: opacity 200ms ease; }
.shade-enter-from, .shade-leave-to { opacity: 0; }
.view { overflow: auto; }
.navigation { flex: none; padding: 6px 16px 0; }
.shell-body, .view { flex: 1; min-width: 0; min-height: 0; }
@media (max-width: 900px) {
  .shell-body { transition: none; margin-inline-start: 0; }
  .shell { --bar-height: 54px; --nav-width: min(290px, 87vw); }
}
@media (prefers-reduced-motion: reduce) {
  .shell { --slide: 0s; }
  .shade-enter-active, .shade-leave-active { transition: none; }
}
</style>
