<template>
  <header class="app-topbar" :class="{ standalone }">
    <div class="brand-slot" :inert="!open && !standalone">
      <RouterLink to="/guide" class="brand">
        <BrandMark />StudyHarness
      </RouterLink>
    </div>
    <div class="identity">
      <button v-if="!standalone" ref="toggle" class="toggle" type="button" :aria-label="open ? '收起导航栏' : '展开导航栏'"
        :title="open ? '收起导航栏' : '展开导航栏'" :aria-expanded="open" aria-controls="workspace-nav"
        @click="$emit('toggle')">
        <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <rect x="3" y="4" width="18" height="16" rx="3" />
          <path d="M9 4v16"/><path :d="open ? 'M16 9.5 13.5 12 16 14.5' : 'm13.5 9.5 2.5 2.5-2.5 2.5'" />
        </svg>
      </button>
      <div v-show="inChat" id="conversation-title" class="crumb"></div>
      <span v-if="!inChat" class="crumb">{{ label }}</span>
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

defineProps({ open: Boolean, standalone: Boolean })
defineEmits(['toggle'])
const toggle = ref(null)
defineExpose({ focusToggle: () => toggle.value?.focus() })
const route = useRoute()
const inChat = computed(() => route.name === 'guide' || route.name === 'guide-conversation')
const labels = {
  materials: '资料库',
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
  display: flex;
  align-items: center;
  flex: none;
  height: var(--bar-height);
  background: var(--ui-surface);
  box-shadow: inset 0 -1px var(--line);
}
.standalone { --nav-width: 214px; --nav-space: var(--nav-width); --bar-height: 60px; }
.standalone .brand { background: transparent; border: 0; }
.brand-slot {
  width: var(--nav-space);
  overflow: hidden;
  flex: none;
  height: 100%;
  transition: width var(--slide);
}
.brand {
  height: 100%;
  width: var(--nav-width);
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 0 18px;
  background: var(--ui-nav);
  border-right: 1px solid var(--line-soft);
  font: 700 21px "Segoe UI", sans-serif;
  letter-spacing: -.7px;
}
.brand :deep(svg) { width: 32px; height: 32px; }
.identity, .actions { display: flex; align-items: center; gap: 14px; }
.identity { flex: 1; min-width: 0; padding: 0 20px 0 14px; }
.toggle, .avatar { display: grid; place-items: center; flex: none; }
.toggle { width: 36px; height: 36px; border-radius: 10px; color: var(--ink-soft); }
.toggle:hover { color: var(--ink); background: var(--ui-hover); }
.crumb {
  border-left: 1px solid var(--line);
  padding-left: 16px;
  font-size: 16px;
  font-weight: 600;
  line-height: 1.4;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.folder { font-size: 14px; color: var(--ink-soft); font-weight: 400; }
.actions { flex: none; padding: 0 20px; gap: 20px; }
.avatar {
  width: 32px; height: 32px; border-radius: 50%;
  color: var(--ui-accent);
  background: var(--ui-selected);
  font-size: 14px; font-weight: 600;
}
@media (max-width: 1080px) {
  .identity { gap: 8px; padding: 0 12px; }
  .crumb { padding-left: 12px; font-size: 15px; }
  .actions { gap: 12px; padding: 0 12px; }
}
@media (max-width: 900px) {
  .brand-slot { display: none; }
}
@media (max-width: 760px) {
  .identity { padding: 0 8px; gap: 4px; }
  .actions { padding: 0 10px; }
  .avatar, .folder { display: none; }
  .crumb { border: 0; padding: 0; }
}
@media (max-width: 420px) {
  .crumb { font-size: 14px; }
  .identity { padding: 0 4px; }
}
</style>
