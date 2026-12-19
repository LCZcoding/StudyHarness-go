<script setup>
defineProps({name:String,count:Number,incomplete:Boolean,grip:Boolean,unit:{type:String,default:'份'}})
</script>
<template>
  <span class="folder-row">
    <span class="folder-name">
      <span v-if="grip" class="library-grip" title="拖动调整文件夹顺序" aria-hidden="true"></span>
      <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true"><path d="M2 5h8l2 3h10v12H2z"/></svg>
      {{ name }}
      <small v-if="incomplete">{{ count ? '已加载 ' + count + ' 份' : '数量待确认' }}</small>
      <small v-else>{{ count }} {{ unit }}</small>
    </span>
    <slot/>
  </span>
</template>
<style scoped>
svg { vertical-align: -4px; margin: 0 6px; }
small { color: var(--ink-soft); margin-left: 8px; font-weight: 400; }
.folder-row { display: inline-flex; align-items: center; vertical-align: middle; width: calc(100% - 22px); flex-wrap: wrap; gap: 10px 16px; }
.folder-name { line-height: 32px; min-width: 0; overflow-wrap: anywhere; }
@media (max-width: 700px) {
  .folder-row { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 7px; width: calc(100% - 16px); }
}
</style>
