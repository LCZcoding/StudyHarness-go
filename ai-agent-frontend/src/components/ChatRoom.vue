<template>
  <section :class="['chat-room', `theme-${theme}`]">
    <NoteDialog ref="noteDialog" @changed="item => item.noteSaved = true" />
    <!-- 顶部：会话信息 -->
    <header v-if="theme !== 'guide'" class="chat-header">
      <div class="h-left">
        <div class="avatar"><BrandMark /></div>
        <div class="title-box">
          <h1>{{ title }}</h1>
          <p class="status">
            <i :class="['dot', { on: streaming }]"></i>
            {{ streaming ? streamingText : idleText }}
          </p>
        </div>
      </div>
      <div v-if="theme !== 'guide' && chatId" class="h-right">
        <div class="room-id" :title="chatId">
          <span class="rid-label">CHAT ID</span>
          <span class="rid-value">{{ shortChatId }}</span>
        </div>
      </div>
    </header>

    <!-- 中部：聊天记录（用户在右，AI 在左） -->
    <div ref="listEl" class="messages">
      <!-- 空会话：欢迎语 + 建议提问 -->
      <div v-if="messages.length === 0" class="empty">
        <div class="empty-avatar"><BrandMark /></div>
        <h2>{{ greeting }}</h2>
        <p>{{ greetingSub }}</p>
        <div class="suggestions">
          <button v-for="s in suggestions" :key="s" type="button" @click="send(s)">
            <span>{{ s }}</span>
            <svg viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 16 15 5M5 5h10v10"/></svg>
          </button>
        </div>
      </div>

      <template v-else>
        <div v-for="(m, index) in messages" :data-message="m.id" :key="m.id" :class="['msg-row', m.role]">
          <div v-if="m.role === 'ai'" class="avatar sm"><BrandMark /></div>
          <div class="col">
            <div v-if="m.role === 'ai'" class="name">
              {{ aiName }}
              <small v-if="streaming && index === messages.length - 1" role="status">{{ streamingText }}</small>
              <time v-else>{{ m.time }}</time>
            </div>
            <!-- 工具调用：只在 AI 消息、且本轮真的调过工具时出现 -->
            <div v-if="m.role === 'ai' && m.tools?.length" class="trace-block">
              <div class="trace-title">工具调用 · {{ m.tools.length }}</div>
              <div
                v-for="t in m.tools"
                :key="t.id"
                :class="['tool-row', { done: t.phase === 'end' && t.ok !== false, bad: t.ok === false }]"
              >
                <span class="tool-dot"></span>
                <span class="tool-name">{{ t.name }}</span>
                <span v-if="t.phase === 'start'" class="tool-status">调用中…</span>
                <span v-else-if="t.ok" class="tool-status">完成 · {{ t.ms }}ms</span>
                <span v-else class="tool-status bad">失败</span>

                <details v-if="t.args || t.result" class="tool-detail">
                  <summary>详情</summary>
                  <!-- 参数/结果都是服务端截断过的纯文本，用 pre 保留 JSON 观感 -->
                  <pre v-if="t.args">参数：{{ t.args }}</pre>
                  <pre v-if="t.result">结果：{{ t.result }}</pre>
                </details>
              </div>
            </div>

            <div :class="['bubble', m.role]" :title="m.role === 'user' ? m.time : undefined">
              <template v-if="m.role === 'ai' && m.content && renderedSegments">
                <template v-for="(seg, idx) in renderedSegments(m)" :key="idx">
                  <StudyWidget v-if="seg.type === 'widget'" :key="seg.text" :widget="seg.widget" :loading="seg.pending && streaming && index === messages.length-1" />
                  <div v-else-if="seg.type === 'step'" class="step-seg">
                    <span class="step-badge">Step {{ seg.num }}</span>
                    <span class="step-text">{{ seg.text }}</span>
                  </div>
                  <div v-else class="text-seg md markdown-body" v-html="seg.html"></div>
                </template>
              </template>
              <span v-else-if="m.role === 'ai' && m.content" class="plain-answer">{{ m.content }}</span>
              <template v-else-if="m.content">{{ m.content }}</template>
              <span v-else-if="streaming && m.role === 'ai'" class="caret"></span>
            </div>

            <div v-if="m.role === 'ai' && m.messageId && theme === 'guide'" class="answer-actions">
              <button @click="copyAnswer(m)">
                <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="8" y="8" width="12" height="13" rx="2"/><path d="M15 5V3H5a2 2 0 0 0-2 2v10h2"/></svg>
                {{ copied === m ? '已复制' : '复制' }}
              </button>
              <button v-if="messages[index - 1]?.role === 'user'" :disabled="streaming"
                title="在当前会话中重新发送原问题，保留原回复" @click="send(messages[index - 1].content, m.type)">
                <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M20 10a8 8 0 0 0-14-4L3 9m0-5v5h5M4 14a8 8 0 0 0 14 4l3-3m0 5v-5h-5"/></svg>
                重新生成
              </button>
              <RouterLink v-if="m.noteSaved" :to="{ name: 'note-detail', params: { messageId: m.messageId } }">✓ 已保存</RouterLink>
              <button v-else @click="noteDialog.open('保存到笔记库', m)">
                <svg width="15" height="15" viewBox="0 0 24 24" stroke="currentColor" fill="none" stroke-width="1.8"><path d="M5 3h14v18l-7-5-7 5z"/></svg>
                保存到笔记库
              </button>
              <slot v-if="index === messages.length - 1 && !streaming" name="answer-extra" />
            </div>
            <!-- RAG 召回片段：只在 AI 消息、且本轮开了资料检索时出现 -->
            <div v-if="m.role === 'ai' && m.sources?.length" class="sources-block">
              <div class="sources-title">参考了 {{ m.sources.length }} 段资料</div>
              <ul>
                <li
                  v-for="(s, i) in m.sources"
                  :key="`${s.knowledgeItemId || 'x'}-${s.chunkSeq}-${i}`"
                >
                  <!-- 有 knowledgeItemId 就跳到章节阅读页；没有就退化成纯文本 -->
                  <RouterLink
                    v-if="s.knowledgeItemId"
                    class="src-title"
                    :to="{ name: 'section-read', params: { knowledgeItemId: s.knowledgeItemId } }"
                  >{{ i + 1 }}. {{ s.title || '未命名章节' }}</RouterLink>
                  <span v-else class="src-title">{{ i + 1 }}. {{ s.title || '未命名章节' }}</span>
                  <p class="src-snippet">{{ s.snippet }}</p>
                </li>
              </ul>
            </div>

            <!-- 流内错误：模型中断 / 本轮没存上 -->
            <p v-if="m.errorText" class="ai-error">{{ m.errorText }}</p>
          </div>
        </div>
      </template>
    </div>

    <!-- 底部：输入区 -->
    <footer class="composer">
      <div class="composer-box">
        <textarea
          ref="inputEl"
          v-model="input"
          rows="1"
          aria-label="输入问题"
          :placeholder="placeholder"
          :disabled="streaming"
          @keydown="onKeydown"
          @input="autoResize"
        ></textarea>
        <div class="actions">
          <!-- 资料检索、联网和笔记开关 -->
          <slot name="composer-extra" />
          <button v-if="streaming" type="button" class="stop" @click="stop">■ 停止</button>
          <button
            v-else
            type="button"
            class="send"
            :disabled="streaming || !input.trim()"
            aria-label="发送"
            @click="send()"
          >
            <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor"
                 stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="M12 19V5" />
              <path d="M5 12l7-7 7 7" />
            </svg>
          </button>
        </div>
      </div>
      <p class="tip">Enter 发送 · Shift + Enter 换行</p>
    </footer>
  </section>
