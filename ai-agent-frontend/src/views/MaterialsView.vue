<template>
  <div v-if="uploading || importing" class="import-overlay" role="status"><div><i class="study-spinner"></i>{{ importLabel }}<small>{{ importFile }}</small><small v-if="slow">文件仍在处理中，请保持页面打开。</small></div></div>
  <div class="page">
    <header class="library-header">
      <BackLink :to="'folder' in $route.query ? '/materials' : '/guide'" />
      <h1>学习资料</h1>
      <p>按课程或主题整理讲义、PDF 和 PPT。</p>
      <div class="top-actions">
        <button
          type="button" class="btn ghost" :disabled="importing || !canAddMaterial"
          :title="'支持 .pdf、.ppt、.pptx，最多 ' + maxStudyDocumentMB + ' MB / 200 页'"
          @click="documentInput?.click()"
        >
          {{ importing ? '导入中…' : '导入 PDF / PPT' }}
        </button>
        <button type="button" class="btn ghost" :disabled="uploading || !canAddMaterial" @click="pickFile">
          {{ uploading ? '处理中…' : '上传md或txt' }}
        </button>
        <button type="button" class="btn primary" :disabled="!canAddMaterial" @click="openPaste">粘贴文本</button>
      </div>
    </header>

    <main ref="contentPane" class="content" @scroll.passive.once="hasScrolled = true">
      <div class="inner">
        <div v-if="error" class="banner">{{ error }}</div>
        <div v-if="documentError" class="banner" role="alert">{{ documentError }}</div>
        <div v-if="failedLists.length" class="banner" role="alert">
          {{ failedLists.join('、') }}未能加载，当前目录可能不完整。
          <button type="button" class="btn ghost sm" @click="retryLists">重新加载失败项</button>
        </div>
        <p v-if="documentStatus" class="document-status" role="status">{{ documentStatus }}</p>
        <GuideLauncher ref="launcher" :incomplete="incomplete" />
        <details class="directory" :open="expanded('tree')" @toggle="remember('tree', $event)">
          <summary>文件夹</summary>
          <div class="folder-tools">
            <button class="btn ghost sm" :disabled="folderLoading" @click="editFolder()">＋ 新建文件夹</button>
          </div>
          <details v-for="group in directory" :key="group.id" class="branch" :data-folder="group.id"
            :open="group.open" @toggle="remember(group.id, $event)">
            <summary v-bind="folderAttrs(group.folder)">
              <span class="folder-row">
                <span class="folder-name">
                  <span v-if="group.folder" class="library-grip" title="拖动调整文件夹顺序" aria-hidden="true"></span>
                  <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true"><path d="M2 5h8l2 3h10v12H2z"/></svg>
                  {{ group.name }}
                  <small v-if="incomplete">{{ group.items.length ? '已加载 ' + group.items.length + ' 份' : '数量待确认' }}</small>
                  <small v-else>{{ group.items.length }} 份</small>
                </span>
                <FolderActions :group="group" :guides="launcher?.byFolder.get(group.id)"
                  :ready="launcher?.ready" :disabled="incomplete || launcher?.busy" @start="launcher.start(group, $event)"
                  @rename="editFolder(group.folder)" />
              </span>
            </summary>
            <details v-if="launcher?.byFolder.get(group.id)?.history.length" class="versions">
              <summary>其他版本与未完成任务 · {{ launcher.byFolder.get(group.id).history.length }}</summary>
              <RouterLink v-for="g in launcher.byFolder.get(group.id).history" :key="g.id"
                :to="{ name: 'study-guide', params: { guideId: g.id } }">
                {{ g.complete ? '阅读复习资料' : '继续生成' }} · {{ new Date(g.updated).toLocaleString() }}
              </RouterLink>
            </details>

            <p v-if="!incomplete && !group.items.length" class="no-files" v-bind="emptyAttrs(group.folder?.id ?? null)">暂无资料</p>
            <template v-for="doc in group.open ? group.items : []" :key="materialKey(doc)">
              <div v-if="doc.id" class="section imported-row"
                v-bind="rowAttrs(doc, group.folder?.id ?? null)">
                  <span class="format">{{ doc.format }}</span>
                  <div class="section-body">
                    <h3 class="section-title">
                      <RouterLink draggable="false" :to="{ name: 'study-document', params: { documentId: doc.id }, query: folderQuery(doc.folderId) }">{{ doc.filename }}</RouterLink>
                    </h3>
                    <p class="section-meta">共 {{ doc.pageCount }} {{ doc.format === 'PDF' ? '页' : '张幻灯片' }} · 阅读 {{ duration(doc.id) }}</p>
                  </div>
                  <div class="section-actions">
                    <div class="file-menu">
                      <MoreMenu :label="doc.filename">
                        <button type="button" :disabled="folderLoading" @click="openMove(doc, 'study')">移动到文件夹</button>
                        <button type="button" @click="openRename(doc)">重命名</button>
                        <button type="button" @click="openDelete(doc)">删除文件</button>
                      </MoreMenu>
                    </div>
                    <RouterLink
                      class="btn primary sm" draggable="false"
                      :to="{ name: 'study-document', params: { documentId: doc.id }, query: folderQuery(doc.folderId) }"
                    >开始阅读源文件</RouterLink>
                  </div>
              </div>
              <section v-else class="doc" v-bind="doc.documentId ? rowAttrs(doc, group.folder?.id ?? null) : {}">
              <header class="doc-head">
                <div class="doc-text">
                  <h2 class="doc-title">{{ doc.docTitle }}</h2>
                  <p class="doc-meta">
                    共 {{ doc.sectionCount }} 章 · 已通过 {{ doc.passedCount }} 章 · 阅读 {{ duration(doc.documentId) }}
                  </p>
                </div>
                <div class="doc-tools">
                  <div class="doc-progress" :title="`已通过 ${doc.passedCount} / ${doc.sectionCount}`">
                    <i :style="{ width: percentOf(doc) }"></i>
                  </div>
                  <button v-if="doc.documentId" type="button" class="btn ghost sm" :aria-label="`移动 ${doc.docTitle}`"
                    :disabled="folderLoading"
                    @click="openMove(doc, 'knowledge')">移动</button>
                  <button type="button" class="btn ghost sm delete-action" :aria-label="`删除 ${doc.docTitle}`"
                    @click="openDelete(doc, 'knowledge')">删除</button>
                </div>
              </header>

              <ul class="sections">
                <li v-for="section in doc.sections" :key="section.knowledgeItemId" class="section">
                  <span class="section-no">{{ String(section.sectionNo).padStart(2, '0') }}</span>

                  <div class="section-body">
                    <h3 class="section-title">{{ section.title }}</h3>
                    <p class="section-summary">{{ section.summary || '本章摘要生成失败，不影响阅读与出题' }}</p>
                    <p class="section-meta">
                      <span class="dot" :class="statusKey(section.status)"></span>
                      {{ statusLabel(section.status) }}
                      <span class="sep">·</span>
                      {{ formatChars(section.chars) }}
                    </p>
                  </div>

                  <div class="section-actions">
                    <button
                      type="button"
                      class="btn ghost sm"
                      :disabled="practiceBusy"
                      @click="openPractice(section)"
                    >
                      怎么练
                    </button>
                    <button
                      type="button"
                      class="btn primary sm"
                      @click="openSection(section, doc.folderId)"
                    >
                      开始阅读源文件
                    </button>
                  </div>
                </li>
              </ul>
              </section>
            </template>
          </details>
        </details>
        <DocumentCacheManager :folders="folders" :documents="studyDocuments"
                              :pending="folderLoading || documentLoading"
                              :unavailable="folderFailed || documentFailed" />

        <p v-if="loading || documentLoading || folderLoading" class="loading" role="status">加载中…</p>
      </div>
    </main>

    <dialog ref="organizerDialog" class="dialog organizer" aria-labelledby="organizer-title"
      @cancel.prevent="closeOrganizer">
      <form v-if="organizer" @submit.prevent="saveOrganizer">
        <h3 id="organizer-title">{{ organizerTitle }}</h3>
        <label v-if="organizer.document || organizer.file" class="field">
          <span>目标文件夹</span>
          <select v-model="organizerValue" required autofocus :disabled="organizerBusy">
            <option value="root">未分类</option>
            <option v-for="folder in sortedFolders" :key="folder.id" :value="folder.id">{{ folder.name }}</option>
          </select>
        </label>
        <label v-else class="field">
          <span>{{ organizer.rename ? '文件名称（保留 ' + organizer.ext + '）' : '文件夹名称' }}</span>
          <input v-model.trim="organizerValue" :maxlength="organizer.rename ? 255 - organizer.ext.length : 100" required autofocus :disabled="organizerBusy" />
        </label>
        <p v-if="organizerError" class="dialog-error" role="alert">{{ organizerError }}</p>
        <div class="dialog-foot">
          <button type="button" class="btn" :disabled="organizerBusy" @click="closeOrganizer">取消</button>
          <button type="submit" class="btn primary" :disabled="organizerBusy || !organizerValue">
            {{ organizerBusy ? '保存中…' : organizer.file ? '确认导入' : organizer.document ? '移动' : '保存' }}
          </button>
        </div>
      </form>
    </dialog>

    <dialog ref="deleteDialog" class="dialog organizer" aria-labelledby="delete-title"
      aria-describedby="delete-description" @cancel.prevent="closeDelete">
      <form v-if="documentToDelete" @submit.prevent="confirmDelete">
        <h3 id="delete-title">永久删除文件</h3>
        <p v-if="documentToDelete.kind === 'knowledge'" id="delete-description" class="delete-description">
          将永久删除「{{ documentToDelete.document.docTitle }}」的 {{ documentToDelete.document.sectionCount }} 个章节，以及关联的批注、追问、测验题目、作答记录、求助和复习排期。
        </p>
        <p v-else id="delete-description" class="delete-description">
          将永久删除服务器上的「{{ documentToDelete.document.filename }}」及其中的批注和追问。浏览器缓存可在资料库中单独清理。
        </p>
        <p v-if="deleteError" class="dialog-error" role="alert">{{ deleteError }}</p>
        <div class="dialog-foot">
          <button type="button" class="btn" autofocus :disabled="deleteBusy" @click="closeDelete">取消</button>
          <button type="submit" class="btn destructive" :disabled="deleteBusy">
            {{ deleteBusy ? '删除中…' : '永久删除' }}
          </button>
        </div>
      </form>
    </dialog>

    <!-- 粘贴文本弹层 -->
    <div v-if="pasteOpen" class="mask" @click.self="pasteOpen = false">
      <div class="dialog">
        <h3>粘贴文本</h3>
        <label class="field">
          <span>文档名</span>
          <input v-model="pasteTitle" maxlength="100" placeholder="例如：JUC 并发编程笔记" />
        </label>
        <label class="field">
          <span>正文（{{ pasteContent.length }} / 200000）</span>
          <textarea v-model="pasteContent" maxlength="200000" placeholder="把材料正文粘到这里…" />
        </label>
        <label v-if="sortedFolders.length" class="field">
          <span>目标文件夹</span>
          <select v-model="pasteFolder" :disabled="saving">
            <option value="">未分类</option>
            <option v-for="folder in sortedFolders" :key="folder.id" :value="folder.id">{{ folder.name }}</option>
          </select>
        </label>
        <p class="dialog-hint">保存后按标题逐章切分，每章生成摘要，章节多时需要等一会儿。</p>
        <p v-if="pasteError" class="dialog-error">{{ pasteError }}</p>
        <div class="dialog-foot">
          <button type="button" class="btn" @click="pasteOpen = false">取消</button>
          <button type="button" class="btn primary" :disabled="saving" @click="savePaste">
            {{ saving ? '保存中…' : '保存' }}
          </button>
        </div>
      </div>
    </div>

    <!-- 怎么练：按章节生成一个可动手的练习方案，追问落在 PRACTICE 会话 -->
    <div v-if="practiceOpen" class="mask" @click.self="closePractice">
      <div class="dialog practice">
        <h3>怎么练 · {{ practiceSection?.title }}</h3>

        <div v-if="practiceBusy" class="practice-state">
          <div class="spinner"></div>
          <p>正在根据这一章生成练习方案…</p>
          <span>约 10 秒</span>
        </div>
        <template v-else>
          <p v-if="practiceError" class="dialog-error">{{ practiceError }}</p>
          <div v-else class="practice-body">
            <template v-for="(block, i) in practiceBlocks" :key="i">
              <h4 v-if="block.heading" class="practice-heading">{{ block.text }}</h4>
              <p v-else class="practice-para">{{ block.text }}</p>
            </template>
          </div>
        </template>

        <div class="dialog-foot">
          <button type="button" class="btn" @click="closePractice">关闭</button>
          <button
            type="button"
            class="btn primary"
            :disabled="!practice?.conversationId"
            @click="continuePractice"
          >
            继续追问
          </button>
        </div>
      </div>
    </div>

    <!--
      上传/粘贴都没有真实进度：后端是「全部章节写完摘要」才返回一个响应，
      中途不推送进度。这里只给已等待秒数，不给假进度条。
    -->
    <div v-if="busy" class="mask center">
      <div class="busy-card">
        <div class="spinner"></div>
        <p>正在切分并逐章生成摘要…</p>
        <div class="busy-hint">已等待 {{ elapsed }} 秒 · 章节多时最多 1~2 分钟</div>
        <div class="sk-lines"><i style="width: 92%"></i><i style="width: 76%"></i><i style="width: 84%"></i></div>
      </div>
    </div>

    <input ref="fileInput" type="file" accept=".md,.txt,.pdf" hidden @change="onFilePicked" />
    <input ref="documentInput" type="file" accept=".pdf,.ppt,.pptx" hidden @change="onDocumentPicked" />
  </div>
