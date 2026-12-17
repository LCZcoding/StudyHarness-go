import { computed, ref, shallowRef, watch } from 'vue'
import { currentUserId } from '../stores/auth.js'
import './libraryDrag.css'

// Keep a single order across filtered views. Only folder drops change note membership.
export function useLibraryDrag(name, items, keyOf, move, report, disabled) {
  const storageKey = computed(() => 'library-order:' + name + ':' + currentUserId.value)
  const order = ref([])
  const source = shallowRef(null)
  const busy = ref(false)
  const indicator = ref('')
  function clear() {
    source.value = null
    indicator.value = ''
  }
  watch(storageKey, key => {
    clear()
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

  async function drop(target, folder, after) {
    const item = source.value
    clear()
    if (!item || busy.value || disabled() || item === target) return
    const key = storageKey.value
    busy.value = true
    try {
      if (folder !== undefined && (item.folderId || null) !== folder) {
        await move(item, folder)
        if (key !== storageKey.value) return
        item.folderId = folder
      }
      if (!target) return
      const keys = ordered.value.map(keyOf).filter(id => id !== keyOf(item))
      const index = keys.indexOf(keyOf(target))
      if (index < 0) return
      keys.splice(index + Number(after), 0, keyOf(item))
      order.value = keys
      try { localStorage.setItem(key, JSON.stringify(keys)) }
      catch { report('浏览器无法保存排序，当前顺序仅在本页有效') }
    } catch (error) {
      report(error)
    } finally {
      busy.value = false
    }
  }

  function targetAttrs(target, folder) {
    const id = target ? 'item:' + keyOf(target) : 'folder:' + folder
    const position = event => {
      if (!target) return 'inside'
      const rect = event.currentTarget.getBoundingClientRect()
      return event.clientY < rect.top + rect.height / 2 ? 'before' : 'after'
    }
    return {
      'data-drop': indicator.value.startsWith(id + '/') ? indicator.value.slice(id.length + 1) : undefined,
      onDragover(event) {
        if (!source.value || target === source.value) return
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
        if (!source.value) return
        event.preventDefault()
        drop(target, folder, position(event) === 'after')
      }
    }
  }
  function rowAttrs(item, folder) {
    return {
      ...targetAttrs(item, folder),
      draggable: !busy.value && !disabled(),
      onDragstart(event) {
        if (disabled() || busy.value) return event.preventDefault()
        source.value = item
        event.dataTransfer.effectAllowed = 'move'
        event.dataTransfer.setData('text/plain', String(keyOf(item)))
      },
      onDragend: clear
    }
  }
  return { ordered, rowAttrs, folderAttrs: folder => targetAttrs(null, folder) }
}