</template>

<script setup>
import StudyWidget from './StudyWidget.vue'

import { inject } from 'vue'
import { routeLocationKey } from 'vue-router'
const searchRoute = inject(routeLocationKey, null)
import { computed, nextTick, onBeforeUnmount, onServerPrefetch, ref, shallowRef, watch } from 'vue'
import { streamChat } from '../api/chatStream.js'
import NoteDialog from './NoteDialog.vue'
import BrandMark from './BrandMark.vue'

const props = defineProps({
  // 主题：guide（浅色答疑）/ manus（科技深色，当前无路由使用，留给后续工具调用接入）
  theme: { type: String, default: 'guide' },
  title: { type: String, default: '' },
  aiName: { type: String, default: '小思' },
  userName: { type: String, default: '我' },
  userAvatar: { type: String, default: '我' },
  // 流式模式：token = 逐字追加（当前唯一入口 GuideChatView 走这条）；
  //          step = 按步骤换行追加（原 /manus 入口用，入口下线后暂无调用方）
  streamMode: { type: String, default: 'token' },
  // 聊天室 id（问题引导助手需要）

  chatId: { type: String, default: '' },
  // 可选：预置的历史消息，形如 [{ messageId, role: 'USER'|'ASSISTANT', content, createdAt }]
  // 不传 = 空会话（当前唯一入口 GuideChatView 会传）
  historyMessages: { type: Array, default: () => [] },
  // 可选：懒创建会话的钩子，返回 Promise<conversationId>。
  // 只在 chatId 为空（还没建会话）时用：
  // 用户在空白会话里发出第一条消息时，才真正去 POST /conversations。
  resolveChatId: { type: Function, default: null },
  placeholder: { type: String, default: '输入你想说的话…' },
  // 本轮是否检索本人资料 / 是否允许只读工具：由父组件持有的开关控制，这里只透传给接口
  useRag: { type: Boolean, default: false },
  useTools: { type: Boolean, default: false },
  // 本轮是否直接写成笔记：同样由父组件持有，这里在「发送那一刻」取值透传；
  // 发送后父组件会立刻把它复位成 false，所以必须在 send() 开头先存一份
  asNote: { type: Boolean, default: false },
  idleText: { type: String, default: '在线' },
  streamingText: { type: String, default: '正在输入…' },
  greeting: { type: String, default: '说说你卡在哪' },
  greetingSub: { type: String, default: '' },
  suggestions: { type: Array, default: () => [] }
})

