import { computed, onUnmounted, ref, shallowRef, watch } from 'vue'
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
    // Newly imported items stay at the top in server order.
    return [...items.value].sort((a, b) => (rank.get(keyOf(a)) ?? -1) - (rank.get(keyOf(b)) ?? -1))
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

function showCard(event, kind, title) {
  const card = document.createElement('div')
  card.className = 'library-drag-card'
  card.setAttribute('aria-hidden', 'true')
  const badge = document.createElement('span')
  badge.textContent = kind
  const label = document.createElement('strong')
  label.textContent = title
  card.append(badge, label)
  document.body.append(card)
  // Keep the native drop behavior, replacing the browser's screenshot of the whole row.
  event.dataTransfer.setDragImage(document.createElement('canvas'), 0, 0)
  function follow(e) {
    const x = Math.max(4, Math.min(e.clientX + 14, window.innerWidth - card.offsetWidth - 8))
    const y = e.clientY + card.offsetHeight + 20 < window.innerHeight
      ? e.clientY + 12 : e.clientY - card.offsetHeight - 12
    card.style.transform = 'translate3d(' + x + 'px,' + y + 'px,0)'
  }
  follow(event)
  document.addEventListener('dragover', follow, true)
  return () => {
    document.removeEventListener('dragover', follow, true)
    card.remove()
  }
}

export function useLibraryDrag(name, items, keyOf, move, report, disabled, folders, describe) {
  const itemOrder = useOrder(name, items, keyOf, report)
  const folderOrder = useOrder(name + '-folders', folders, folder => folder.id, report)
  const source = shallowRef(null)
  const busy = ref(false)
  const indicator = ref('')
  let hideCard
  function clear() {
    hideCard?.()
    hideCard = null
    source.value = null
    indicator.value = ''
  }
  onUnmounted(clear)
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
    return {
      'data-drop': indicator.value.startsWith(id + '/') ? indicator.value.slice(id.length + 1) : undefined,
      onDragover(event) {
        if (!accepts()) return
        event.preventDefault()
        event.dataTransfer.dropEffect = 'move'
        indicator.value = id + '/' + position(event)
      },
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
        hideCard = showCard(event, ...(isFolder ? ['文件夹', item.name] : describe(item)))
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
