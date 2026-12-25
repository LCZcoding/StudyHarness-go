<template>
  <header class="topbar">
    <div class="topbar-text">
      <div class="eyebrow">{{ eyebrow }}</div>
      <h1 class="title">{{ title }}<slot name="title-extra" /></h1>
      <p class="subtitle">{{ subtitle }}</p>
    </div>
    <div class="top-actions">
      <slot name="actions" />
    </div>
  </header>
</template>

<script setup>
// 四个页面的顶栏形状完全一致，抽成一个组件，改字号/间距只改这一处
defineProps({
  eyebrow: { type: String, required: true },
  title: { type: String, required: true },
  subtitle: { type: String, default: '' }
})
</script>

<style scoped>
.topbar {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
  padding: 14px max(32px, (100% - 976px) / 2) 22px;
  border-bottom: 1px solid rgb(var(--ui-edge) / 0.06);
  background: var(--ui-bg);
}
.topbar-text {
  min-width: 0;
}
.eyebrow {
  font-size: 11px;
  letter-spacing: 1.4px;
  color: var(--ui-accent);
  font-weight: 600;
}
.title {
  margin: 6px 0 0;
  font-size: 26px;
  font-weight: 600;
  letter-spacing: -0.2px;
  color: var(--ui-ink);
}
.subtitle {
  margin: 5px 0 0;
  font-size: 13.5px;
  color: var(--ui-ink-soft);
}
.top-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex: none;
}

@media (max-width: 820px) {
  .topbar {
    padding: 12px 18px 16px;
    flex-wrap: wrap;
    gap: 12px;
    align-items: flex-start;
  }
}
</style>