// 一轮对话结束（正常完成 / 出错 / 被停止）时通知父组件，用于刷新侧栏列表
// sent：用户消息已经进入本轮，父组件据此把「生成笔记」开关复位（FR-01 只作用于当前这一条）
const emit = defineEmits(['done', 'sent'])

const listEl = ref(null)
const inputEl = ref(null)
const input = ref('')
const streaming = ref(false)
const messages = ref([])

let controller = null
let msgSeq = 0

const shortChatId = computed(() => props.chatId.replace(/-/g, '').slice(0, 12))

const noteDialog = ref(null)
const copied = ref(null)
async function copyAnswer(m) {
  try {
    await navigator.clipboard.writeText(m.content)
    copied.value = m
    setTimeout(() => { if (copied.value === m) copied.value = null }, 1800)
  } catch { window.alert('复制失败，请选中正文手动复制') }
}

function nowText() {
  return new Date().toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })
}

function addMessage(role, content = '', type = 'ANSWER') {
  const msg = {
    id: ++msgSeq,
    role,
    content,
    time: nowText(),
    type,
    messageId: null,
    noteSaved: false,
    // 这三个字段不落库：只活在本次会话的内存里，刷新即消失（本次刻意不做持久化）
    sources: [], // RAG 召回片段
    tools: [], // 工具调用记录，按 id 合并 start/end
    errorText: '' // 流内错误（SSE 已经发不出状态码）
  }
  messages.value.push(msg)
  return messages.value[messages.value.length - 1]
}