</template>

<script setup>
import { duration, loadTimes } from '../utils/readingTime.js'
import FolderActions from '../components/FolderActions.vue'
import GuideLauncher from '../components/GuideLauncher.vue'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import { useLibraryDrag } from '../utils/useLibraryDrag.js'
import MoreMenu from '../components/MoreMenu.vue'
import BackLink from '../components/BackLink.vue'
import DocumentCacheManager from '../components/DocumentCacheManager.vue'
import { listDocuments, createItem, uploadItem, moveKnowledgeDocument, deleteKnowledgeDocument } from '../api/knowledge.js'
import {
  deleteStudyDocument, importStudyDocument, listStudyDocuments, moveStudyDocument, renameStudyDocument
} from '../api/studyDocuments.js'
import { listMaterialFolders, createMaterialFolder, renameMaterialFolder } from '../api/materialFolders.js'
import { guide as requestPracticeGuide } from '../api/practice.js'
import { redirectOn401, messageOf } from '../utils/apiError.js'
import { currentUserId } from '../stores/auth.js'
import {
  announceKnowledgeDocumentDeletion, announceStudyDocumentDeletion, saveCachedDocument, watchDocumentEvents
} from '../utils/documentCache.js'

const launcher = ref(null)
const route = useRoute()
const router = useRouter()

