<template>
  <section class="study-widget" @mouseup.stop @pointerup.stop @keyup.stop>
    <template v-if="widget">
      <header>{{ widget.title }}</header>
      <template v-if="widget.type === 'quiz'">
        <strong>{{ p.question }}</strong>
        <button v-for="(option,i) in p.options" :key="i" class="option"
          type="button" :aria-pressed="choice === i" @click="choice=i; checked=false">
          {{ 'ABCDEF'[i] }} · {{ option }}
        </button>
        <button type="button" :disabled="choice === null" @click="checked=true">提交答案</button>
        <p v-if="checked" role="status">{{ choice === p.answer ? '回答正确' : '再想想，正确答案是 ' + 'ABCDEF'[p.answer] }}。{{ p.explanation }}</p>
      </template>
      <button v-else-if="widget.type === 'flashcard'" class="flip" type="button" @click="flipped=!flipped">
        {{ flipped ? p.back : p.front }}
        <small>{{ flipped ? '返回正面' : '翻看答案' }}</small>
      </button>
      <WidgetPlot v-else :widget="widget" />
    </template>
    <span v-else role="status">{{ loading ? '正在生成交互组件…' : '组件配置不完整或暂不支持，请重新生成。' }}</span>
  </section>
</template>

<script setup>
import { computed, ref } from 'vue'
import WidgetPlot from './WidgetPlot.vue'
const props = defineProps({ widget: Object, loading: Boolean })
const p = computed(() => props.widget?.props)
const choice = ref(null), checked = ref(false), flipped = ref(false)
</script>

<style scoped>
.study-widget {
  --accent: light-dark(#106c60,#71dfc4);
  color-scheme: inherit;
  border: 1px solid color-mix(in srgb,var(--accent) 28%,transparent);
  background: color-mix(in srgb,var(--accent) 5%,transparent);
  border-radius: 14px; padding: 12px; margin: 10px 0; min-width: 0;
  white-space: normal; overflow-wrap: anywhere; font-size:14px; line-height:1.55;
}
header { font-weight:700; color:var(--accent); margin-bottom:8px }
.study-widget :deep(button) {
  font:inherit; color:inherit; background:transparent; padding:5px 10px; cursor:pointer;
  border-radius:8px; border:1px solid color-mix(in srgb,currentColor 28%,transparent);
}
.study-widget :deep(button:disabled) { opacity:.5; cursor:default }
.study-widget :deep(button:hover), .study-widget button[aria-pressed=true] {
  background:color-mix(in srgb,var(--accent) 12%,transparent); border-color:var(--accent)
}
.option,.flip { display:block; width:100%; margin:6px 0; text-align:left; white-space:pre-wrap }
.study-widget .flip { text-align:center; min-height:110px; padding:18px }
small { display:block; color:var(--accent); margin-top:10px }
</style>
