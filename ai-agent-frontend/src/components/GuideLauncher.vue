<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { requestedStarts, listGuides, newGuide, saveGuide } from '../utils/studyGuide.js'

const props = defineProps({ incomplete: Boolean })
const router = useRouter()
const guides = ref(null)
const ready = computed(() => guides.value !== null)
const error = ref('')
const busy = ref(false)

onMounted(async () => {
  try {
    guides.value = await listGuides()
  } catch {
    error.value = '无法读取复习记录，请检查服务和数据库迁移。'
  }
})

async function start(group, view) {
  if (!ready.value || byFolder.value.get(group.id)?.latest || busy.value || props.incomplete || !group.items.length) return
  busy.value = true
  error.value = ''
  const guide = newGuide(group, view)
  try {
    await saveGuide(guide)
    requestedStarts.add(guide.id)
    await router.push({ name: 'study-guide', params: { guideId: guide.id } })
  } catch (e) {
    requestedStarts.delete(guide.id)
    error.value = e.response?.data?.message || '创建失败，请确认数据库已升级。'
  } finally {
    busy.value = false
  }
}

const byFolder = computed(() => {
  const groups = new Map()
  for (const guide of guides.value ?? []) {
    const key = guide.folder || 'root'
    if (!groups.has(key)) groups.set(key, { latest: null, history: [] })
    const bucket = groups.get(key)
    if (guide.complete && !bucket.latest) bucket.latest = guide
    else bucket.history.push(guide)
  }
  return groups
})

defineExpose({ start, busy, ready, byFolder })
</script>

<template>
  <small v-if="error" role="alert">{{ error }}</small>
  <small v-if="busy" role="status">正在创建复习资料…</small>
</template>