const docs = ref([])
const loading = ref(true)
const error = ref('')

const pasteOpen = ref(false)
const pasteTitle = ref('')
const pasteContent = ref('')
const pasteError = ref('')
const saving = ref(false)

const uploading = ref(false)
const fileInput = ref(null)
const studyDocuments = ref([])
const maxStudyDocumentMB = 50
const documentInput = ref(null)
const documentError = ref('')
const documentStatus = ref('')
const documentLoading = ref(true)
const importing = ref(false)
const importFile = ref('')
const slow = ref(false)
const importLabel = ref('')

const folders = ref([])
const folderLoading = ref(true)
const folderFailed = ref(false)
const documentFailed = ref(false)
const chapterFailed = ref(false)
const failedLists = computed(() => [
  folderFailed.value && '文件夹',
  documentFailed.value && 'PDF / PPT 资料',
  chapterFailed.value && '章节资料'
].filter(Boolean))
const incomplete = computed(() => loading.value || documentLoading.value || folderLoading.value || failedLists.value.length > 0)
const canAddMaterial = computed(() => !folderLoading.value && !folderFailed.value)
const alphabeticalFolders = computed(() => [...folders.value].sort((a, b) => a.name.localeCompare(b.name, 'zh-CN')))
const folderQuery = (folderId) => folderId ? { folder: folderId } : {}

const materialKey = doc => doc.id ? 'study:' + doc.id : 'knowledge:' + (doc.documentId || doc.docTitle)
const materials = computed(() => [...studyDocuments.value, ...docs.value])
async function moveMaterial(doc, folderId) {
  if (doc.id) await moveStudyDocument(doc.id, folderId)
  else await moveKnowledgeDocument(doc.documentId, folderId)
}
const { ordered, sortedFolders, rowAttrs, folderAttrs, emptyAttrs } = useLibraryDrag('materials', materials, materialKey,
  async (doc, folderId) => {
    documentStatus.value = ''
    await moveMaterial(doc, folderId)
    toggled.value.set(folderId || 'root', true)
  },
  e => { if (!redirectOn401(e, router, route)) documentStatus.value = typeof e === 'string' ? e : messageOf(e, '资料移动失败') },
  () => incomplete.value,
  alphabeticalFolders)
const groupedDocuments = computed(() => {
  const groups = new Map()
  for (const folder of [...sortedFolders.value, null]) {
    const id = folder?.id || 'root'
    groups.set(id, { folder, id, name: folder?.name || '未分类', items: [] })
  }
  for (const doc of ordered.value) groups.get(doc.folderId || 'root')?.items.push(doc)
  return [...groups.values()]
})