async function send(picked, retryType) {
  if (streaming.value) return
  const text = (picked !== undefined ? picked : input.value).trim()
  if (!text) return
  // 先存一份：父组件收到 sent 会立刻把开关复位，而请求还要等懒创建会话才发出去
  const wantNote = retryType ? retryType === 'NOTE' : props.asNote

  prepareRenderer()
  addMessage('user', text)
  if (!retryType) input.value = ''
  nextTick(autoResize)

  const aiMsg = addMessage('ai', '', wantNote ? 'NOTE' : 'ANSWER')
  streaming.value = true
  // 开关只作用于这一条消息：消息已入列就可以复位，下一轮默认回到引导式
  emit('sent')
  // 先清掉上一轮的请求（与具体内容无关）
  closeSource()

  // 只有真正的正文 delta 才会让它变 true。
  // 注意别用"收到任何事件"来判断：sources 往往比第一个字先到，用它会误判"已经吐过内容"。
  let hasDelta = false

  const appendText = (text) => {
    if (!text) return
    aiMsg.content += hasDelta && props.streamMode === 'step' ? `\n${text}` : text
    hasDelta = true
  }

  const onEvent = (name, payload) => {
    if (name === 'delta') {
      appendText(payload?.text || '')
      return
    }
    if (name === 'sources') {
      aiMsg.sources = payload?.sources || []
      return
    }
    if (name === 'tool') {
      upsertTool(aiMsg, payload)
      return
    }
    if (name === 'done') {
      aiMsg.messageId = payload?.messageId
      // 后端明确说"本轮已落库"，可以立刻收尾；随后流关闭还会再调一次 finish，靠幂等挡住
      finish()
      return
    }
    if (name === 'error') {
      aiMsg.errorText = payload?.message || '回答中断'
    }
  }

  const onDone = () => finish()

  const onError = (err) => {
    aiMsg.content = hasDelta
      ? `${aiMsg.content}\n（连接中断，以上为已接收内容）`
      : `（${err.message}）`
    finish()
  }

  // 懒创建：空白会话的第一条消息发出前，才去后端建会话拿 id
  let cid = props.chatId
  if (!cid && props.resolveChatId) {
    try {
      cid = await props.resolveChatId()
    } catch (err) {
      // 建会话失败（如 401）：把原因显示在 AI 气泡里，别静默
      // axios 的 err.message 是"Request failed with status code 400"这种技术文案，
      // 后端契约文案在 err.response.data.message 里 —— 优先用后者
      aiMsg.content = `（${err.response?.data?.message || err.message}）`
      finish()
      return
    }
    // 等待期间用户可能点了「停止」→ 已经 finish，别再发起流
    if (!streaming.value) return
  }
  // fetch 流的取消靠 AbortController，必须先造好、把 signal 交给 streamChat
  controller = new AbortController()
  streamChat({
    conversationId: cid,
    message: text,
    useRag: props.useRag,
    useTools: props.useTools,
    asNote: wantNote,
    signal: controller.signal,
    onEvent,
    onDone,
    onError
  })
}

/**
 * 工具事件是"两半"发过来的：start 只有参数，end 只有结果/耗时。
 * 按 id 合并成一行，前端就不会出现两条记录。
 */
function upsertTool(msg, trace) {
  const index = msg.tools.findIndex((t) => t.id === trace.id)
  if (index === -1) {
    msg.tools.push({ ...trace })
    return
  }
  // 别直接 {...旧, ...新}：end 帧的 args 是 null、start 帧的 ok/ms/result 是 null，
  // 覆盖上去会把 start 帧已有的参数抹掉。只合并非 null 的键。
  const merged = { ...msg.tools[index] }
  for (const [key, value] of Object.entries(trace)) {
    if (value !== null && value !== undefined) merged[key] = value
  }
  msg.tools[index] = merged
}

