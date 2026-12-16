<template>
  <nav class="project-links" aria-label="项目与反馈">
    <a href="https://github.com/LCZcoding/StudyHarness-go" target="_blank" rel="noopener noreferrer">
      GitHub <svg viewBox="0 0 16 16"><path d="M4 12 12 4M5 4h7v7"/></svg>
    </a>
    <button type="button" aria-label="意见反馈" title="意见反馈" @click="status = ''; box.showModal()">
      <svg viewBox="0 0 20 20"><rect x="2" y="4" width="16" height="12" rx="2"/><path d="m3 6 7 5 7-5"/></svg><span>意见反馈</span>
    </button>
    <dialog ref="box" aria-label="意见反馈">
      <strong>意见反馈</strong>
      <p>欢迎发送问题描述、复现步骤或产品建议。</p>
      <a :href="'mailto:' + email">{{ email }}</a>
      <footer><button @click="box.close()">关闭</button><button @click="copy">{{ status || '复制邮箱' }}</button></footer>
    </dialog>
  </nav>
</template>
<script setup>
import { ref } from 'vue'
const email = '3602875868@qq.com'
const box = ref()
const status = ref('')
async function copy() {
  try { await navigator.clipboard.writeText(email); status.value = '已复制' }
  catch { status.value = '请手动复制' }
}
</script>
<style scoped>
.project-links, a, button, footer { display: flex; align-items: center; gap: 5px; font-size: 13px; font-weight: 500; white-space: nowrap; }
.project-links {
  --ink: var(--ui-ink);
  --surface: var(--ui-surface);
  --accent: var(--ui-accent);
  --line: rgb(var(--ui-edge) / .12);
  gap: 14px;
  color: var(--ink);
}
.project-links > :is(a, button) { min-height: 36px; }
@media (max-width: 960px) {
  .top-links { gap: 6px; }
  .top-links > a svg, .top-links > button span { display: none; }
  .top-links > button { width: 36px; justify-content: center; }
  .top-links > button svg { width: 18px; height: 18px; }
}
svg { width: 16px; height: 16px; fill: none; stroke: currentColor; stroke-width: 1.6; }
button { color: inherit; padding: 0; }
a:hover, button:hover, dialog a { color: var(--accent); }
dialog { background: var(--surface); color: var(--ink); border-radius: 16px; border: 1px solid var(--line); padding: 24px; white-space: normal; }
dialog::backdrop { background: #10122066; }
dialog strong { font-size: 18px; }
dialog a { font-size: 16px; }
footer { margin-top: 24px; justify-content: end; gap: 18px; }
footer button:last-child { background: var(--ink); color: var(--surface); border-radius: 24px; padding: 9px 16px; }
</style>