const toggled = ref(new Map())
const directory = computed(() => groupedDocuments.value.map(group => ({
  ...group, open: expanded(group.id, group.items.length)
})))
watch(() => route.query.folder, id => {
  if (id) toggled.value.delete(id)
})
function expanded(id, count = 0) {
  if (toggled.value.has(id)) return toggled.value.get(id)
  if (route.query.folder === id) return true
  try {
    const saved = sessionStorage.getItem(scrollKey('expand:' + id))
    if (saved !== null) return saved === 'true'
  } catch { /* 浏览器禁用存储 */ }
  return id === 'tree' || (id === 'root' && count > 0)
}
function revealFolder(folderId) {
  const tree = contentPane.value?.querySelector('.directory')
  if (!tree) return
  tree.open = true
  const branch = [...tree.querySelectorAll('.branch')].find(el => el.dataset.folder === (folderId || 'root'))
  if (branch) branch.open = true
}
function remember(id, event) {
  toggled.value.set(id, event.target.open)
  try { sessionStorage.setItem(scrollKey('expand:' + id), String(event.target.open)) } catch { /* 可选偏好 */ }
}

// Retry only idempotent list reads. Keep the other sources visible during recovery.
async function readList(fetchList, target, pending, failed) {
  pending.value = true
  failed.value = false
  try {
    for (let attempt = 0; attempt < 2; attempt++) {
      try {
        target.value = await fetchList()
        return
      } catch (e) {
        if (redirectOn401(e, router, route)) return
        const status = e.response?.status
        if (attempt || (status && status < 500)) {
          failed.value = true
          return
        }
        await new Promise(resolve => setTimeout(resolve, 600))
      }
    }
  } finally {
    pending.value = false
  }
}
const loadFolders = () => readList(listMaterialFolders, folders, folderLoading, folderFailed)
const loadStudyDocuments = () => readList(listStudyDocuments, studyDocuments, documentLoading, documentFailed)
const load = () => readList(listDocuments, docs, loading, chapterFailed)
function retryLists() {
  if (folderFailed.value) loadFolders()
  if (documentFailed.value) loadStudyDocuments()
  if (chapterFailed.value) load()
}

const organizerDialog = ref(null)
const organizer = ref(null)
const organizerValue = ref('')
const organizerError = ref('')
const organizerBusy = ref(false)
const organizerTitle = computed(() => {
  const action = organizer.value
  if (action?.rename) return '重命名文件'
  if (action?.file) return `导入 ${action.file.name}`
  if (action?.document) return `移动 ${action.document.docTitle || action.document.filename}`
  return action?.folder ? '重命名文件夹' : '新建文件夹'
})

async function showOrganizer(action, value) {
  organizer.value = action
  organizerValue.value = value
  organizerError.value = ''
  await nextTick()
  organizerDialog.value?.showModal()
}

function editFolder(folder) {
  return showOrganizer({ folder }, folder?.name || '')
}

function openRename(doc) {
  const dot = doc.filename.lastIndexOf('.')
  return showOrganizer({ rename: doc, ext: doc.filename.slice(dot) }, doc.filename.slice(0, dot))
}

function openMove(document, type) {
  return showOrganizer({ document, type }, document.folderId || 'root')
}

function closeOrganizer() {
  if (organizerBusy.value) return
  organizerDialog.value?.close()
  organizer.value = null
}

async function saveOrganizer() {
  const action = organizer.value
  const value = organizerValue.value.trim()
  if (!action || !value || organizerBusy.value) return
  if (action.file) {
    const folderId = value === 'root' ? undefined : value
    closeOrganizer()
    documentStatus.value = ''
    importFile.value = action.file.name
    importLabel.value = action.type === 'study' ? '正在上传并解析课件…' : '正在上传并整理章节…'
    slow.value = false
    const timer = setTimeout(() => { slow.value = true }, 8000)
    try {
      if (action.type === 'study') await importDocument(action.file, folderId)
      else await uploadChapters(action.file, folderId)
    } finally { clearTimeout(timer) }
    return
  }
  organizerBusy.value = true
  organizerError.value = ''
  try {
    if (action.rename) {
      const suffix = action.ext
      const filename = value.toLowerCase().endsWith(suffix.toLowerCase())
        ? value.slice(0, -suffix.length) + suffix
        : value + suffix
      const updated = await renameStudyDocument(action.rename.id, filename)
      action.rename.filename = updated.filename
    } else if (action.document) {
      const folderId = value === 'root' ? null : value
      await moveMaterial(action.document, folderId)
      action.document.folderId = folderId
    } else if (action.folder) {
      const folder = await renameMaterialFolder(action.folder.id, value)
      action.folder.name = folder.name
    } else {
      folders.value.push(await createMaterialFolder(value))
    }
  } catch (e) {
    if (!redirectOn401(e, router, route)) {
      organizerError.value = messageOf(e, '保存失败，请稍后重试')
    }
    return
  } finally {
    organizerBusy.value = false
  }
  closeOrganizer()
}

const deleteDialog = ref(null)
const documentToDelete = ref(null)
const deleteBusy = ref(false)
const deleteError = ref('')

async function openDelete(document, kind = 'original') {
  documentToDelete.value = { document, kind }
  deleteError.value = ''
  documentStatus.value = ''
  await nextTick()
  deleteDialog.value?.showModal()
}

function closeDelete() {
  if (deleteBusy.value) return
  deleteDialog.value?.close()
  documentToDelete.value = null
}

