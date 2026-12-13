<template>
  <details class="cache" @toggle="refresh">
    <summary>浏览器缓存 <span>{{ entries.length }} 份 · {{ sizeLabel(total) }}</span></summary>
    <p>此账号在本浏览器保存的 PDF 原件和课件预览。可按文件手动清除。</p>
    <p v-if="error" role="status">{{ error }}</p>
    <p v-else-if="!entries.length">暂无缓存文件。</p>
    <p v-else-if="pending">正在匹配资料库文件夹…</p>
    <template v-else>
      <details v-for="group in groups" :key="group.id" class="group" open>
        <summary>
          <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true">
            <path d="M2 5h8l2 3h10v12H2z" />
          </svg>
          {{ group.name }}
          <span>{{ group.entries.length }} 份 · {{ sizeLabel(group.size) }}</span>
        </summary>
        <ul>
          <li v-for="entry in group.entries" :key="entry.id">
            <span class="filename">{{ entry.name }}
              <small>{{ entry.format === 'PDF' ? 'PDF 原件' : '课件预览' }}
                <template v-if="entry.duplicate"> · 编号 {{ entry.id }}</template>
              </small>
            </span>
            <span>{{ sizeLabel(entry.size) }}</span>
            <button type="button" @click="openDelete(entry)">删除缓存</button>
          </li>
        </ul>
      </details>
    </template>
    <dialog ref="dialog" aria-labelledby="cache-delete-title" @cancel.prevent="closeDelete">
      <form v-if="selected" @submit.prevent="confirmDelete">
        <h3 id="cache-delete-title">删除「{{ selected.folder }} / {{ selected.name }}」的浏览器缓存？</h3>
        <p v-if="selected.duplicate">编号 {{ selected.id }}</p>
        <p>仅清除此浏览器中的副本，不影响服务器上的原文件和批注。</p>
        <p v-if="deleteError" role="alert">{{ deleteError }}</p>
        <div class="actions">
          <button type="button" autofocus :disabled="busy" @click="closeDelete">取消</button>
          <button type="submit" :disabled="busy">确认删除缓存</button>
        </div>
      </form>
    </dialog>
  </details>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { currentUserId } from '../stores/auth.js'
import { deleteCachedDocument, listCachedDocuments, watchDocumentEvents } from '../utils/documentCache.js'

const props = defineProps({ folders: Array, documents: Array, pending: Boolean, unavailable: Boolean })
const entries = ref([])
const groups = computed(() => {
  const folders = new Map(props.folders.map(folder => [folder.id, folder.name]))
  const documents = new Map(props.documents.map(doc => [doc.id, doc]))
  const result = new Map()
  for (const entry of entries.value) {
    const doc = documents.get(entry.id)
    const id = props.unavailable ? 'unknown' : !doc ? 'missing' : doc.folderId || 'root'
    const name = folders.get(id) ?? ({
      unknown: '暂时无法分组', missing: '来源已失效', root: '未分类'
    }[id] || '文件夹不可用')
    if (!result.has(id)) result.set(id, { id, name, entries: [], size: 0, names: new Map() })
    const group = result.get(id)
    const item = { ...entry, name: doc?.filename || entry.name, folder: name }
    const previous = group.names.get(item.name)
    if (previous) previous.duplicate = item.duplicate = true
    group.names.set(item.name, item)
    group.entries.push(item)
    group.size += item.size
  }
  return [...result.values()].sort((a, b) => a.name.localeCompare(b.name, 'zh-CN'))
})
const error = ref('')
const deleteError = ref('')
const selected = ref(null)
const dialog = ref()
const busy = ref(false)
const total = computed(() => entries.value.reduce((sum, entry) => sum + entry.size, 0))
let unsubscribe

const sizeLabel = bytes => {
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 ** 2) return (bytes / 1024).toFixed(1) + ' KiB'
  if (bytes < 1024 ** 3) return (bytes / 1024 ** 2).toFixed(1) + ' MiB'
  return (bytes / 1024 ** 3).toFixed(2) + ' GiB'
}

async function refresh() {
  const account = currentUserId.value
  if (!account) return
  error.value = ''
  try {
    const result = await listCachedDocuments(account)
    if (account === currentUserId.value) entries.value = result.sort((a, b) => a.name.localeCompare(b.name, 'zh-CN'))
  } catch {
    if (account === currentUserId.value) error.value = '当前浏览器的本地存储不可用。'
  }
}

async function openDelete(entry) {
  selected.value = entry
  deleteError.value = ''
  await nextTick()
  dialog.value?.showModal()
}

function closeDelete() {
  if (busy.value) return
  dialog.value?.close()
  selected.value = null
}

async function confirmDelete() {
  if (!selected.value || selected.value.account !== currentUserId.value || busy.value) return
  busy.value = true
  deleteError.value = ''
  try {
    await deleteCachedDocument(selected.value.account, selected.value.id)
    await refresh()
  } catch {
    deleteError.value = '删除缓存失败，请重试。'
  } finally {
    busy.value = false
  }
  if (!deleteError.value) closeDelete()
}

watch(currentUserId, () => {
  entries.value = []
  closeDelete()
  refresh()
})
onMounted(() => {
  refresh()
  unsubscribe = watchDocumentEvents(event => {
    if (event?.type === 'cache' && event.account === currentUserId.value) refresh()
  })
})
onBeforeUnmount(() => unsubscribe?.())
</script>

<style scoped>
.cache { margin: 0 0 16px; padding: 12px 16px; background: var(--ui-surface); border: 1px solid light-dark(#e5e4df, #262932); border-radius: 10px; }
.group { border-top: 1px solid light-dark(#eeedea, #262932); }
.group summary { padding: 10px 0; font-size: 14px; overflow-wrap: anywhere; }
.group svg { vertical-align: -3px; margin-right: 4px; }
.group ul { padding-left: 20px; }
dialog { overflow-wrap: anywhere; }
summary { display: flow-root list-item; cursor: pointer; font-weight: 600; }
summary span { float: right; font-weight: 400; color: light-dark(#575953, #b8bfcc); }
p, small { color: light-dark(#585953, #b8bfcc); font-size: 13px; }
ul { list-style: none; margin: 0; padding: 0; }
li { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 14px; padding: 8px 0; border-top: 1px solid light-dark(#eeedea, #262932); }
.filename { flex: 1 1 150px; overflow-wrap: anywhere; }
.filename small { display: block; }
button { font: inherit; font-size: 13px; padding: 5px 10px; border: 1px solid light-dark(#d6d7ce, #404550); border-radius: 6px; background: var(--ui-surface); color: light-dark(#242721, #e8e9ee); cursor: pointer; }
button:hover:enabled { background: light-dark(#f2f3ed, #262932); }
dialog { width: min(440px, calc(100% - 28px)); border: 1px solid light-dark(#d6d7ce, #404550); border-radius: 12px; }
dialog::backdrop { background: #20212055; }
.actions { display: flex; justify-content: end; gap: 8px; }
</style>
