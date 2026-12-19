<template>
  <section :class="['chat-room', `theme-${theme}`]">
    <NoteDialog ref="noteDialog" @changed="item => item.noteSaved = true" />
    <!-- 顶部：会话信息 -->
    <header class="chat-header">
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
            {{ s }}
          </button>
        </div>
      </div>

      <template v-else>
        <div v-for="(m, index) in messages" :data-message="m.id" :key="m.id" :class="['msg-row', m.role]">
          <div v-if="m.role === 'ai'" class="avatar sm"><BrandMark /></div>
          <div class="col">
            <span class="name">{{ m.role === 'user' ? userName : aiName }} · {{ m.time }}</span>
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

            <div :class="['bubble', m.role]">
              <template v-if="m.role === 'ai' && m.content">
                <template v-for="(seg, idx) in renderedSegments(m)" :key="idx">
                  <StudyWidget v-if="seg.type === 'widget'" :key="seg.text" :widget="seg.widget" :loading="seg.pending && streaming && index === messages.length-1" />
                  <div v-else-if="seg.type === 'step'" class="step-seg">
                    <span class="step-badge">Step {{ seg.num }}</span>
                    <span class="step-text">{{ seg.text }}</span>
                  </div>
                  <div v-else class="text-seg md" v-html="seg.html"></div>
                </template>
              </template>
              <template v-else-if="m.content">{{ m.content }}</template>
              <span v-else-if="streaming && m.role === 'ai'" class="caret"></span>
            </div>

            <div v-if="m.role === 'ai' && m.messageId && theme === 'guide'" class="answer-actions">
              <button @click="copyAnswer(m)">{{ copied === m ? '已复制' : '复制' }}</button>
              <button v-if="messages[index - 1]?.role === 'user'" :disabled="streaming"
                title="在当前会话中重新发送原问题，保留原回复" @click="send(messages[index - 1].content, m.type)">重新生成</button>
              <RouterLink v-if="m.noteSaved" :to="{ name: 'note-detail', params: { messageId: m.messageId } }">✓ 已保存</RouterLink>
              <button v-else @click="noteDialog.open('保存到笔记库', m)">
                <svg width="15" height="15" viewBox="0 0 24 24" stroke="currentColor" fill="none" stroke-width="1.8"><path d="M5 3h14v18l-7-5-7 5z"/></svg>
                保存到笔记库
              </button>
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
          <div v-if="m.role === 'user'" class="avatar sm user-av">{{ userAvatar }}</div>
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
          :placeholder="placeholder"
          :disabled="streaming"
          @keydown="onKeydown"
          @input="autoResize"
        ></textarea>
        <div class="actions">
          <!-- 父组件往输入框右侧塞图标按钮（GuideChatView 放检索 / 工具 / 做成题） -->
          <slot name="composer-extra" />
          <button v-if="streaming" type="button" class="stop" @click="stop">■ 停止</button>
          <button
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
import { answerBlocks } from '../utils/widgets.js'