async function confirmDelete() {
  if (!documentToDelete.value || deleteBusy.value) return
  const { document, kind } = documentToDelete.value
  const knowledge = kind === 'knowledge'
  const userId = currentUserId.value
  deleteBusy.value = true
  deleteError.value = ''
  try {
    if (knowledge) {
      // 旧资料可能没有文档 ID，可使用组内的首个章节 ID。
      await deleteKnowledgeDocument(document.documentId || document.sections[0].knowledgeItemId)
    } else {
      await deleteStudyDocument(document.id)
    }
  } catch (e) {
    if (!redirectOn401(e, router, route)) {
      deleteError.value = messageOf(e, '删除失败，请刷新资料库后重试')
    }
    return
  } finally {
    deleteBusy.value = false
  }
  if (knowledge) {
    const sections = document.sections.map(section => section.knowledgeItemId)
    removeKnowledgeDocuments(sections)
    announceKnowledgeDocumentDeletion(userId, sections)
  } else {
    studyDocuments.value = studyDocuments.value.filter(item => item.id !== document.id)
    announceStudyDocumentDeletion(userId, document.id)
  }
  documentStatus.value = `已删除「${knowledge ? document.docTitle : document.filename}」`
  closeDelete()
}

function removeKnowledgeDocuments(sectionIds) {
  const removed = new Set(sectionIds)
  docs.value = docs.value.filter(document => !document.sections.some(section => removed.has(section.knowledgeItemId)))
}

async function onDocumentPicked(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file || importing.value || !canAddMaterial.value) return
  documentError.value = ''
  if (file.size > maxStudyDocumentMB * 1024 * 1024) {
    documentError.value = '请选择 ' + maxStudyDocumentMB + ' MB 以内的 PDF 或 PowerPoint 文件'
    return
  }
  await showOrganizer({ file, type: 'study' }, 'root')
}

async function importDocument(file, folderId) {
  importing.value = true
  try {
    const userId = currentUserId.value
    const doc = await importStudyDocument(file, folderId)
    importLabel.value = '导入成功，正在打开课件…'
    if (doc.format === 'PDF' && userId) {
      await saveCachedDocument(userId, doc, file, () => currentUserId.value === userId).catch(() => {})
    }
    studyDocuments.value.unshift(doc)
    revealFolder(folderId)
    await router.push({ name: 'study-document', params: { documentId: doc.id }, query: folderQuery(doc.folderId) })
  } catch (e) {
    if (!redirectOn401(e, router, route)) {
      documentError.value = messageOf(e, '导入失败，请检查文件格式与大小')
    }
  } finally {
    importing.value = false
  }
}

// 怎么练：弹层展示 PRACTICE 会话首轮内容，追问跳到对应会话
const practiceOpen = ref(false)
const practiceSection = ref(null)
const practice = ref(null)
const practiceBusy = ref(false)
const practiceError = ref('')

