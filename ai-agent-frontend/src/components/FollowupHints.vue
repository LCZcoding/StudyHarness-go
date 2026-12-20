<template>
  <div class="suggestions">
    <button v-for="hint in hints" :key="hint" type="button" @click="$emit('pick', hint)">{{ hint }}</button>
  </div>
</template>

<script setup>
defineEmits(['pick'])
const hints = ['展开解释', '核实这一步', '举个例子', '重新验算整题']
</script>

<style scoped>
.suggestions {display:flex; flex-wrap:wrap; gap:6px; margin:6px 0}
button {padding:3px 6px; border-radius:5px; color:var(--accent); background:var(--surface-soft); font-size:12px}
</style>
