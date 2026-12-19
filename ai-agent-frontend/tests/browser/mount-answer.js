import { createApp } from 'vue'
import DocumentAnnotationAnswer from '../../src/components/DocumentAnnotationAnswer.vue'

export function mountAnswer(host, text) {
  const answer = document.createElement('div')
  host.append(answer)
  createApp(DocumentAnnotationAnswer, { text, quotes: ['不透明'] }).mount(answer)
}
