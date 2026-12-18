<script setup>
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { requestedStarts, listGuides, newGuide, saveGuide } from '../utils/studyGuide.js'

const props = defineProps({ incomplete: Boolean })
const router = useRouter()
const guides = ref([])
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
  if (busy.value || props.incomplete || !group.items.length) return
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

defineExpose({ start, busy })
</script>

<template>
  <details v-if="guides.length" class="history" open>
    <summary>我的复习资料 · {{ guides.length }}</summary>
    <RouterLink v-for="g in guides" :key="g.id" :to="{ name: 'study-guide', params: { guideId: g.id } }">
      <span>{{ g.title }}</span><small>{{ g.complete ? '查看导图和讲义' : '继续生成' }} · {{ new Date(g.updated).toLocaleString() }}</small>
    </RouterLink>
  </details>
  <small v-if="error" role="alert">{{ error }}</small>
  <small v-if="busy" role="status">正在创建复习资料…</small>
</template>

<style scoped>
.history { padding: 14px 18px; border: 1px solid var(--line); border-radius: 14px; margin-bottom: 18px; }
summary { cursor: pointer; font-weight: 600; }
.history a { display: flex; justify-content: space-between; gap: 10px; flex-wrap: wrap; padding-top: 12px; color: var(--ui-accent); text-decoration: none; }
small { color: var(--ui-ink-soft); line-height: 1.65; }
</style>