import { inject } from 'vue'
import { routeLocationKey } from 'vue-router'
const searchRoute = inject(routeLocationKey, null)
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { streamChat } from '../api/chatStream.js'
import { renderMarkdown } from '../utils/markdown.js'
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
  if (e.key === 'Enter' && !e.shiftKey) {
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

// 流式更新只重算正文变化的消息。会话切换后，旧消息和渲染结果可以一起回收。
const segmentCache = new WeakMap()
function renderedSegments(message) {
  const { content } = message
  const cached = segmentCache.get(message)
  if (cached?.content === content) return cached.segments

  const segments = answerBlocks(content).flatMap(b => b.type === 'text' ? parseAiContent(b.text) : [b])
  for (const segment of segments) {
    if (segment.type === 'text') segment.html = renderMarkdown(segment.text)
  }
  segmentCache.set(message, { content, segments })
  return segments
}

/**
 * 解析 AI 气泡内容：把 "Step N: ..." 拆成独立步骤段，
 * 其余文本（最终回答）作为普通段落，便于视觉上明显区分。
 * 纯文本回答（无 Step 标记）会被当作一个普通段落。
 */
function parseAiContent(content) {
  if (!content) return []
  const lines = content.split('\n')
  const segs = []
  let cur = null
  for (const line of lines) {
    const m = line.match(/^Step\s+(\d+):\s?(.*)$/)
    if (m) {
      cur = { type: 'step', num: m[1], text: m[2] }
      segs.push(cur)
    } else {
      if (cur && cur.type === 'step') {
        cur.text += `\n${line}`
      } else {
        if (!cur || cur.type !== 'text') {
          cur = { type: 'text', text: '' }
          segs.push(cur)
        }
        cur.text += cur.text ? `\n${line}` : line
      }
    }
  }
  return segs
}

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
  row.animate([{background:'var(--ui-selected)'},{background:'transparent'}],{duration:1800})
  return true
}
watch([()=>searchRoute?.query.message,listEl],revealMessage,{flush:'post'})
// 内容变化时自动滚动到底部
watch(
  () => messages.value.map((m) => `${m.content}·${(m.tools || []).length}·${(m.sources || []).length}`).join(''),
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
/* 设计令牌与资料页一致：深色底 + 青色强调，排版节奏参考苹果官网（发丝线分隔、层级靠字号） */
.chat-room {
  height: 100%;
  display: flex;
  flex-direction: column;
  /* 浅色聊天界面：白底、AI 回答平铺、用户消息浅灰气泡（参考 ChatGPT 网页版） */
  --bg: var(--ui-surface);
  --surface: var(--ui-surface);
  --text: var(--ui-ink);
  --muted: var(--ui-ink-dim);
  --ink-soft: var(--ui-ink-soft);
  --accent: var(--ui-accent);
  --panel: var(--ui-surface);
  --ai-bubble: transparent;
  --user-bubble: var(--ui-surface-soft);
  --border: rgb(var(--ui-edge) / 0.08);
  --ease: cubic-bezier(0.22, 1, 0.36, 1);
  background: var(--bg);
  color: var(--text);
}

/* ===== 问题引导解决助手：浅色中性 + DeepSeek 蓝强调 ===== */
.theme-guide {
  --text: var(--ui-ink);
  --muted: var(--ui-ink-dim);
  --accent: var(--ui-accent);
  --panel: var(--ui-surface);
  --ai-bubble: transparent;
  --user-bubble: var(--ui-surface-soft);
  --border: rgb(var(--ui-edge) / 0.08);
  background: var(--ui-surface);
}

/* ===== 超级智能体：同一套浅色令牌（该主题当前没有路由使用） ===== */
.theme-manus {
  --text: var(--ui-ink);
  --muted: var(--ui-ink-dim);
  --accent: var(--ui-accent);
  --panel: var(--ui-surface);
  --ai-bubble: transparent;
  --user-bubble: var(--ui-surface-soft);
  --border: rgb(var(--ui-edge) / 0.08);
  background: var(--ui-surface);
}

/* ===== 顶栏：56px、无渐变、只留一条极浅分割线 ===== */
.chat-header {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
  padding: 10px 16px;
  min-height: 56px;
  background: var(--ui-surface);
  border-bottom: 1px solid var(--border);
}

.h-left {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}


.avatar {
  flex: none;
  width: 28px;
  height: 28px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  font-size: 10px;
  font-weight: 700;
  letter-spacing: 0.3px;
  color: var(--ui-surface);
  background: var(--ui-ink);
}
.avatar.sm {
  width: 26px;
  height: 26px;
  font-size: 9.5px;
}
.avatar.user-av {
  background: var(--ui-selected);
  color: var(--ink-soft);
}

/* 标题占剩余宽度并允许收缩，窄屏才不会把右侧按钮挤出边界 */
.title-box {
  flex: 1 1 auto;
  min-width: 0;
}
.title-box h1 {
  margin: 0;
  font-size: 14.5px;
  font-weight: 600;
  letter-spacing: -0.01em;
  color: var(--text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.theme-manus .title-box h1 {
  letter-spacing: 0;
}

.status {
  margin: 2px 0 0;
  font-size: 11.5px;
  color: var(--muted);
  display: flex;
  align-items: center;
  gap: 6px;
}
.dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--muted);
}
.dot.on {
  background: light-dark(#10a37f, #6dd7b5);
  box-shadow: 0 0 0 0 rgba(16, 163, 127, 0.4);
  animation: pulse 1.2s infinite;
}
@keyframes pulse {
  0% { box-shadow: 0 0 0 0 rgba(16, 163, 127, 0.35); }
  70% { box-shadow: 0 0 0 6px rgba(16, 163, 127, 0); }
  100% { box-shadow: 0 0 0 0 rgba(16, 163, 127, 0); }
}

.h-right {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.room-id {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 1px;
  padding: 4px 10px;
  border-radius: 8px;
  border: 1px solid var(--border);
}
.rid-label {
  font-size: 9px;
  letter-spacing: 1.4px;
  color: var(--muted);
}
.rid-value {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11px;
  color: var(--ink-soft);
}

/* ===== 消息区：768px 居中单列 ===== */
.messages {
  flex: 1;
  overflow-y: auto;
  padding: 28px 20px 8px;
  scroll-behavior: smooth;
}
.messages::-webkit-scrollbar {
  width: 8px;
}
.messages::-webkit-scrollbar-thumb {
  background: rgb(var(--ui-edge) / 0.12);
  border-radius: 4px;
}

.empty {
  min-height: 100%;
  max-width: 768px;
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  text-align: center;
  gap: 8px;
  animation: rise 0.4s ease both;
}
@keyframes rise {
  from { opacity: 0; transform: translateY(10px); }
  to { opacity: 1; transform: translateY(0); }
}
.empty-avatar {
  width: 52px;
  height: 52px;
  border-radius: 14px;
  display: grid;
  place-items: center;
  font-size: 13px;
  font-weight: 700;
  letter-spacing: 0.3px;
  color: var(--ui-surface);
  background: var(--ui-ink);
  margin-bottom: 8px;
}
.empty h2 {
  margin: 0;
  font-size: 24px;
  font-weight: 400;
  letter-spacing: -0.02em;
  color: var(--text);
}
.empty p {
  margin: 0 0 12px;
  color: var(--ink-soft);
  font-size: 14px;
  line-height: 1.7;
}

.suggestions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  justify-content: center;
  max-width: 620px;
}
.suggestions button {
  padding: 9px 14px;
  font-size: 13px;
  color: var(--ink-soft);
  border-radius: var(--radius-pill);
  border: 1px solid rgb(var(--ui-edge) / 0.16);
  background: var(--ui-surface);
  transition: background 0.16s ease, border-color 0.16s ease, color 0.16s ease;
}
.suggestions button:hover {
  background: var(--user-bubble);
  border-color: rgb(var(--ui-edge) / 0.22);
  color: var(--text);
}

/* 消息行 */
.msg-row {
  display: flex;
  gap: 12px;
  max-width: 768px;
  margin: 0 auto 24px;
  animation: msgIn 0.24s ease both;
}
@keyframes msgIn {
  from { opacity: 0; transform: translateY(6px); }
  to { opacity: 1; transform: translateY(0); }
}
.msg-row.user {
  flex-direction: row-reverse;
}
.col {
  display: flex;
  flex-direction: column;
  max-width: min(84%, 672px);
  min-width: 0;
}
.msg-row.user .col {
  align-items: flex-end;
}
.name {
  margin: 0 2px 4px;
  font-size: 11px;
  color: var(--muted);
}

.bubble {
  font-size: 15.5px;
  line-height: 1.78;
  white-space: pre-wrap;
  word-break: break-word;
}
/* AI 回答不套气泡，直接平铺成正文（ChatGPT 的做法） */
.bubble.ai {
  padding: 0;
  background: transparent;
  color: var(--text);
}
/* 用户消息：浅灰气泡、右侧、大圆角、不加粗 */
.bubble.user {
  padding: 10px 15px;
  border-radius: 20px;
  background: var(--user-bubble);
  color: var(--text);
  font-weight: 400;
}

/* AI 回答内的步骤段 / 最终文本段 */
.step-seg {
  display: flex;
  gap: 8px;
  padding: 8px 10px;
  margin-bottom: 10px;
  border-radius: 10px;
  border-left: 2px solid rgb(var(--ui-edge) / 0.2);
  background: light-dark(#f7f7f8, #262932);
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
  color: var(--ui-surface);
  background: var(--ui-ink);
  border-radius: 5px;
  white-space: nowrap;
}
.step-text {
  flex: 1;
  white-space: pre-wrap;
  word-break: break-word;
  font-size: 13.5px;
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
/* 气泡内的 markdown：只做「读得舒服」的排版，不改主题色 */
.text-seg.md :deep(p) {
  margin: 0 0 10px;
}
.text-seg.md :deep(p:last-child),
.text-seg.md :deep(ul:last-child),
.text-seg.md :deep(ol:last-child),
.text-seg.md :deep(pre:last-child) {
  margin-bottom: 0;
}
.text-seg.md :deep(h1),
.text-seg.md :deep(h2),
.text-seg.md :deep(h3),
.text-seg.md :deep(h4) {
  margin: 16px 0 8px;
  font-weight: 700;
  line-height: 1.4;
  color: var(--text);
}
.text-seg.md :deep(h1) { font-size: 18px; }
.text-seg.md :deep(h2) { font-size: 16.5px; }
.text-seg.md :deep(h3) { font-size: 15px; }
.text-seg.md :deep(h4) { font-size: 14.5px; }
.text-seg.md :deep(h1:first-child),
.text-seg.md :deep(h2:first-child),
.text-seg.md :deep(h3:first-child) {
  margin-top: 2px;
}
.text-seg.md :deep(strong) {
  color: var(--text);
  font-weight: 700;
}
.text-seg.md :deep(em) {
  color: var(--muted);
}
.text-seg.md :deep(ul),
.text-seg.md :deep(ol) {
  margin: 0 0 10px;
  padding-left: 22px;
}
.text-seg.md :deep(li) {
  margin: 4px 0;
}
.text-seg.md :deep(li > p) {
  margin: 0;
}
/* 行内代码与代码块分开处理：行内不能有外框，代码块才需要横向滚动 */
.text-seg.md :deep(code) {
  padding: 1px 5px;
  border: 0;
  border-radius: 5px;
  background: rgb(var(--ui-edge) / 0.05);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 13px;
}
.text-seg.md :deep(pre) {
  margin: 0 0 10px;
  padding: 12px 14px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: light-dark(#f7f7f8, #262932);
  overflow-x: auto;
}
.text-seg.md :deep(pre code) {
  padding: 0;
  border: 0;
  border-radius: 0;
  background: none;
  font-size: 12.8px;
  line-height: 1.65;
}
.text-seg.md :deep(blockquote) {
  margin: 0 0 10px;
  padding: 2px 0 2px 12px;
  border-left: 2px solid var(--accent);
  color: var(--muted);
}
.text-seg.md :deep(table) {
  display: block;
  width: 100%;
  margin: 0 0 10px;
  overflow-x: auto;
  border-collapse: collapse;
  font-size: 13.5px;
}
.text-seg.md :deep(th),
.text-seg.md :deep(td) {
  padding: 7px 10px;
  border-bottom: 1px solid var(--border);
  text-align: left;
  white-space: nowrap;
}
.text-seg.md :deep(th) {
  color: var(--text);
  font-weight: 700;
}
.text-seg.md :deep(hr) {
  margin: 14px 0;
  border: 0;
  border-top: 1px solid var(--border);
}
.text-seg.md :deep(a) {
  color: var(--accent);
  text-decoration: underline;
  text-underline-offset: 2px;
}
.text-seg.md :deep(img) {
  max-width: 100%;
  border-radius: 8px;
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
  padding: 12px 20px 20px;
  background: var(--bg);
}
.composer-box {
  display: flex;
  align-items: flex-end;
  gap: 8px;
  width: 100%;
  max-width: 768px;
  margin: 0 auto;
  padding: 7px 8px 7px 18px;
  border-radius: 26px;
  background: var(--ui-surface);
  border: 1px solid rgb(var(--ui-edge) / 0.1);
  box-shadow: 0 2px 8px rgb(var(--ui-edge) / 0.04);
  transition: border-color 0.16s ease, box-shadow 0.16s ease;
}
.composer-box:focus-within {
  border-color: rgb(var(--ui-edge) / 0.22);
  box-shadow: 0 2px 12px rgb(var(--ui-edge) / 0.07);
}
.composer-box textarea {
  flex: 1;
  resize: none;
  border: none;
  outline: none;
  background: transparent;
  color: var(--text);
  font-size: 16px;
  line-height: 1.6;
  padding: 12px 0;
  max-height: 136px;
}
.composer-box textarea::placeholder {
  color: light-dark(#9b9ba8, #b8bfcc);
}
.actions {
  display: flex;
  gap: 6px;
  flex: none;
  align-items: center;
}
.send,
.stop {
  display: grid;
  place-items: center;
  border-radius: 999px;
  font-size: 12.5px;
  line-height: 1;
  transition: background 0.16s ease, opacity 0.16s ease;
}
/* 发送按钮：38px 圆形实心、只有图标（与 ChatGPT 一致） */
.send {
  width: 38px;
  height: 38px;
  flex: none;
  background: var(--ui-ink);
  color: var(--ui-surface);
}
.send svg {
  display: block;
}
.send:disabled {
  background: light-dark(#e5e5e8, #262932);
  color: light-dark(#a9a9b4, #b8bfcc);
  cursor: not-allowed;
}
.send:not(:disabled):hover {
  background: var(--ui-ink-hover);
}
.stop {
  height: 38px;
  padding: 0 14px;
  border: 1px solid rgb(var(--ui-edge) / 0.12);
  color: var(--ink-soft);
  background: var(--ui-surface);
}
.stop:hover {
  background: var(--user-bubble);
}
.tip {
  margin: 8px 4px 0;
  font-size: 11px;
  color: var(--muted);
  text-align: center;
}

/* ===== 移动端适配 ===== */
@media (max-width: 640px) {
  /* 标题和操作按钮一行放不下：让右侧操作换到第二行，标题保留完整宽度 */
  .chat-header {
    flex-wrap: wrap;
    gap: 10px;
    padding: 12px 14px;
  }
  .h-left {
    flex: 1 1 100%;
  }
  .h-right {
    width: 100%;
    justify-content: flex-end;
    flex-wrap: wrap;
    gap: 8px;
  }
  .title-box {
    min-width: 0;
  }
  .title-box h1 {
    font-size: 16px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .avatar {
    width: 34px;
    height: 34px;
  }
  .messages {
    padding: 18px 12px 8px;
  }
  .composer {
    padding: 10px 12px 14px;
  }
  /* 窄屏一行放不下「输入 + 3 个图标 + 发送」：图标行换到输入框下方，输入区保留整行宽度 */
  .composer-box {
    flex-direction: column;
    align-items: stretch;
    padding: 4px 8px 6px 16px;
    border-radius: 22px;
  }
  .actions {
    justify-content: flex-end;
    padding-bottom: 2px;
  }
  .col {
    max-width: 88%;
  }
  .room-id {
    display: none;
  }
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

.answer-actions { display: flex; flex-wrap: wrap; gap: 16px; margin-top: 10px; font-size: 13px; color: var(--ink-soft); }
.answer-actions button, .answer-actions a { display: flex; align-items: center; gap: 5px; font: inherit; color: inherit; text-decoration: none; }
.answer-actions :is(a,button):hover { color: var(--ink); }
@media (prefers-reduced-motion: reduce) {
  .tool-dot { animation: none; }

}
</style>
