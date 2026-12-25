import { computed, ref, shallowRef, watch } from 'vue'
import { currentUserId } from '../stores/auth.js'
import './libraryDrag.css'

function useOrder(name, items, keyOf, report) {
  const storageKey = computed(() => 'library-order:' + name + ':' + currentUserId.value)
  const order = ref([])
  watch(storageKey, key => {
    order.value = []
    try {
      const saved = JSON.parse(localStorage.getItem(key))
      if (Array.isArray(saved)) order.value = saved
    } catch { /* Storage is optional. */ }
  }, { immediate: true })
  const ordered = computed(() => {
    if (!order.value.length) return items.value
    const rank = new Map(order.value.map((key, index) => [key, index]))
    // 新资料追加到手动排序之后，笔记和文件夹沿用原来的置顶规则。
    const unranked = name === 'materials' ? order.value.length : -1
    return [...items.value].sort((a, b) => (rank.get(keyOf(a)) ?? unranked) - (rank.get(keyOf(b)) ?? unranked))
  })

  function insert(item, target, after) {
    const keys = ordered.value.map(keyOf).filter(id => id !== keyOf(item))
    const index = keys.indexOf(keyOf(target))
    if (index < 0) return
    keys.splice(index + Number(after), 0, keyOf(item))
    order.value = keys
    try { localStorage.setItem(storageKey.value, JSON.stringify(keys)) }
    catch { report('浏览器无法保存排序，当前顺序仅在本页有效') }
  }
  return { ordered, insert }
}

export function useLibraryDrag(name, items, keyOf, move, report, disabled, folders) {
  const itemOrder = useOrder(name, items, keyOf, report)
  const folderOrder = useOrder(name + '-folders', folders, folder => folder.id, report)
  const source = shallowRef(null)
  const busy = ref(false)
  const indicator = ref('')
  function clear() {
    source.value = null
    indicator.value = ''
  }
  watch(currentUserId, clear)

  async function drop(target, folder, after) {
    const drag = source.value
    clear()
    if (!drag || busy.value || disabled() || drag.item === target) return
    const { item, isFolder } = drag
    if (isFolder) {
      if (target) folderOrder.insert(item, target, after)
      return
    }
    const account = currentUserId.value
    busy.value = true
    try {
      if (folder !== undefined && (item.folderId || null) !== folder) {
        await move(item, folder)
        if (account !== currentUserId.value) return
        item.folderId = folder
      }
      if (target) itemOrder.insert(item, target, after)
    } catch (error) {
      report(error)
    } finally {
      busy.value = false
    }
  }

  function targetAttrs(target, folder, isFolder = false) {
    const id = isFolder ? 'dir:' + target.id : target ? 'item:' + keyOf(target) : 'folder:' + folder
    const accepts = () => source.value?.isFolder === isFolder && source.value.item !== target
    const position = event => {
      if (!target) return 'inside'
      const rect = event.currentTarget.getBoundingClientRect()
      return event.clientY < rect.top + rect.height / 2 ? 'before' : 'after'
    }
    // 拖过图标、文字等子元素时会先收到 dragenter，停住时不一定再有 dragover。
    function indicate(event) {
      if (!accepts()) return
      event.preventDefault()
      event.dataTransfer.dropEffect = 'move'
      indicator.value = id + '/' + position(event)
    }
    return {
      'data-drop': indicator.value.startsWith(id + '/') ? indicator.value.slice(id.length + 1) : undefined,
      onDragenter: indicate,
      onDragover: indicate,
      onDragleave(event) {
        if (!event.currentTarget.contains(event.relatedTarget) && indicator.value.startsWith(id + '/')) {
          indicator.value = ''
        }
      },
      onDrop(event) {
        if (!accepts()) return
        event.preventDefault()
        drop(target, folder, position(event) === 'after')
      }
    }
  }
  function draggable(item, isFolder) {
    return {
      draggable: !busy.value && !disabled(),
      'data-dragging': source.value?.item === item ? 'true' : undefined,
      onDragstart(event) {
        if (disabled() || busy.value) return event.preventDefault()
        source.value = { item, isFolder }
        event.dataTransfer.effectAllowed = 'move'
        event.dataTransfer.setData('text/plain', String(isFolder ? item.id : keyOf(item)))
      },
      onDragend: clear
    }
  }
  function rowAttrs(item, folder) {
    return { ...targetAttrs(item, folder), ...draggable(item, false) }
  }
  function folderAttrs(folder) {
    if (!folder) return targetAttrs(null, null)
    // The same header receives files or acts as an insertion point for folders.
    const target = source.value?.isFolder ? targetAttrs(folder, undefined, true) : targetAttrs(null, folder.id)
    return { ...target, ...draggable(folder, true) }
  }
  return {
    ordered: itemOrder.ordered, sortedFolders: folderOrder.ordered, rowAttrs, folderAttrs,
    emptyAttrs: folder => targetAttrs(null, folder)
  }
}
