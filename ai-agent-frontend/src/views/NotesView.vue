<template>
  <div class="page">
    <PageHeader
      eyebrow="NOTES · 笔记"
      title="我的笔记"
      subtitle="从对话中保存笔记，按主题整理、编辑和批注。"
    >
      <template #actions>
        <button type="button" class="btn ghost" :disabled="loading" @click="load">
          {{ loading ? '刷新中…' : '刷新' }}
        </button>
      </template>
    </PageHeader>

    <NoteDialog ref="dialog" @changed="load" />
    <main class="content">
      <aside>
        <div class="group-head">文件夹 <button title="新建文件夹" aria-label="新建文件夹" @click="dialog.open('新建文件夹')">＋</button></div>
        <div v-for="g in groups" :key="g.id ?? 'root'" class="group" v-bind="g.id === 'all' ? {} : folderAttrs(g.id == null ? null : g)" :class="{ selected: selected === g.id }">
          <span v-if="typeof g.id === 'number'" class="library-grip" title="拖动调整文件夹顺序" aria-hidden="true"></span>
          <button class="choose" @click="selected = g.id">
            <span>{{ g.name }}</span><small>{{ notes.filter(n => matches(n, g.id)).length }}</small>
          </button>
          <MoreMenu v-if="typeof g.id === 'number'" :label="g.name">
            <button @click="dialog.open('重命名文件夹', g)">重命名</button>
            <button @click="dialog.open('删除文件夹', g)">删除文件夹</button>
          </MoreMenu>
        </div>
      </aside>
      <div class="inner">
        <div v-if="error" class="banner">{{ error }}</div>

        <div v-if="!loading && !filtered.length && !error" class="empty">
          <h2>还没有笔记</h2>
          <p>阅读 AI 回复后，点击「保存到笔记库」即可收藏。</p>
          <RouterLink class="btn primary" :to="{ name: 'guide' }">去对话</RouterLink>
        </div>

        <ul v-if="filtered.length" class="list">
          <li v-for="n in filtered" :key="n.messageId" class="row" v-bind="rowAttrs(n)">
            <RouterLink
              class="row-link" draggable="false"
              :to="{ name: 'note-detail', params: { messageId: n.messageId } }"
            >
              <h2 class="row-title">{{ n.title || card(n).title }}</h2>
              <p class="row-summary">{{ card(n).summary }}</p>
              <p class="row-meta">
                <span>{{ card(n).chars.toLocaleString('zh-CN') }} 字</span>
                <span class="sep">·</span>
                <span>{{ n.annotationCount }} 条批注</span>
                <span class="sep">·</span>
                <span>更新于 {{ formatTime(n.updatedAt) }}</span>
              </p>
            </RouterLink>
            <MoreMenu :label="n.title || card(n).title">
              <button @click="dialog.open('移动笔记', n)">移动到文件夹</button>
              <button @click="dialog.open('重命名笔记', n)">重命名</button>
              <button @click="dialog.open('删除笔记', n)">删除笔记</button>
            </MoreMenu>
          </li>
        </ul>

        <p v-if="loading" class="loading">正在取你的笔记…</p>
      </div>
    </main>
  </div>
</template>

<script setup>
import NoteDialog from '../components/NoteDialog.vue'
import MoreMenu from '../components/MoreMenu.vue'
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '../components/PageHeader.vue'
import { list as listNotes, folders as listFolders, organize } from '../api/notes.js'
import { useLibraryDrag } from '../utils/useLibraryDrag.js'
import { noteCardOf } from '../utils/noteCard.js'
import { redirectOn401, messageOf } from '../utils/apiError.js'

const dialog = ref(null)
const folders = ref([])
const selected = ref('all')
const groups = computed(() => [
  { id: 'all', name: '全部笔记' }, { id: null, name: '未分类' }, ...sortedFolders.value
])
const matches = (n, id) => id === 'all' || (n.folderId ?? null) === id
const props = defineProps({
  initialNotes: { type: Array, default: null }
})

const route = useRoute()
const router = useRouter()

// 注入的数据在 setup 时就定下来，之后 load() 不再发请求
const injected = props.initialNotes
const notes = ref(injected || [])
const loading = ref(!injected)
const error = ref('')
const { ordered, sortedFolders, rowAttrs, folderAttrs } = useLibraryDrag('notes', notes, n => n.messageId,
  async (note, folderId) => {
    error.value = ''
    await organize(note.messageId, { title: note.title || card(note).title, folderId })
  },
  e => { if (!redirectOn401(e, router, route)) error.value = typeof e === 'string' ? e : messageOf(e, '笔记移动失败') },
  () => loading.value, folders)
const filtered = computed(() => ordered.value.filter(n => matches(n, selected.value)))

/**
 * 每行的文案缓存，key 带正文长度：同一条笔记被保存后正文变了就自动失效。
 * 没有它，一次渲染会为每一行重扫三遍整篇 Markdown（模板里 card() 调了三次）。
 */
const cardCache = new Map()
function card(note) {
  const key = `${note.messageId}:${(note.content || '').length}`
  let cached = cardCache.get(key)
  if (!cached) {
    cached = noteCardOf(note.content)
    cardCache.set(key, cached)
  }
  return cached
}

