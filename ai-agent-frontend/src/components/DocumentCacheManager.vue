<template>
  <details class="cache" @toggle="refresh">
    <summary>浏览器缓存 <span>{{ entries.length }} 份 · {{ sizeLabel(total) }}</span></summary>
    <p>此账号在本浏览器保存的 PDF 原件和课件预览。可按文件手动清除。</p>
    <p v-if="error" role="status">{{ error }}</p>
    <p v-else-if="!entries.length">暂无缓存文件。</p>
    <ul v-else>
      <li v-for="entry in entries" :key="entry.id">
        <span class="filename">{{ entry.name }} <small>{{ entry.format === 'PDF' ? 'PDF 原件' : '课件预览' }}</small></span>
        <span>{{ sizeLabel(entry.size) }}</span>
        <button type="button" @click="openDelete(entry)">删除缓存</button>
      </li>
    </ul>
    <dialog ref="dialog" aria-labelledby="cache-delete-title" @cancel.prevent="closeDelete">
      <form v-if="selected" @submit.prevent="confirmDelete">
        <h3 id="cache-delete-title">删除「{{ selected.name }}」的浏览器缓存？</h3>
        <p>清除后，下次阅读会从服务器重新加载。</p>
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

const entries = ref([])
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
.cache { margin: 0 0 16px; padding: 12px 16px; background: white; border: 1px solid #e5e4df; border-radius: 10px; }
summary { cursor: pointer; font-weight: 600; }
summary span { float: right; font-weight: 400; color: #575953; }
p, small { color: #585953; font-size: 13px; }
ul { list-style: none; margin: 0; padding: 0; }
li { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 14px; padding: 8px 0; border-top: 1px solid #eeedea; }
.filename { flex: 1 1 150px; overflow-wrap: anywhere; }
.filename small { display: block; }
button { font: inherit; font-size: 13px; padding: 5px 10px; border: 1px solid #d6d7ce; border-radius: 6px; background: white; color: #242721; cursor: pointer; }
button:hover:enabled { background: #f2f3ed; }
dialog { width: min(440px, calc(100% - 28px)); border: 1px solid #d6d7ce; border-radius: 12px; }
dialog::backdrop { background: #20212055; }
.actions { display: flex; justify-content: end; gap: 8px; }
</style>