function stop() {
  closeSource()
  const last = messages.value[messages.value.length - 1]
  if (last && last.role === 'ai' && !last.content) {
    last.content = '（已停止生成）'
  }
  finish()
}

function finish() {
  // done 帧和流关闭会各触发一次，不挡住的话父组件会被通知两次去刷新侧栏
  if (!streaming.value) return
  streaming.value = false
  emit('done')
  nextTick(() => inputEl.value?.focus())
}

function closeSource() {
  if (controller) {
    controller.abort()
    controller = null
  }
}

function onKeydown(e) {
  if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
    e.preventDefault()
    send()
  }
}

function autoResize() {
  const el = inputEl.value
  if (!el) return
  el.style.height = 'auto'
  el.style.height = `${Math.min(el.scrollHeight, 120)}px`
}

// 新对话不下载 Markdown 和公式解析库。读历史或发送时与网络请求并行加载。
const renderedSegments = shallowRef(null)
let rendererReady
function prepareRenderer() {
  if (rendererReady) return rendererReady
  rendererReady = import('../utils/chatSegments.js')
    .then(module => {
      // 公式和表格可能改变历史消息的位置，排版完成后再次定位搜索命中项。
      lastRevealed = null
      renderedSegments.value = module.renderedSegments
    })
    .catch(() => {
      // 离线或版本切换时保留纯文本，下一次提问重试加载。
      rendererReady = null
    })
  return rendererReady
}
watch(() => props.chatId, id => { if (id) prepareRenderer() }, { immediate: true })
onServerPrefetch(prepareRenderer)

// 历史消息 → 界面消息：后端 role 是 USER/ASSISTANT，界面要 user/ai
function formatHistoryTime(iso) {
  return new Date(iso).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })
}

// 父组件换会话 → 整个 messages 换掉（不是追加）
// immediate: true 让「带着历史消息进来」在首次渲染前就位
watch(
  () => props.historyMessages,
  (list) => {
    // 切会话时若上一轮还在流式，先断开，避免残流写进已经换掉的界面
    if (streaming.value) {
      closeSource()
      finish()
    }
    const items = list || []
    // 让新的本地消息 id 从「历史里最大 messageId」往后排，避免与历史行的 :key 撞号
    msgSeq = items.reduce((max, m) => Math.max(max, Number(m.messageId) || 0), 0)
    // 历史消息没有工具/来源事件（本次不做事件落库），但字段必须存在，否则模板里到处判空
    messages.value = items.map((m) => ({
      id: m.messageId,
      role: m.role === 'USER' ? 'user' : 'ai',
      content: m.content,
      time: formatHistoryTime(m.createdAt),
      type: m.type,
      messageId: ['NOTE', 'ANSWER'].includes(m.type) ? m.messageId : null,
      noteSaved: m.noteSaved,
      sources: [],
      tools: [],
      errorText: ''
    }))
  },
  { immediate: true }
)

let lastRevealed
function revealMessage() {
  const id=Number(searchRoute?.query.message)
  const row=id && listEl.value?.querySelector('[data-message="'+id+'"]')
  if(!row || row===lastRevealed) return false
  lastRevealed=row
  row.scrollIntoView({block:'center'})
  if (!window.matchMedia('(prefers-reduced-motion: reduce)').matches) row.animate([{background:'var(--ui-selected)'},{background:'transparent'}],{duration:1800})
  return true
}
watch([()=>searchRoute?.query.message,listEl],revealMessage,{flush:'post'})
// 内容变化时自动滚动到底部
watch(
  () => {
    // 只有最后一条消息在流式更新，避免为每个分片重复拼接整段历史。
    const last = messages.value.at(-1)
    return [messages.value, messages.value.length, last?.content, last?.tools.length, last?.sources.length, streaming.value, renderedSegments.value]
  },
  async () => {
    await nextTick()
    const el = listEl.value
    if (!streaming.value && revealMessage()) return
    if (el) el.scrollTop = el.scrollHeight
  }
)

