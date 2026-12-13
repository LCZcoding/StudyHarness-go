// 检查单轮笔记开关、历史消息全文渲染和手动收藏入口。
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import { createSSRApp, h } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { createMemoryHistory, createRouter } from 'vue-router'
import { parse } from '@vue/compiler-sfc'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const files = {
  room: path.join(root, 'src/components/ChatRoom.vue'),
  view: path.join(root, 'src/views/GuideChatView.vue')
}
const sfc = Object.fromEntries(
  Object.entries(files).map(([key, file]) => {
    const source = readFileSync(file, 'utf-8')
    const d = parse(source, { filename: file }).descriptor
    return [key, { source, template: d.template.content, script: d.scriptSetup?.content || '' }]
  })
)

const room = sfc.room
const view = sfc.view

let passed = 0
function check(name, fn) {
  fn()
  passed += 1
  console.log(`  ok  ${name}`)
}

console.log('T021 · ChatRoom 接线（SFC 静态解析）')

check('asNote 是一个显式 prop，默认关', () => {
  assert.match(room.script, /asNote: \{ type: Boolean, default: false \}/)
})

check('开关在发送那一刻先存一份，早于懒创建会话的 await', () => {
  const sendAt = room.script.indexOf('async function send')
  const captureAt = room.script.indexOf('props.asNote', sendAt)
  const awaitAt = room.script.indexOf('await props.resolveChatId', sendAt)
  assert.ok(captureAt > sendAt, 'send() 里没有取 props.asNote')
  assert.ok(awaitAt > captureAt, '取值必须早于 await，否则父组件复位后读到的就是 false')
})

check('新建的 AI 消息按开关决定 type=NOTE', () => {
  assert.match(room.script, /addMessage\('ai', '', wantNote \? 'NOTE' : 'ANSWER'\)/)
})

check('消息入列即 emit(sent)，父组件据此复位开关', () => {
  const sendAt = room.script.indexOf('async function send')
  const sentAt = room.script.indexOf("emit('sent')", sendAt)
  const streamAt = room.script.indexOf('streamChat({', sendAt)
  assert.ok(sentAt > sendAt && sentAt < streamAt, 'emit(sent) 应在开流之前')
  assert.match(room.script, /defineEmits\(\['done', 'sent'\]\)/)
})

check('asNote 透传给 streamChat；useRag/useTools 仍在', () => {
  const call = room.script.slice(room.script.indexOf('streamChat({'))
  assert.match(call, /useRag: props\.useRag/)
  assert.match(call, /useTools: props\.useTools/)
  assert.match(call, /asNote: wantNote/)
})

check('仅完成的回复可保存，历史消息使用服务端的收藏状态', () => {
  assert.ok(room.script.includes('aiMsg.messageId = payload?.messageId'))
  assert.ok(room.script.includes('noteSaved: m.noteSaved'))
  assert.match(room.template, /保存到笔记库/)
  assert.match(room.template, /v-if="m.noteSaved"/)
})

check('第 4 个开关的 ref 与透传都在', () => {
  assert.match(view.script, /const asNote = ref\(false\)/)
  assert.match(view.template, /:as-note="asNote"/)
})

check('开关按钮有 aria 状态与两种悬停说明', () => {
  const at = view.template.indexOf('aria-label="生成笔记"')
  assert.ok(at > 0, '没有「生成笔记」按钮')
  const block = view.template.slice(at - 260, at + 260)
  assert.match(block, /:class="\{ on: asNote \}"/)
  assert.match(block, /:aria-pressed="asNote"/)
  assert.match(block, /生成笔记 · 已开启/)
  assert.match(block, /生成笔记 · 已关闭/)
})

check('开关排在「联网」之后、「做成题」之前（第 4 个）', () => {
  const labels = ['资料检索', '联网', '生成笔记', '把这轮做成题']
  const positions = labels.map((l) => view.template.indexOf(`aria-label="${l}"`))
  assert.ok(positions.every((p) => p > 0), `按钮缺失：${labels[positions.findIndex((p) => p < 0)]}`)
  assert.deepEqual([...positions].sort((a, b) => a - b), positions)
})

check('发送后复位：@sent 绑定在 ChatRoom 上，onSent 只关开关', () => {
  assert.match(view.template, /@sent="onSent"/)
  const fn = view.script.slice(view.script.indexOf('function onSent'))
  assert.match(fn.slice(0, 80), /asNote\.value = false/)
  // 复位只动这一个开关，别顺手把检索 / 联网也关掉
  assert.doesNotMatch(fn.slice(0, 80), /useRag|useTools/)
})

// ---------- Vite SSR：渲染笔记全文和收藏状态 ----------
const NOTE_MD = `# 笔记：线程池核心数怎么定

结论先说：核心数要看任务类型，**IO 密集按 2N 起**。

## 为什么需要

线程大部分时间在等 IO，多开线程能把等待重叠起来。
`

const vite = await createServer({
  root,
  server: { middlewareMode: true },
  appType: 'custom',
  logLevel: 'error'
})

try {
  const Room = (await vite.ssrLoadModule('/src/components/ChatRoom.vue')).default
  check('Vite SSR 能编译加载 ChatRoom（连带 noteCard / BrandMark 依赖链）', () => assert.ok(Room))

  // 用真的 vue-router（内存 history）而不是手写 stub：RouterLink 在 SSR 里要的
  // options / resolve / matched 一样不能少，stub 只会把注意力引到假问题上。
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'home', component: { render: () => null } },
      { path: '/guide/:conversationId', name: 'guide-conversation', component: { render: () => null } },
      { path: '/notes/:messageId', name: 'note-detail', component: { render: () => null } }
    ]
  })
  await router.push('/guide/c-1')
  await router.isReady()

  const history = [
    { messageId: 526, role: 'USER', type: 'QUESTION', content: '线程池核心数怎么定', createdAt: '2026-11-15T05:00:00Z' },
    { messageId: 527, role: 'ASSISTANT', type: 'NOTE', noteSaved: true, content: NOTE_MD, createdAt: '2026-11-15T05:00:30Z' },
    { messageId: 528, role: 'ASSISTANT', type: 'ANSWER', content: '你先说说任务类型，我们再定数量。', createdAt: '2026-11-15T05:01:00Z' }
  ]

  const app = createSSRApp({ render: () => h(Room, { chatId: 'c-1', historyMessages: history }) })
  app.use(router)
  const html = await renderToString(app)

  console.log('\nSSR · 历史里的一条 NOTE 消息')

  check('已保存笔记显示全文和详情链接，普通回答可以保存', () => {
    assert.match(html, /为什么需要/)
    assert.match(html, /href="\/notes\/527"/)
    assert.match(html, /已保存/)
    assert.match(html, /保存到笔记库/)
    assert.doesNotMatch(html, /href="\/notes\/528"/)
  })

  check('普通回答与用户消息照旧，不被卡片逻辑带跑', () => {
    assert.match(html, /你先说说任务类型，我们再定数量。/)
    assert.match(html, /class="bubble user"/)
    assert.match(html, /线程池核心数怎么定/)
  })

} finally {
  await vite.close()
}

console.log(`\nT021 自检 ${passed}/${passed} 断言通过。`)
