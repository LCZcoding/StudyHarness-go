<template>
  <div class="document-answer" v-html="html"></div>
</template>

<script setup>
import { computed } from 'vue'
import { Marked } from 'marked'
import DOMPurify from 'dompurify'
import katex from 'katex'
import { splitAnswerByQuotes } from '../utils/annotationResolve.js'

const props = defineProps({
  text: { type: String, required: true },
  quotes: { type: Array, default: () => [] }
})
const markdown = new Marked({ gfm: true, breaks: true })
markdown.use({
  extensions: [{
    name: 'documentMath',
    level: 'inline',
    start(source) { return source.search(/\\[([]|\$/) },
    tokenizer(source) {
      const match = /^(?:\\\((.+?)\\\)|\\\[([\s\S]+?)\\\]|\$\$([\s\S]+?)\$\$|\$([^\s$][^$\n]*?)\$(?!\w))/.exec(source)
      if (!match) return
      return {
        type: 'documentMath',
        raw: match[0],
        formula: match[1] ?? match[2] ?? match[3] ?? match[4],
        display: Boolean(match[2] || match[3])
      }
    },
    renderer(token) {
      const math = katex.renderToString(token.formula, {
        output: 'mathml',
        displayMode: token.display,
        throwOnError: false,
        trust: false,
        maxExpand: 200,
        maxSize: 20
      })
      return token.display ? '<span class="math-block">' + math + '</span>' : math
    }
  }]
})

const html = computed(() => {
  const safe = DOMPurify.sanitize(markdown.parse(props.text), {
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
})
</script>

<style scoped>
.document-answer { white-space: normal; }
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
