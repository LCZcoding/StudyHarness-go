<template>
  <RouterLink v-if="to" :to="to" custom v-slot="{ href, navigate }" replace>
    <a class="back-link" :href="href" @click="goBack($event, href, navigate)">← 返回</a>
  </RouterLink>
  <button v-else type="button" class="back-link" @click="$emit('return')">← 返回</button>
</template>

<script setup>
import { useRouter } from 'vue-router'

const router = useRouter()
defineProps({ to: [Object, String] })
defineEmits(['return'])

// 已在上一条历史记录时直接后退，避免浏览器连续两次回到同一页。
function goBack(event, href, navigate) {
  const modified = event.metaKey || event.ctrlKey || event.altKey || event.shiftKey || event.button !== 0
  if (!modified && router.options.history.state.back === href) {
    event.preventDefault()
    router.back()
  } else {
    navigate(event)
  }
}
</script>

<style scoped>
.back-link {
  display: inline-flex;
  align-items: center;
  min-height: 36px;
  padding: 0 10px;
  border-radius: 8px;
  font-size: 14px;
  color: light-dark(#50515b, #b8bfcc);
}
.back-link:hover { background: light-dark(#ededf0, #262932); color: light-dark(#111, #e8e9ee); }
</style>