onBeforeUnmount(closeSource)
</script>

<style scoped>
.chat-room {
  height: 100%;
  display: flex;
  flex-direction: column;
  --text: var(--ui-ink);
  --muted: var(--ui-ink-dim);
  --border: var(--line);
  --reading-width: 860px;
  --gutter: clamp(24px, 4vw, 64px);
  background: var(--ui-bg);
  color: var(--text);
}
.chat-header, .h-left, .status { display: flex; align-items: center; gap: 10px; }
.chat-header { padding: 10px 16px; border-bottom: 1px solid var(--border); justify-content: space-between; }
.title-box h1 { margin: 0; font-size: 16px; }
.status, .room-id { color: var(--muted); font-size: 12px; margin: 0; }
.avatar, .empty-avatar {
  display: grid;
  place-items: center;
  flex: none;
  width: 36px;
  height: 36px;
  border-radius: 13px;
  background: var(--ui-tint);
  color: var(--accent);
}
.messages {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: clamp(20px, 4vh, 40px) var(--gutter) 0;
  scrollbar-width: thin;
}
.empty {
  min-height: 100%;
  max-width: 690px;
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  text-align: center;
  padding-block: 12px 28px;
  animation: rise .32s var(--ease);
}
@keyframes rise {
  from { opacity: 0; transform: translateY(8px); }
  to { opacity: 1; transform: none; }
}
.empty-avatar {
  width: 66px;
  height: 66px;
  border-radius: 22px;
  margin-bottom: 22px;
  color: var(--ink);
  background: var(--ui-tint);
}
.empty h2 {
  margin: 0;
  font-size: clamp(24px, 2.45vw, 34px);
  letter-spacing: -.035em;
  font-weight: 650;
  text-wrap: balance;
}
.empty p { margin: 12px 0 34px; color: var(--ink-soft); font-size: 15px; line-height: 1.7; }
.suggestions {
  display: grid;
  width: 100%;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.suggestions button {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  padding: 16px;
  text-align: left;
  font-size: 14px;
  line-height: 1.6;
  color: var(--ink-soft);
  border-radius: 14px;
  border: 1px solid var(--line);
  background: var(--ui-surface);
  transition: background .16s, color .16s;
}
.suggestions svg { color: var(--muted); flex: none; }
.suggestions button:hover { background: var(--ui-tint); color: var(--accent); }
.msg-row {
  position: relative;
  display: flex;
  gap: 14px;
  max-width: var(--reading-width);
  margin: 0 auto 23px;
}
.msg-row:last-child { animation: rise .22s var(--ease); }
.msg-row.user { justify-content: flex-end; }
.col { flex: 1; min-width: 0; }
.msg-row.user .col { flex: initial; max-width: 82%; }
.name {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 4px 0 8px;
  font-size: 16px;
  font-weight: 600;
}
.name time, .name small { color: var(--muted); font-size: 12px; font-weight: 400; }
.name time { opacity: 0; }
.msg-row:hover time, .msg-row:focus-within time { opacity: 1; }
.bubble {
  font-size: 16.5px;
  line-height: 1.8;
  overflow-wrap: anywhere;
  --md-gap: 12px;
  --md-heading-offset: 3px;
}
.plain-answer { white-space: pre-wrap; }
.bubble.ai :deep(blockquote) {
  border: 0;
  background: var(--ui-tint);
  color: var(--ink);
  padding: 14px 18px;
  border-radius: 12px;
}
.bubble.user {
  padding: 10px 18px;
  border-radius: 18px;
  background: var(--ui-selected);
  white-space: pre-wrap;
}
/* AI 回答内的步骤段 / 最终文本段 */
.step-seg {
  display: flex;
  gap: 8px;
  padding: 8px 10px;
  margin-bottom: 10px;
  border-radius: 10px;
  border-left: 2px solid var(--accent);
  background: var(--ui-tint);
}
.step-seg:last-child {
  margin-bottom: 0;
}
.step-badge {
  flex: none;
  align-self: flex-start;
  padding: 1px 7px;
  font-size: 10.5px;
  font-weight: 600;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  background: var(--ui-primary);
  color: white;
  border-radius: 5px;
  white-space: nowrap;
}
.step-text {
  flex: 1;
  white-space: pre-wrap;
  word-break: break-word;
  font-size: 15px;
  line-height: 1.7;
}
.text-seg {
  white-space: pre-wrap;
  word-break: break-word;
  margin-bottom: 10px;
}
/* markdown 渲染后是块级元素，不能再保留 pre-wrap，否则列表与代码块的换行会多出一层 */
.text-seg.md {
  white-space: normal;
  line-height: 1.78;
}
.text-seg:last-child {
  margin-bottom: 0;
}
/* 最终回答段（紧随步骤之后）视觉上突出 */
.step-seg + .text-seg,
.text-seg:first-child {
  margin-top: 4px;
}

.caret {
  display: inline-block;
  width: 8px;
  height: 17px;
  vertical-align: text-bottom;
  background: var(--accent);
  animation: blink 0.9s steps(1) infinite;
}
@keyframes blink {
  50% { opacity: 0; }
}

/* ===== 输入区：768px 居中、28px 圆角、52px 高的白色胶囊（参考 ChatGPT） ===== */

.composer {
  flex: none;
  padding: 10px var(--gutter) max(12px, env(safe-area-inset-bottom));
}
.composer-box {
  max-width: var(--reading-width);
  margin: 0 auto;
  background: var(--ui-surface);
  border: 1px solid rgb(var(--ui-edge) / .16);
  border-radius: 21px;
  box-shadow: 0 4px 20px #1936600c, 0 1px 4px #19366009;
  padding: 14px 14px 10px;
  transition: border-color .18s, box-shadow .18s;
}
.composer-box:focus-within {
  border-color: color-mix(in srgb, var(--accent) 55%, transparent);
  box-shadow: 0 0 0 3px #397bff12, 0 6px 20px #1936600a;
}
.composer-box textarea {
  display: block;
  width: 100%;
  resize: none;
  background: transparent;
  border: 0;
  outline: none;
  padding: 0 6px;
  max-height: min(24dvh, 120px);
  font-size: 16px;
  line-height: 1.6;
  color: var(--text);
}
.composer-box textarea::placeholder { color: var(--muted); }
.actions { display: flex; flex-wrap: wrap; gap: 4px; align-items: center; margin-top: 12px; }
.send, .stop {
  display: grid; place-items: center;
  flex: none;
  border-radius: 22px;
  height: 36px;
  margin-left: auto;
  color: white;
  background: var(--ui-primary);
}
.send { width: 36px; }
.send:disabled { opacity: .72; cursor: default; }
.send:enabled:hover { background: var(--ui-primary-hover); }
.stop { background: var(--ui-ink); color: var(--ui-surface); padding: 0 13px; }
.tip { margin: 8px 0 0; font-size: 11px; color: var(--muted); text-align: center; }
.answer-actions { display: flex; flex-wrap: wrap; gap: 3px 10px; align-items: center; margin: 12px 0 0 -4px; color: var(--ink-soft); }
.answer-actions :is(a,button) {
  display: flex; align-items: center; gap: 5px;
  min-height: 32px;
  border-radius: 7px;
  font-size: 13px;
  padding: 0 5px;
  color: inherit;
}
.answer-actions svg {
  width: 16px; height: 16px; fill: none;
  stroke: currentColor; stroke-width: 1.7; stroke-linecap: round; stroke-linejoin: round;
}
.answer-actions :is(a,button):hover { color: var(--ink); background: var(--ui-hover); }
@media (max-width: 680px) {
  .chat-room { --gutter: 14px; }
  .msg-row { margin-bottom: 20px; gap: 0; }
  .avatar.sm { position: absolute; top: 0; left: 0; width: 29px; height: 29px; border-radius: 10px; }
  .name { margin: 3px 0 12px 38px; font-size: 15px; }
  .bubble { font-size: 15px; }
  .composer-box { padding: 11px 8px 7px; border-radius: 17px; }
  .tip { display: none; }
  .actions { gap: 0; margin-top: 8px; }
  .suggestions { grid-template-columns: 1fr; gap: 8px; max-width: 400px; }
  .suggestions button { padding: 10px 12px; font-size: 13px; }
  .empty p { margin-bottom: 20px; font-size: 14px; }
  .empty-avatar { width: 50px; height: 50px; border-radius: 16px; margin-bottom: 14px; }
  .answer-actions { column-gap: 4px; }
  .answer-actions :is(a,button) { font-size: 12px; padding: 0 3px; }
}
@media (max-height: 800px) {
  .msg-row { margin-bottom: 16px; }
  .messages { padding-top: 18px; }
  .tip { display: none; }
}
@media (max-height: 600px) {
  .composer { padding-block: 6px; }
  .composer-box { padding-block: 8px; }
}
/* ===== 本轮可观测性：工具调用 ===== */
.trace-block {
  margin: 0 0 10px;
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: light-dark(#fafafa, #262932);
}

.trace-title {
  margin-bottom: 6px;
  font-size: 11.5px;
  color: var(--muted);
  letter-spacing: 0.2px;
}

.tool-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  padding: 5px 0;
  border-top: 1px dashed var(--border);
}
.tool-row:first-of-type {
  border-top: 0;
}

/* 小圆点承担状态：调用中闪烁、完成变绿、失败变红 */
.tool-dot {
  width: 6px;
  height: 6px;
  flex: none;
  border-radius: 50%;
  background: var(--accent);
  animation: toolBlink 1s ease-in-out infinite;
}
.tool-row.done .tool-dot {
  background: light-dark(#10a37f, #6dd7b5);
  animation: none;
}
.tool-row.bad .tool-dot {
  background: var(--ui-error);
  animation: none;
}
@keyframes toolBlink {
  50% { opacity: 0.25; }
}

.tool-name {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
  color: var(--text);
}
.tool-status {
  font-size: 11.5px;
  color: var(--muted);
}
.tool-status.bad {
  color: var(--ui-error);
}

.tool-detail {
  flex: 1 1 100%;
  margin: 0;
}
.tool-detail summary {
  cursor: pointer;
  font-size: 11.5px;
  color: var(--muted);
}
.tool-detail pre {
  margin: 4px 0 0;
  padding: 6px 8px;
  border-radius: 6px;
  background: var(--ui-surface);
  border: 1px solid var(--border);
  font-size: 11.5px;
  line-height: 1.6;
  color: var(--ink-soft);
  white-space: pre-wrap;
  word-break: break-all;
}

/* ===== 本轮可观测性：RAG 来源 ===== */
.sources-block {
  margin-top: 10px;
  padding-top: 8px;
  border-top: 1px solid var(--border);
}
.sources-title {
  font-size: 11.5px;
  color: var(--muted);
}
.sources-block ul {
  list-style: none;
  margin: 6px 0 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.src-title {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--accent);
  text-decoration: none;
}
a.src-title:hover {
  text-decoration: underline;
}
/* 片段最多两行：详细内容让用户点进章节看，聊天区不当阅读器 */
.src-snippet {
  margin: 2px 0 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--ink-soft);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.ai-error {
  margin: 6px 0 0;
  font-size: 12px;
  color: var(--ui-error);
}

@media (prefers-reduced-motion: reduce) {
  .empty, .msg-row:last-child, .caret, .tool-dot { animation: none; }
}
</style>