/** '2026-11-15T05:01:23Z' → '11-15 13:01'。与详情页同一个格式，不引日期库。 */
function formatTime(iso) {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  const p = (n) => String(n).padStart(2, '0')
  return `${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
}

async function load() {
  if (injected) return
  loading.value = true
  error.value = ''
  try {
    const [items, dirs] = await Promise.all([listNotes(), listFolders()])
    while (items.length && items.length % 50 === 0) {
      const next = await listNotes(50, items.length)
      if (!next.length) break
      items.push(...next)
    }
    cardCache.clear()
    notes.value = items
    folders.value = dirs
    if (!groups.value.some(g => g.id === selected.value)) selected.value = 'all'
  } catch (e) {
    if (redirectOn401(e, router, route)) return
    error.value = messageOf(e, '笔记列表加载失败，请稍后重试')
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<style scoped>
/* 与资料库、笔记详情页共用同一套浅色令牌 */
.page {
  --bg: var(--ui-bg);
  --surface: var(--ui-surface);
  --ink: var(--ui-ink);
  --ink-soft: var(--ui-ink-soft);
  --ink-dim: var(--ui-ink-dim);
  --line: rgb(var(--ui-edge) / 0.08);
  --radius-pill: 999px;

  height: 100%;
  display: flex;
  flex-direction: column;
  background: var(--bg);
}
.content {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}
.inner {
  max-width: 1040px;
  margin: 0 auto;
  padding: 32px 32px 72px;
}

.btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 9px 18px;
  border-radius: 9px;
  font-size: 13px;
  line-height: 1;
  border: 1px solid rgb(var(--ui-edge) / 0.14);
  color: var(--ink);
  background: var(--ui-surface);
  transition: background 0.16s ease, border-color 0.16s ease, color 0.16s ease;
  white-space: nowrap;
}
.btn:hover {
  background: var(--ui-hover);
}
.btn.primary {
  background: var(--ui-primary);
  border-color: transparent;
  color: #fff;
  font-weight: 500;
}
.btn.primary:hover {
  background: var(--ui-primary-hover);
}
.btn.ghost {
  color: var(--ink-soft);
}
.btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.banner {
  margin-bottom: 20px;
  padding: 12px 16px;
  border-radius: 12px;
  border: 1px solid rgb(var(--ui-edge) / 0.1);
  background: var(--ui-warning-bg);
  color: var(--ui-danger);
  font-size: 13px;
}

/* ---------- 列表：不用卡片，靠发丝线分隔（与资料库的章节行同一气质） ---------- */
.list {
  margin: 0;
  padding: 0;
  list-style: none;
  border-top: 1px solid var(--line);
}
.row {
  border-bottom: 1px solid var(--line);
}
.row-link {
  display: block;
  padding: 22px 12px 20px;
  color: inherit;
  transition: background 0.16s ease;
}
.row-link:hover {
  background: var(--ui-surface-soft);
  border-radius: 12px;
}
.row-title {
  margin: 0;
  font-size: 16.5px;
  font-weight: 600;
  line-height: 1.45;
  color: var(--ink);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.row-summary {
  margin: 7px 0 0;
  font-size: 13px;
  line-height: 1.72;
  color: var(--ink-soft);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.row-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 11px 0 0;
  font-size: 11.5px;
  color: var(--ink-dim);
}
.sep {
  color: rgb(var(--ui-edge) / 0.2);
}

/* ---------- 空态与加载 ---------- */
.empty {
  padding: 88px 24px;
  text-align: center;
  border-top: 1px solid var(--line);
  border-bottom: 1px solid var(--line);
}
.empty h2 {
  margin: 0 0 10px;
  font-size: 26px;
  font-weight: 800;
  letter-spacing: -0.02em;
  color: var(--ink);
}
.empty p {
  max-width: 520px;
  margin: 0 auto 22px;
  font-size: 13.5px;
  line-height: 1.8;
  color: var(--ink-dim);
}
.loading {
  margin: 0;
  padding: 48px 0;
  text-align: center;
  color: var(--ink-dim);
  font-size: 12px;
}

@media (max-width: 820px) {
  .inner {
    padding: 28px 18px 56px;
  }
  .row-title {
    white-space: normal;
  }
}
@media (prefers-reduced-motion: reduce) {
  .btn,
  .row-link {
    transition: none;
  }
}
.content { display: flex; align-items: flex-start; }
.inner { flex: 1; min-width: 0; }
aside { width: clamp(190px, 21%, 280px); padding: 28px 16px; font-size: 14px; }
.group, .group-head, .choose, .row { display: flex; align-items: center; gap: 10px; }
.group-head, .choose { justify-content: space-between; padding: 10px; }
.group-head { font-weight: 650; }
.group-head button { font-size: 20px; }
.group { border-radius: 10px; padding-right: 8px; margin: 3px 0; }
.group:hover { background: var(--ui-surface-soft); }
.group.selected { color: var(--accent); background: var(--ui-selected); }
.choose, .row-link { flex: 1; min-width: 0; text-align: left; font-size: inherit; }
.choose span { overflow-wrap: anywhere; }
small { color: var(--ink-soft); }
@media (max-width: 720px) {
  .content { display: block; }
  aside { width: 100%; padding-bottom: 0; }
  .row-meta { flex-wrap: wrap; }
}
</style>
