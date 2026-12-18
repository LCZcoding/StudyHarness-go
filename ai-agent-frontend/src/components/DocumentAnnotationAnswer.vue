<template>
  <div class="document-answer">
    <template v-for="(block,i) in blocks" :key="i">
      <StudyWidget v-if="block.type === 'widget'" :key="block.text" :widget="block.widget" />
      <div v-else v-html="block.html"></div>
    </template>
  </div>
</template>

<script setup>
import StudyWidget from './StudyWidget.vue'
import { answerBlocks } from '../utils/widgets.js'

import { computed } from 'vue'
import { answerMarkdown as markdown } from '../utils/markdown.js'
import DOMPurify from 'dompurify'
import { splitAnswerByQuotes } from '../utils/annotationResolve.js'

const props = defineProps({
  text: { type: String, required: true },
  quotes: { type: Array, default: () => [] }
})
const blocks = computed(() => answerBlocks(props.text).map(block =>
  block.type === 'widget' ? block : { ...block, html: render(block.text) }))
function render(text) {
  const safe = DOMPurify.sanitize(markdown.parse(text), {
    USE_PROFILES: { html: true, mathMl: true },
    FORBID_TAGS: ['img', 'audio', 'video', 'form', 'input', 'button'],
    FORBID_ATTR: ['style']
  })
  if (!props.quotes.length) return safe

  // Highlight rendered text nodes only, so quotes never modify attributes or MathML structure.
  const container = document.createElement('div')
  container.innerHTML = safe
  const walker = document.createTreeWalker(container, NodeFilter.SHOW_TEXT)
  const nodes = []
  while (walker.nextNode()) nodes.push(walker.currentNode)
  for (const node of nodes) {
    if (node.parentElement.closest('math')) continue
    const segments = splitAnswerByQuotes(node.data, props.quotes)
    if (!segments.some(segment => segment.hit)) continue
    node.replaceWith(...segments.map(segment => {
      if (!segment.hit) return document.createTextNode(segment.text)
      const mark = document.createElement('mark')
      mark.className = 'quote-hit'
      mark.textContent = segment.text
      return mark
    }))
  }
  return container.innerHTML
}
</script>

<style scoped>
.document-answer { white-space: normal; }
.document-answer :deep(.math-incomplete) { margin: .5em 0; overflow-wrap: anywhere; }
.document-answer :deep(.math-incomplete small) { display: block; color: var(--ui-ink-soft); }
.document-answer :deep(p) { margin: 0 0 0.65em; }
.document-answer :deep(p:last-child) { margin-bottom: 0; }
.document-answer :deep(.quote-hit) { background: light-dark(#f4d693, #624b29); color: inherit; }
.document-answer :deep(ol), .document-answer :deep(ul) { margin: 0.5em 0; padding-left: 1.4em; }
.document-answer :deep(pre), .document-answer :deep(.math-block) {
  display: block;
  max-width: 100%;
  overflow-x: auto;
  margin: 0.45em 0;
}
</style>