// 练习方案是模型输出的 markdown 文本：只做最小渲染（去 # / ** 标记，按空行分块），不引第三方 markdown 库
const practiceBlocks = computed(() => {
  const content = practice.value?.content
  if (!content) return []
  const result = []
  let buffer = []
  const flush = () => {
    if (!buffer.length) return
    result.push({ heading: false, text: buffer.join('\n').replace(/[ \t]+$/gm, '') })
    buffer = []
  }
  for (const line of content.split(/\r?\n/)) {
    if (!line.trim()) {
      flush()
      continue
    }
    const m = line.match(/^(#{1,6})\s+(.*)$/)
    if (m) {
      flush()
      result.push({ heading: true, text: m[2].trim().replace(/\*\*/g, '') })
    } else {
      buffer.push(line.replace(/\*\*/g, ''))
    }
  }
  flush()
  return result
})

// 上传与粘贴共用一套「忙碌」态：两者都在等同一个慢接口
const busy = computed(() => uploading.value || saving.value)
const elapsed = ref(0)
let elapsedTimer = null

function startElapsed() {
  elapsed.value = 0
  stopElapsed()
  elapsedTimer = setInterval(() => {
    elapsed.value += 1
  }, 1000)
}
function stopElapsed() {
  if (elapsedTimer) {
    clearInterval(elapsedTimer)
    elapsedTimer = null
  }
}

const pasteFolder = ref('')
function openPaste() {
  pasteFolder.value = ''
  pasteTitle.value = ''
  pasteContent.value = ''
  pasteError.value = ''
  pasteOpen.value = true
}

async function savePaste() {
  if (!canAddMaterial.value) return
  pasteError.value = ''
  if (!pasteTitle.value.trim() || !pasteContent.value.trim()) {
    pasteError.value = '文档名和正文都不能为空'
    return
  }
  saving.value = true
  startElapsed()
  try {
    await createItem(pasteTitle.value.trim(), pasteContent.value, pasteFolder.value || undefined)
    pasteOpen.value = false
    await load()
    revealFolder(pasteFolder.value)
  } catch (e) {
    if (redirectOn401(e, router, route)) return
    pasteError.value = messageOf(e, '保存失败，请稍后重试')
  } finally {
    saving.value = false
    stopElapsed()
  }
}

function pickFile() {
  fileInput.value?.click()
}

async function onFilePicked(event) {
  const file = event.target.files?.[0]
  // 先清空 value：否则连续选同一个文件不会再触发 change
  event.target.value = ''
  if (!file || !canAddMaterial.value) return
  error.value = ''
  if (file.size > 5 * 1024 * 1024) {
    error.value = '章节资料文件请控制在 5 MB 以内'
    return
  }
  await showOrganizer({ file, type: 'knowledge' }, 'root')
}

async function uploadChapters(file, folderId) {
  uploading.value = true
  startElapsed()
  try {
    let text
    try {
      if (/\.(md|txt)$/i.test(file.name)) text = await file.text()
      if (/\.pdf$/i.test(file.name)) {
        const { extractPdfText } = await import('../utils/pdfPreview.js')
        text = await extractPdfText(file)
      }
    } catch {
      // 浏览器无法提取文字时，由服务端上传入口继续解析并返回具体错误。
    }
    if (text?.trim() && (!/\.pdf$/i.test(file.name) || text.length >= 100) && text.length <= 200_000) {
      const dot = file.name.lastIndexOf('.')
      const stem = dot > 0 ? file.name.slice(0, dot) : file.name
      const title = stem.trim() ? stem.slice(0, 100) : '未命名资料'
      await createItem(title, text, folderId, file.name)
    } else {
      await uploadItem(file, undefined, folderId)
    }
    await load()
    revealFolder(folderId)
    documentStatus.value = '已导入「' + file.name + '」'
  } catch (e) {
    if (redirectOn401(e, router, route)) return
    error.value = messageOf(e, '上传失败，请检查文件格式与大小')
  } finally {
    uploading.value = false
    stopElapsed()
  }
}

function openSection(section, folderId) {
  router.push({
    name: 'section-read', params: { knowledgeItemId: section.knowledgeItemId }, query: folderQuery(folderId)
  })
}

async function openPractice(section) {
  practiceSection.value = section
  practice.value = null
  practiceError.value = ''
  practiceOpen.value = true
  practiceBusy.value = true
  try {
    practice.value = await requestPracticeGuide(section.knowledgeItemId)
  } catch (e) {
    if (redirectOn401(e, router, route)) {
      practiceOpen.value = false
      return
    }
    practiceError.value = messageOf(e, '练习方案生成失败，请稍后重试')
  } finally {
    practiceBusy.value = false
  }
}

function closePractice() {
  // 请求还没回来也允许关闭：不能把用户困在一个只能等结果的弹层里
  practiceOpen.value = false
  practiceBusy.value = false
}

function continuePractice() {
  if (!practice.value?.conversationId) return
  practiceOpen.value = false
  router.push({
    name: 'guide-conversation',
    params: { conversationId: practice.value.conversationId }
  })
}

// 三态只认服务端返回的枚举，前端不做二次推导
const STATUS = {
  NOT_STARTED: { label: '未开始', key: 'todo' },
  IN_PROGRESS: { label: '进行中', key: 'doing' },
  PASSED: { label: '已通过', key: 'done' }
}
const statusLabel = (status) => STATUS[status]?.label || status
const statusKey = (status) => STATUS[status]?.key || 'todo'

const percentOf = (doc) =>
  doc.sectionCount ? `${Math.round((doc.passedCount / doc.sectionCount) * 100)}%` : '0%'

const formatChars = (chars) => `${Number(chars || 0).toLocaleString('zh-CN')} 字`

const contentPane = ref(null)
const hasScrolled = ref(false)
function scrollKey(path) {
  return 'materials-scroll:' + currentUserId.value + ':' + path
}
function savePosition() {
  if (!contentPane.value) return
  try {
    sessionStorage.setItem(scrollKey('directory'), String(contentPane.value.scrollTop))
  } catch { /* 浏览器可能禁用存储 */ }
}
function restorePosition() {
  if (!contentPane.value) return
  try {
    contentPane.value.scrollTop = Number(sessionStorage.getItem(scrollKey('directory'))) || 0
  } catch { contentPane.value.scrollTop = 0 }
}
onBeforeRouteLeave(savePosition)
onBeforeRouteUpdate(savePosition)
watch(() => route.fullPath, restorePosition, { flush: 'post' })
onMounted(async () => {
  void loadTimes()
  await Promise.all([load(), loadStudyDocuments(), loadFolders()])
  await nextTick()
  // 先到的列表可能已可滚动，慢请求完成时不要拉回用户刚刚离开的位置。
  if (!hasScrolled.value && contentPane.value?.scrollTop === 0) restorePosition()
})
let stopDocumentEvents
onMounted(() => {
  stopDocumentEvents = watchDocumentEvents(event => {
    if (event?.type === 'knowledge-document' && event.account === currentUserId.value && Array.isArray(event.sectionIds)) {
      removeKnowledgeDocuments(event.sectionIds)
    }
  })
})
onBeforeUnmount(stopElapsed)
onBeforeUnmount(() => stopDocumentEvents?.())
</script>

<style scoped>
.import-overlay {position:fixed;inset:0;background:#1115;z-index:1000;display:grid;place-items:center}
.import-overlay div {background:var(--ui-surface);padding:32px;border-radius:18px;display:grid;justify-items:center;gap:12px;max-width:min(90vw,430px);overflow-wrap:anywhere}
.import-overlay small {color:var(--ui-ink-soft)}
/* 设计令牌：浅色底 + 黑主按钮 + DeepSeek 蓝强调（对齐 ChatGPT / DeepSeek 网页版） */
.page {
  --bg: var(--ui-bg);
  --surface: var(--ui-surface);
  --ink: var(--ui-ink);
  --ink-soft: var(--ui-ink-soft);
  --ink-dim: var(--ui-ink-dim);
  --line: rgb(var(--ui-edge) / 0.08);
  --brand: var(--ui-ink);
  --brand-lit: var(--ui-accent);
  --amber: light-dark(#d97706, #efbd73);
  --radius-pill: 999px;
  --ease: cubic-bezier(0.22, 1, 0.36, 1);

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
  padding: 28px 32px 72px;
}
.library-header, .top-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
}
.library-header { padding: 18px 24px 18px 14px; min-height: 82px; border-bottom: 1px solid var(--line); }
.library-header h1 { margin: 0; font-size: 22px; }
.library-header p { margin: 0; color: var(--ink-soft); font-size: 13px; }
.top-actions { margin-left: auto; }
@media (max-width: 960px) {
  .library-header p { display: none; }
}
@media (max-width: 680px) {
  .library-header { padding: 8px; gap: 4px; }
  .library-header h1 { font-size: 18px; }
  .top-actions { margin-left: 0; gap: 4px; }
  .top-actions .btn { padding: 7px; font-size: 12px; }
}
.imported-row .format {
  flex: none;
  min-width: 48px;
  padding: 6px;
  border: 1px solid light-dark(#e4ded0, #404550);
  border-radius: 6px;
  background: light-dark(#f7f3ea, #373028);
  color: light-dark(#715323, #efbd73);
  font-size: 11px;
  font-weight: 700;
  text-align: center;
}
.imported-row .section-title {
  overflow-wrap: anywhere;
}
.imported-row .btn {
  flex-shrink: 0;
}

.btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 9px 18px;
  border-radius: var(--radius-pill);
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
  background: var(--ui-ink);
  border-color: var(--ui-ink);
  color: var(--ui-surface);
  font-weight: 500;
}
.btn.primary:hover {
  background: var(--ui-ink-hover);
}
.btn.ghost {
  border-color: rgb(var(--ui-edge) / 0.14);
  color: var(--ink-soft);
  background: var(--ui-surface);
}
.btn.ghost:hover {
  background: var(--ui-hover);
  color: var(--ink);
}
.btn.ghost.delete-action {
  color: light-dark(#9d2f21, #ff9589);
}
.btn.destructive {
  border-color: light-dark(#9d2f21, #ff9589);
  background: light-dark(#9d2f21, #ff9589);
  color: var(--ui-surface);
}
.btn.destructive:hover {
  background: light-dark(#82251a, #ff9589);
}
.btn.sm {
  padding: 8px 15px;
  font-size: 12.5px;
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
.document-status {
  margin: 0 0 20px;
  color: var(--ink-soft);
  font-size: 13px;
  overflow-wrap: anywhere;
}

.directory { position: relative; padding: 16px; margin-bottom: 16px; border: 1px solid var(--line); border-radius: 10px; background: var(--surface); }
summary { font-weight: 600; cursor: pointer; overflow-wrap: anywhere; }
.directory > summary { line-height: 32px; }
.folder-tools { display: flex; align-items: center; gap: 12px; color: var(--ink-soft); font-size: 13px; }
.folder-tools { position: absolute; right: 16px; top: 16px; }
.branch { margin: 12px 0 0 14px; border-top: 1px solid var(--line); padding: 16px 0 4px; }
.branch summary { font-size: 15px; }
.branch svg { vertical-align: -4px; margin: 0 6px; }
.branch small { color: var(--ink-soft); margin-left: 8px; font-weight: 400; }
.no-files { margin: 14px 0 0 18px; }
.folder-row { display: inline-flex; align-items: center; vertical-align: middle; width: calc(100% - 22px); flex-wrap: wrap; gap: 10px 16px; }
.folder-name { line-height: 32px; min-width: 0; overflow-wrap: anywhere; }
.branch > summary { display: flex; align-items: flex-start; }
.branch > summary::before { content: '▶'; width: 16px; flex: none; font-size: 12px; line-height: 32px; }
.branch[open] > summary::before { content: '▼'; }
@media (max-width: 700px) {
  .branch .folder-row { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 7px; width: calc(100% - 16px); }
}
.versions { margin: 12px 0 4px 20px; color: var(--ink-soft); }
.versions summary { font-weight: 500; font-size: 13px; }
.versions a { display: block; margin: 8px 0; color: var(--ui-accent); font-size: 13px; }

/* 文件名链接覆盖整行，独立操作保留各自的点击区域。 */
.imported-row { position: relative; isolation: isolate; }
.imported-row .section-title a::after { content: ''; position: absolute; inset: 0; }
.imported-row .section-title a:focus-visible::after { outline: 2px solid var(--accent); }
.imported-row .section-actions > * { position: relative; z-index: 1; }
.branch .doc { margin: 18px 0 0 18px; }
.branch .imported-row { padding-block: 12px; align-items: center; }
.branch .imported-row { margin-left: 18px; }
@media (max-width: 700px) { .branch .imported-row { margin-left: 0; } }
.branch .doc-title, .no-files { color: var(--ink-soft); font-size: 13px; }
@media (max-width: 620px) {
  .folder-tools { position: static; margin-top: 8px; flex-wrap: wrap; }
  .branch, .branch .doc { margin-left: 0; }
}

/* ---------- 文档分组 ---------- */
.doc + .doc {
  margin-top: 64px;
}
.doc-head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 24px;
  padding-bottom: 16px;
  border-bottom: 1px solid var(--line);
}
.doc-text {
  min-width: 0;
}
.doc-title {
  margin: 0;
  font-size: 28px;
  font-weight: 800;
  letter-spacing: -0.02em;
  color: var(--ink);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.doc-meta {
  margin: 8px 0 0;
  font-size: 11.5px;
  letter-spacing: 0.2px;
  color: var(--ink-dim);
}
.doc-tools {
  display: flex;
  align-items: center;
  gap: 12px;
}
.doc-progress {
  flex: none;
  width: 200px;
  height: 3px;
  border-radius: var(--radius-pill);
  background: rgb(var(--ui-edge) / 0.08);
  overflow: hidden;
}
.doc-progress i {
  display: block;
  height: 100%;
  border-radius: var(--radius-pill);
  background: var(--ui-ink);
  transition: width 0.5s var(--ease);
}

/* ---------- 章节行：不用卡片，靠发丝线分隔 ---------- */
.sections {
  margin: 0;
  padding: 0;
  list-style: none;
}
.section {
  display: grid;
  grid-template-columns: 44px minmax(0, 1fr) auto;
  gap: 20px;
  align-items: start;
  padding: 26px 4px 24px;
  border-bottom: 1px solid var(--line);
  transition: background 0.16s ease;
}
.section:hover {
  background: rgb(var(--ui-edge) / 0.02);
}
.section-no {
  padding-top: 3px;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
  color: var(--ink-dim);
}
.section-body {
  min-width: 0;
}
.section-title {
  margin: 0;
  font-size: 16.5px;
  font-weight: 600;
  line-height: 1.45;
  color: var(--ink);
  transition: color 0.16s ease;
}
.section:hover .section-title {
  color: light-dark(#000000, #e8e9ee);
}
.section-summary {
  margin: 7px 0 0;
  font-size: 13px;
  line-height: 1.72;
  color: var(--ink-soft);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.section-meta {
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
.dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex: none;
}
.dot.todo {
  background: light-dark(#d4d4d8, #404550);
}
.dot.doing {
  background: var(--amber);
  box-shadow: 0 0 0 3px rgba(217, 119, 6, 0.12);
}
.dot.done {
  background: light-dark(#10a37f, #6dd7b5);
  box-shadow: 0 0 0 3px rgba(16, 163, 127, 0.14);
}
.section-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  padding-top: 2px;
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
  margin: 0;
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

/* ---------- 弹层 ---------- */
.mask {
  position: fixed;
  inset: 0;
  z-index: 20;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
  background: rgba(0, 0, 0, 0.35);
  backdrop-filter: blur(2px);
}
.dialog {
  width: min(620px, 100%);
  max-height: 88vh;
  overflow-y: auto;
  padding: 26px;
  border-radius: 18px;
  border: 1px solid rgb(var(--ui-edge) / 0.08);
  background: var(--surface);
  box-shadow: 0 20px 48px rgb(var(--ui-edge) / 0.14);
}
.dialog h3 {
  margin: 0 0 18px;
  font-size: 17px;
  font-weight: 600;
  color: var(--ink);
}
.organizer {
  width: min(440px, calc(100% - 40px));
  color: var(--ink);
}
.organizer::backdrop {
  background: rgba(0, 0, 0, 0.35);
  backdrop-filter: blur(2px);
}
.delete-description {
  margin: 0 0 20px;
  line-height: 1.65;
  font-size: 14px;
  overflow-wrap: anywhere;
}
.field {
  display: flex;
  flex-direction: column;
  gap: 7px;
  margin-bottom: 16px;
}
.field span {
  font-size: 11.5px;
  color: var(--ink-dim);
}
.field input,
.field textarea,
.field select {
  width: 100%;
  padding: 11px 13px;
  border-radius: 12px;
  border: 1px solid rgb(var(--ui-edge) / 0.12);
  background: var(--ui-surface);
  color: var(--ink);
  outline: none;
  transition: border-color 0.16s ease;
}
.field input:focus,
.field textarea:focus,
.field select:focus {
  border-color: rgba(0, 0, 0, 0.3);
}
.field textarea {
  min-height: 240px;
  resize: vertical;
  line-height: 1.7;
}
.dialog-hint {
  margin: -4px 0 12px;
  font-size: 12px;
  color: var(--ink-dim);
}
.dialog-error {
  margin: 0 0 12px;
  color: var(--ui-danger);
  font-size: 12.5px;
}
.dialog-foot {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
}

.dialog.practice {
  width: min(680px, 100%);
}
.practice-state {
  padding: 42px 0 34px;
  text-align: center;
}
.practice-state p {
  margin: 0;
  font-size: 13.5px;
  color: var(--ink);
}
.practice-state span {
  display: block;
  margin-top: 8px;
  font-size: 11.5px;
  color: var(--ink-dim);
}
.practice-body {
  max-height: 52vh;
  margin-bottom: 20px;
  padding-right: 6px;
  overflow-y: auto;
  font-size: 14px;
  line-height: 1.9;
  color: light-dark(#3f3f4b, #b8bfcc);
}
.practice-heading {
  margin: 1.5em 0 0.5em;
  font-size: 14.5px;
  font-weight: 600;
  letter-spacing: 0;
  color: var(--ink);
}
.practice-body > .practice-heading:first-child {
  margin-top: 0;
}
.practice-para {
  margin: 0 0 0.9em;
  white-space: pre-line;
}

.busy-card {
  width: 360px;
  padding: 28px 26px;
  border-radius: 18px;
  border: 1px solid rgb(var(--ui-edge) / 0.08);
  background: var(--surface);
  box-shadow: 0 20px 48px rgb(var(--ui-edge) / 0.14);
  text-align: center;
}
.busy-card p {
  margin: 0;
  font-size: 13.5px;
  color: var(--ink);
}
.busy-hint {
  margin-top: 8px;
  font-size: 11.5px;
  color: var(--ink-dim);
}
.spinner {
  width: 24px;
  height: 24px;
  margin: 0 auto 16px;
  border-radius: 50%;
  border: 2px solid rgb(var(--ui-edge) / 0.1);
  border-top-color: var(--ui-ink);
  animation: spin 0.9s linear infinite;
}
@keyframes spin {
  to { transform: rotate(360deg); }
}
.sk-lines {
  margin-top: 20px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.sk-lines i {
  display: block;
  height: 8px;
  border-radius: 4px;
  background: linear-gradient(90deg, rgb(var(--ui-edge) / 0.04), rgb(var(--ui-edge) / 0.1), rgb(var(--ui-edge) / 0.04));
  background-size: 200% 100%;
  animation: shimmer 1.4s linear infinite;
}
@keyframes shimmer {
  to { background-position: -200% 0; }
}

@media (max-width: 820px) {
  .inner {
    padding: 28px 18px 56px;
  }
  .doc-head {
    flex-direction: column;
    align-items: flex-start;
    gap: 14px;
  }
  .doc-title {
    font-size: 22px;
    white-space: normal;
  }
  .doc-progress {
    width: auto;
    flex: 1;
  }
  .doc-tools {
    width: 100%;
  }
  .section {
    grid-template-columns: 30px minmax(0, 1fr);
    gap: 12px;
  }
  .section-actions {
    grid-column: 2;
    padding-top: 12px;
  }
  .imported-row {
    grid-template-columns: 48px minmax(0, 1fr);
  }
  .imported-row .section-actions {
    flex-wrap: wrap;
  }
}
@media (prefers-reduced-motion: reduce) {
  .section,
  .btn,
  .spinner,
  .sk-lines i {
    animation: none;
    transition: none;
  }
}
</style>
