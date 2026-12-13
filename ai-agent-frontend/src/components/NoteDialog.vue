<template>
  <dialog ref="box" aria-labelledby="note-action" @cancel="busy && $event.preventDefault()">
    <form @submit.prevent="submit">
      <h3 id="note-action">{{ action }}</h3>
      <p v-if="action === '删除文件夹'">删除「{{ title }}」？其中的笔记会移至未分类。</p>
      <p v-else-if="action === '删除笔记'">从笔记库移除「{{ title }}」？原对话保留，重新保存可恢复正文和批注。</p>
      <template v-else>
        <label>{{ isFolder ? '文件夹名称' : '笔记名称' }}
          <input v-model.trim="title" autofocus required :maxlength="isFolder ? 80 : 120" />
        </label>
        <template v-if="!isFolder">
          <label>保存位置
            <select v-model="folderId">
              <option :value="null">未分类</option>
              <option v-for="f in choices" :key="f.id" :value="f.id">{{ f.name }}</option>
              <option value="new">＋ 新建文件夹</option>
            </select>
          </label>
          <input v-if="folderId === 'new'" v-model.trim="name" placeholder="新文件夹名称" required maxlength="80" />
        </template>
      </template>
      <p v-if="error" role="alert">{{ error }}</p>
      <footer>
        <button type="button" :disabled="busy" @click="box.close()">取消</button>
        <button class="commit" :class="{ danger: deleting }" :disabled="busy || unavailable || !title || (folderId === 'new' && !name)">
          {{ deleting ? '确认删除' : '保存' }}
        </button>
      </footer>
    </form>
  </dialog>
</template>
<script setup>
import { computed, ref } from 'vue'
import * as api from '../api/notes.js'
import { noteTitle } from '../utils/noteCard.js'
import { messageOf } from '../utils/apiError.js'

const emit = defineEmits(['changed'])
const box = ref()
const action = ref('')
const title = ref('')
const name = ref('')
const choices = ref([])
const folderId = ref(null)
const busy = ref(false)
const unavailable = ref(false)
const error = ref('')
const isFolder = computed(() => action.value.endsWith('文件夹'))
const deleting = computed(() => action.value.startsWith('删除'))
let target

async function open(mode, item = {}) {
  target = item
  action.value = mode
  error.value = name.value = ''
  title.value = isFolder.value ? item.name || '' : item.title || noteTitle(item.content).slice(0, 120)
  folderId.value = item.folderId ?? null
  unavailable.value = false
  choices.value = []
  box.value.showModal()
  if (!isFolder.value && !deleting.value) {
    busy.value = true
    try { choices.value = await api.folders() }
    catch (e) {
      unavailable.value = true
      error.value = messageOf(e, '文件夹加载失败，请重新打开')
    }
    finally { busy.value = false }
  }
}
defineExpose({ open })

async function submit() {
  if (busy.value || unavailable.value) return
  busy.value = true
  error.value = ''
  try {
    if (isFolder.value) {
      if (deleting.value) await api.removeFolder(target.id)
      else if (target.id) await api.renameFolder(target.id, title.value)
      else await api.createFolder(title.value)
    } else if (deleting.value) {
      await api.remove(target.messageId)
    } else {
      if (folderId.value === 'new') {
        const folder = await api.createFolder(name.value)
        choices.value.push(folder)
        folderId.value = folder.id
      }
      const persist = action.value === '保存到笔记库' ? api.fileNote : api.organize
      await persist(target.messageId, { title: title.value, folderId: folderId.value })
    }
    box.value.close()
    emit('changed', target)
  } catch (e) { error.value = messageOf(e, '操作失败，请重试') }
  finally { busy.value = false }
}
</script>
<style scoped>
dialog { background: var(--surface); color: var(--ink); border: 1px solid var(--line); border-radius: 16px; width: min(390px, 92vw); padding: 24px; }
dialog::backdrop { background: #10121a66; }
form, label { display: grid; gap: 16px; font-size: 14px; overflow-wrap: anywhere; }
label { gap: 7px; min-width: 0; }
h3, p { margin: 0; line-height: 1.65; }
input, select { width: 100%; font: inherit; background: var(--bg); color: inherit; border: 1px solid var(--line); padding: 10px; border-radius: 9px; }
footer { display: flex; gap: 18px; justify-content: flex-end; }
.commit { background: var(--ink); color: var(--surface); padding: 9px 19px; border-radius: 24px; }
.danger { background: light-dark(#b42318, #ff9589); color: var(--ui-surface); }
[role=alert] { color: var(--ui-error); }
</style>
