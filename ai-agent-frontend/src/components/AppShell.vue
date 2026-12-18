<template>
  <div class="shell">
    <AppTopBar />
    <NavRail />
    <div class="shell-body">
      <div v-if="target" class="navigation">
        <BackLink :to="target" />
      </div>
      <div class="view"><RouterView /></div>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import BackLink from './BackLink.vue'
import AppTopBar from './AppTopBar.vue'
import NavRail from './NavRail.vue'

const route = useRoute()
const router = useRouter()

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
  height: 100%;
  height: 100dvh;
  overflow: hidden;
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  grid-template-rows: auto minmax(0, 1fr);
  background: var(--ui-bg);
}
.shell-body {
  display: flex;
  flex-direction: column;
}
.view { overflow: auto; }
.navigation { flex: none; padding: 6px 16px 0; }
.shell-body, .view {
  flex: 1;
  min-width: 0;
  min-height: 0;
}
</style>
