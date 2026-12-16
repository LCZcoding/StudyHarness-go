import assert from 'node:assert/strict'
import { askKey } from '../src/utils/askKey.js'
import { answerMarkdown } from '../src/utils/markdown.js'
let sent = 0
for (const opts of [{isComposing:true},{keyCode:229},{shiftKey:true},{repeat:true},{}]) {
  askKey({key:'Enter',preventDefault(){},...opts},()=>sent++)
}
assert.equal(sent,1)
for (const eq of [String.raw`\begin{aligned}x&=1\\y&=2\end{aligned}`,String.raw`\begin{pmatrix}1&2\\3&4\end{pmatrix}`,String.raw`\sum_{i=1}^m (f(x_i)-y_i)^2`]){
  const html=answerMarkdown.parse(['公式如下','$$','f(x)','=',' '+eq,'$$'].join('\n'))
  assert.match(html,/<math /)
  assert.doesNotMatch(html,/katex-error|<h1>/)
}
assert.match(answerMarkdown.parse('标题\n==='),/<h1>/)
assert.match(answerMarkdown.parse('```\n$$x$$\n```'),/<code>\$\$x\$\$/)
