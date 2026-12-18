<template>
  <header class="app-topbar">
    <div class="identity">
      <RouterLink to="/guide" class="brand">
        <span class="symbol"><BrandMark /></span>StudyHarness
      </RouterLink>
      <span v-if="label" class="crumb">{{ label }}</span>
      <span v-if="folderName" class="crumb folder" :title="folderName">{{ folderName }}</span>
    </div>
    <GlobalSearch />
    <div class="actions">
      <ProjectLinks class="top-links" />
      <RouterLink class="avatar" to="/settings" aria-label="账号信息" :title="currentUsername">
        {{ Array.from(currentUsername || '我')[0].toUpperCase() }}
      </RouterLink>
    </div>
  </header>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { currentUsername } from '../stores/auth.js'
import { listMaterialFolders } from '../api/materialFolders.js'
import BrandMark from './BrandMark.vue'
import ProjectLinks from './ProjectLinks.vue'
import GlobalSearch from './GlobalSearch.vue'

const route = useRoute()
const labels = {
  guide: '对话', 'guide-conversation': '对话', materials: '资料库',
  'study-guide': '资料库', 'study-document': '资料库', 'section-read': '资料库',
  notes: '笔记', 'note-detail': '笔记', quiz: '练习',
  todo: '待办', progress: '学习进度', settings: '设置', friends: '友链',
}
const label = computed(() => labels[route.name])
const folderName = ref('')
const folderId = computed(() => ['study-document', 'section-read'].includes(route.name) && route.query.folder)

watch(folderId, async (id, _, onCleanup) => {
  folderName.value = ''
  if (!id) return
  let active = true
  onCleanup(() => { active = false })
  try {
    const folders = await listMaterialFolders()
    if (active) folderName.value = folders.find(folder => folder.id === id)?.name || ''
  } catch {
    // 目录暂不可用时仍显示资料库，阅读不受影响。
  }
}, { immediate: true })
</script>

<style scoped>
.app-topbar {
  grid-column: 1 / -1;
  display: grid;
  grid-template-columns: 1fr min(46vw, 680px, 100vw - 740px) 1fr;
  align-items: center;
  flex: none;
  height: 66px;
  background: light-dark(#f6f8fa, #191c22);
  border-bottom: 1px solid light-dark(#dfe4eb, #323742);
  color: var(--ui-ink);
}
.identity, .brand { display: flex; align-items: center; }
.identity { min-width: 0; padding: 0 16px; }
.brand { flex: none; gap: 10px; font: 700 19px "Segoe UI", sans-serif; letter-spacing: -.65px; }
.symbol, .avatar { display: grid; place-items: center; border-radius: 50%; }
.symbol { width: 34px; height: 34px; background: #101114; color: white; --ui-accent: #91a6ff; }
.crumb { flex: none; color: var(--ui-ink-soft); font-size: 14px; white-space: nowrap; }
.crumb::before { content: '/'; margin: 0 12px; opacity: .5; }
.folder { flex: initial; overflow: hidden; text-overflow: ellipsis; color: var(--ui-ink); }
.actions {
  display: flex;
  align-items: center;
  justify-self: end;
  gap: 20px;
  padding: 0 20px 0 12px;
}
.avatar {
  width: 32px;
  height: 32px;
  color: light-dark(#3352b6, #c3cfff);
  background: light-dark(#e9efff, #303d60);
  font-size: 14px;
  font-weight: 600;
}
@media (max-width: 1150px) {
  .crumb { display: none; }
  .app-topbar { grid-template-columns: 1fr min(50vw, 100vw - 400px) 1fr; }
}
@media (max-width: 760px) {
  .app-topbar { grid-template-columns: auto minmax(0, 1fr) auto; }
  .actions { padding: 0 8px; }
  .avatar { display: none; }
}
@media (max-width: 510px) {
  .app-topbar { height: 56px; }
  .identity { padding: 0 10px; }
  .brand { font-size: 14px; gap: 6px; }
  .symbol { width: 28px; height: 28px; }
}
@media (max-width: 360px) {
  .identity { padding: 0 6px; }
  .brand { gap: 4px; font-size: 13px; }
  .actions { padding: 0 6px; }
}
</style>
