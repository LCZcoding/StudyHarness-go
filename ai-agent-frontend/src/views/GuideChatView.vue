<template>
  <div class="guide-layout">
    <Teleport defer to="#conversation-title">
      <h1 class="topic" :title="conversationTitle">{{ conversationTitle }}</h1>
    </Teleport>
    <Teleport defer to="#conversation-new">
      <button type="button" class="new-btn" @click="newConversation">
        <svg viewBox="0 0 20 20" width="18" height="18" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" aria-hidden="true"><path d="M10 3v14M3 10h14"/></svg>
        新对话
      </button>
    </Teleport>
    <Teleport defer to="#conversation-history">
      <section class="history" aria-label="历史对话">
        <p v-if="listLoading" class="side-state">加载中…</p>
        <p v-else-if="listError" class="side-state error">{{ listError }}</p>
        <p v-else-if="!conversations.length" class="side-state">对话记录会保存在这里</p>
        <div v-for="[label, items] in groups" :key="label">
          <h2>{{ label }}</h2>
          <button v-for="c in items" :key="c.conversationId" type="button"
            :class="['side-item', { active: c.conversationId === chatId }]"
            :aria-current="c.conversationId === chatId ? 'page' : undefined"
            :title="[c.title, c.updatedAt && formatTime(c.updatedAt)].filter(Boolean).join(' · ')"
            @click="openConversation(c.conversationId)">{{ c.title || '（暂无内容）' }}</button>
        </div>
      </section>
    </Teleport>

    <ChatRoom
      class="room"
      theme="guide"
      title="授人以渔"
      ai-name="小思"
      user-name="我"
      user-avatar="我"
      stream-mode="token"
      :chat-id="chatId"
      :use-rag="useRag"
      :use-tools="useTools"
      :as-note="asNote"
      :history-messages="historyMessages"
      :resolve-chat-id="ensureChatId"
      placeholder="说出你卡住的地方…"
      idle-text="在听，说说你卡在哪"
      streaming-text="正在想下一步给你什么提示…"
      greeting="授人以鱼，不如授人以渔"
      greeting-sub="从你没弄懂的问题开始，一步步学会它。"
      :suggestions="suggestions"
      @done="onRoundDone"
      @sent="onSent"
    >
      <template #composer-extra>
        <RouterLink v-if="aiSettings?.requiresKey && !aiSettings.configured" :to="{ name: 'settings', query: { tab: 'key' } }" class="key-link">
          配置 Key
        </RouterLink>
        <!-- 本轮开关：关 = 纯模型回答；开 = 检索本人资料 / 允许联网搜索与抓取。
             查时间不受开关控制，任何一轮都可用。收进输入框右侧、只留图标，说明靠悬停浮出 -->
        <button
          v-if="aiSettings?.vectorEnabled"
          type="button"
          class="tool-btn"
          :class="{ on: useRag }"
          :aria-pressed="useRag"
          aria-label="资料检索"
          :data-tip="useRag ? '资料检索 · 已开启，按你上传的资料回答' : '资料检索 · 已关闭，只用模型自身知识'"
          @click="useRag = !useRag"
        >
          <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor"
               stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M12 7v14" />
            <path d="M3 18a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1h5a4 4 0 0 1 4 4 4 4 0 0 1 4-4h5a1 1 0 0 1 1 1v13a1 1 0 0 1-1 1h-6a3 3 0 0 0-3 3 3 3 0 0 0-3-3z" />
          </svg><span>资料检索</span>
        </button>
        <button
          type="button"
          class="tool-btn"
          :class="{ on: useTools }"
          :aria-pressed="useTools"
          aria-label="联网"
          :data-tip="useTools ? '联网 · 已开启，可搜索与抓取网页；查时间始终可用' : '联网 · 已关闭，不访问外部网页；查时间始终可用'"
          @click="useTools = !useTools"
        >
          <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor"
               stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <circle cx="12" cy="12" r="9" /><ellipse cx="12" cy="12" rx="4" ry="9"/><path d="M3 12h18"/>
          </svg><span>联网</span>
        </button>
        <!-- 笔记开关：只管下一条消息。开着时这一轮直接写成一篇笔记（不检索、不联网），
             发出去就自动复位，免得后面每条都变成笔记 -->
        <button
          type="button"
          class="tool-btn"
          :class="{ on: asNote }"
          :aria-pressed="asNote"
          aria-label="生成笔记"
          :data-tip="asNote ? '生成笔记 · 已开启，这一轮直接写成一篇笔记（不检索资料、不联网）' : '生成笔记 · 已关闭，这一轮按引导式回答'"
          @click="asNote = !asNote"
        >
          <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor"
               stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M13.5 3.5H7A1.5 1.5 0 0 0 5.5 5v14A1.5 1.5 0 0 0 7 20.5h10a1.5 1.5 0 0 0 1.5-1.5V8.5z" />
            <path d="M13.5 3.5v5h5" />
            <path d="M9 13h6" />
            <path d="M9 16.5h4" />
          </svg><span>生成笔记</span>
        </button>
      </template>
      <template #answer-extra>
        <!-- 对话只答疑、不进待办；点这里把整轮对话沉淀成一份资料，再按资料出题 -->
        <button
          type="button"
          class="make-quiz"
          :disabled="makeBusy || !chatId"
          aria-label="把这轮做成题"
          title="把这轮对话做成 3 道题"
          @click="makeQuiz"
        >
          <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor"
               stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <rect x="8" y="3" width="8" height="3.5" rx="1.5" />
            <path d="M16 5.5h1.5A1.5 1.5 0 0 1 19 7v12.5a1.5 1.5 0 0 1-1.5 1.5h-11A1.5 1.5 0 0 1 5 19.5V7a1.5 1.5 0 0 1 1.5-1.5H8" />
            <path d="M9 13l2 2 3.5-3.5" />
          </svg><span>做成题</span>
        </button>
      </template>
    </ChatRoom>

    <p v-if="makeError" class="make-error">{{ makeError }}</p>

    <!-- 整理 + 出题约 5 秒（建资料 1 次 + 出题 1 次模型调用），给一个明确的进行中态 -->
    <div v-if="makeBusy" class="make-mask">
      <div class="make-card">
        <div class="make-spinner"></div>
        <p>正在把这段对话整理成题…</p>
        <span>保存为资料 → 出 3 道题，约 5 秒</span>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import ChatRoom from '../components/ChatRoom.vue'
import { getAISettings } from '../api/aiSettings.js'
import { createConversation, listConversations, listMessages } from '../api/conversation.js'
import { createItem, listDocuments } from '../api/knowledge.js'
import { generate as generateQuiz } from '../api/quiz.js'
import { messageOf, redirectOn401 } from '../utils/apiError.js'

const route = useRoute()
const router = useRouter()

// 当前会话 id。空字符串 = 还没有会话（空白新对话，等第一条消息发出时才创建）
const chatId = ref('')
// 本轮检索 / 工具开关：默认都关，由用户显式打开，服务端不做「猜」的智能判断
const useRag = ref(false)
const aiSettings = ref(null)
const useTools = ref(false)
// 生成笔记开关：与上面两个不同，它只作用于「下一条消息」，发送后立即复位（spec FR-01）
const asNote = ref(false)
// 当前会话的历史消息（喂给 ChatRoom 渲染）
const historyMessages = ref([])
// 左侧栏的会话列表
const conversations = ref([])
const listLoading = ref(true)
const listError = ref('')
const conversationTitle = computed(() =>
  conversations.value.find(c => c.conversationId === chatId.value)?.title ||
  historyMessages.value.find(m => m.role === 'USER')?.content?.slice(0, 50) ||
  (chatId.value ? '对话' : '新对话')
)

const groups = computed(() => {
  const today = new Date()
  today.setHours(0, 0, 0, 0)
  const yesterday = new Date(today)
  yesterday.setDate(today.getDate() - 1)
  const buckets = { 今天: [], 昨天: [], 更早: [] }
  for (const c of conversations.value) {
    const date = new Date(c.updatedAt)
    const label = date >= today ? '今天' : date >= yesterday ? '昨天' : '更早'
    buckets[label].push(c)
  }
  return Object.entries(buckets).filter(([, items]) => items.length)
})

// 401 统一处理：会话相关接口都要登录，被踢回登录页
// 带上 redirect：否则服务端 session 过期时，用户登录完会掉回首页，得自己再点一次进来
function toLoginIfUnauthorized(e) {
  return redirectOn401(e, router, route)
}

async function loadConversations() {
  try {
    const data = await listConversations()
    conversations.value = data.conversations
  } catch (e) {
    if (toLoginIfUnauthorized(e)) return
    listError.value = e.response?.data?.message || '加载失败，请稍后重试'
  } finally {
    // 成功、失败都要关掉「加载中…」；写进 try 的话，请求失败会永远卡在加载态
    listLoading.value = false
  }
}

async function loadMessages(id) {
  try {
    const data = await listMessages(id)
    if (chatId.value === id) historyMessages.value = data.messages
  } catch (e) {
    if (toLoginIfUnauthorized(e) || chatId.value !== id) return
    historyMessages.value = []
  }
}

// 侧栏点某一条 → 换会话（先把历史清空，避免旧消息闪一下）
async function openConversation(id) {
  if (id === chatId.value) return
  chatId.value = id
  historyMessages.value = []
  await loadMessages(id)
  if (chatId.value !== id) return
  // 把会话 id 写进地址栏，刷新后还留在同一会话
  router.replace({ name: 'guide-conversation', params: { conversationId: id } })
}

// 「+ 新对话」：不建会话，只切到空白态；等第一条消息发出时才真正创建
function newConversation() {
  chatId.value = ''
  historyMessages.value = []
  router.replace({ name: 'guide' })
}

// 懒创建钩子（ChatRoom 在 post-stream 且 chatId 为空时调用）
// 返回 Promise<conversationId>，并把新 id 同步进地址栏与本地 state
async function ensureChatId() {
  if (chatId.value) return chatId.value
  try {
    const data = await createConversation('FREE_CHAT')
    chatId.value = data.conversationId
    await loadConversations()
    router.replace({ name: 'guide-conversation', params: { conversationId: chatId.value } })
    return chatId.value
  } catch (e) {
    // 401 说明登录已失效：转去登录页，并把原因回给 ChatRoom 显示在气泡里
    if (toLoginIfUnauthorized(e)) throw new Error('登录已失效，请重新登录')
    throw e
  }
}

// 一轮对话结束 → 刷新侧栏（新会话出现 / 标题更新 / 排序更新）
function onRoundDone() {
  loadConversations()
}

// 消息已发出 → 笔记开关复位。放在「发送时」而不是「本轮结束时」：
// 生成一篇笔记要几十秒，其间用户不该看到一个还亮着、但已经不生效的开关。
function onSent() {
  asNote.value = false
}

/* ---------- 把这轮对话做成题 ---------- */
const makeBusy = ref(false)
const makeError = ref('')
let errorTimer = 0

// 错误提示只挂 6 秒：出题失败后用户往往接着聊天，常驻的报错会一直挡在右上角
function showMakeError(text) {
  makeError.value = text
  clearTimeout(errorTimer)
  errorTimer = setTimeout(() => {
    makeError.value = ''
  }, 6000)
}

function clearMakeError() {
  clearTimeout(errorTimer)
  makeError.value = ''
}

// 聊天本身不进待办（待办三条来源都必须先有 t_question）。
// 这里把整轮对话存成一份资料，再按资料出题，对话才真正进入「未测 → 判分 → 复习」闭环。
async function makeQuiz() {
  if (!chatId.value || makeBusy.value) return
  makeBusy.value = true
  clearMakeError()
  try {
    const data = await listMessages(chatId.value)
    const msgs = data.messages || []
    if (!msgs.length) {
      showMakeError('这段对话还没有内容，先聊一轮再试')
      return
    }
    // 标题沿用后端派生规则的口径：取首条 USER 消息前 50 字
    const firstUser = msgs.find((m) => m.role === 'USER')
    const title = (firstUser?.content || '对话整理').slice(0, 50)
    let content = msgs
      .map((m) => (m.role === 'USER' ? '我：' : '助手：') + m.content)
      .join('\n\n')
    // 后端正文上限 20000 字：超长时保留最近的部分，结论通常在后半段
    if (content.length > 20000) content = content.slice(-20000)

    // 一轮对话只对应一份资料：标题相同就复用已有那份。
    // 一是避免重复点击撞后端「同名文档」校验，二是让出题保持幂等（同一资料 = 同一轮题）。
    const docs = await listDocuments()
    const existing = docs.find((d) => d.docTitle === title)
    const sections = existing
      ? existing.sections
      : (await createItem(title, content)).sections
    // 建资料返回的是 { docTitle, sections }，出题单位是章节而不是文档。
    // 对话里若出现 `##` 小标题会被切成多章，取正文最长的一章，保证题目覆盖内容主体。
    if (!sections || !sections.length) {
      showMakeError('这段对话没能整理成可出题的资料')
      return
    }
    const target = sections.reduce((a, b) => (b.chars > a.chars ? b : a))
    const quiz = await generateQuiz(target.knowledgeItemId)
    router.push({ name: 'quiz', params: { conversationId: quiz.conversationId } })
  } catch (e) {
    if (toLoginIfUnauthorized(e)) return
    showMakeError(messageOf(e, '整理失败，请稍后重试'))
  } finally {
    makeBusy.value = false
  }
}

// 浏览器前进/后退切到另一个 /guide/:id 时，组件不会重新挂载，靠监听路由参数换会话
watch(
  () => route.params.conversationId,
  (id) => {
    if (id && id !== chatId.value) {
      chatId.value = id
      historyMessages.value = []
      // 换会话就收起上一条会话留下的出题报错，避免串到新会话里
      clearMakeError()
      loadMessages(id)
    }
  }
)

onBeforeUnmount(() => {
  // 组件卸载时清掉待触发的定时器，避免回调改已销毁组件的状态
  clearTimeout(errorTimer)
})

onMounted(async () => {
  getAISettings().then((data) => { aiSettings.value = data }).catch(() => {})
  const idFromRoute = route.params.conversationId
  // 1）URL 带会话 id（含刷新）：直接开它
  if (idFromRoute) {
    chatId.value = idFromRoute
    await Promise.all([loadConversations(), loadMessages(idFromRoute)])
    return
  }
  // 2）URL 不带 id：默认打开「最近一条会话」；一条都没有则停在空白态（懒创建）
  await loadConversations()
  const latest = conversations.value[0]
  if (latest && !chatId.value) {
    chatId.value = latest.conversationId
    await loadMessages(latest.conversationId)
    if (chatId.value !== latest.conversationId) return
    router.replace({ name: 'guide-conversation', params: { conversationId: latest.conversationId } })
  }
})

// 后端给的是带偏移的 ISO-8601（如 2026-10-19T14:44:58.518468Z）：
// new Date() 按这个偏移定位到绝对时刻，再按浏览器本地时区显示
function formatTime(iso) {
  return new Date(iso).toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit'
  })
}

const suggestions = [
  '导数的几何意义是什么？',
  '英语长难句应该怎么分析？',
  '还有一周考试，怎么安排复习？',
  '上课听懂了，为什么自己做题就不会了？'
]
</script>

<style scoped>
.guide-layout { height: 100%; }
.topic { font: inherit; margin: 0; text-overflow: ellipsis; overflow: hidden; }
.new-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  width: 100%;
  height: 41px;
  margin: 2px 0 18px;
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 11px;
  font-size: 15px;
  font-weight: 500;
  box-shadow: 0 2px 4px #1d355908;
}
.new-btn:hover { color: var(--accent); border-color: var(--accent); }
.history { margin-top: 18px; border-top: 1px solid var(--line); }
.history h2, .side-state { margin: 16px 12px 6px; color: var(--ink-dim); font-size: 12.5px; font-weight: 500; }
.side-state.error { color: var(--ui-error); }
.side-item {
  display: block;
  width: 100%;
  height: 36px;
  margin: 2px 0;
  padding-inline: 12px;
  border-radius: 9px;
  text-align: left;
  font-size: 14px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  color: var(--ink-soft);
}
.side-item:hover { background: var(--ui-hover); color: var(--ink); }
.side-item.active { background: var(--ui-selected); color: var(--ink); font-weight: 500; }
.key-link {
  color: var(--accent); font-size: 13px; white-space: nowrap;
  padding: 6px; border-radius: 8px;
}
.key-link:hover { background: var(--ui-tint); }
.tool-btn, .make-quiz {
  display: inline-flex; align-items: center; gap: 6px;
  color: var(--ink-soft);
  font-size: 13px; white-space: nowrap;
  border-radius: 8px;
  padding: 0 10px;
  height: 34px;
}
.tool-btn { position: relative; }
.make-quiz { padding: 0 4px; min-height: 32px; }
.tool-btn:hover, .make-quiz:hover { background: var(--ui-hover); color: var(--ink); }
.tool-btn.on { color: var(--accent); background: var(--ui-selected); }
.tool-btn::after {
  content: attr(data-tip);
  position: absolute;
  left: 0;
  bottom: calc(100% + 8px);
  width: max-content;
  max-width: min(225px, 54vw);
  padding: 7px 10px;
  border-radius: 8px;
  background: var(--ui-ink);
  color: var(--ui-surface);
  font-size: 12px;
  line-height: 1.6;
  white-space: normal;
  visibility: hidden;
  pointer-events: none;
}
.tool-btn:hover::after, .tool-btn:focus-visible::after { visibility: visible; }
@media (max-width: 540px) {
  .tool-btn { padding: 0 7px; min-width: 32px; }
  .tool-btn span { display: none; }
  .tool-btn::after { left: -32px; }
  .tool-btn:first-child::after { left: 0; }
  .make-quiz { font-size: 12px; }
}
@media (max-height: 690px) {
  .new-btn { margin-bottom: 10px; height: 36px; }
  .history { margin-top: 10px; }
}

.make-error {
  position: fixed;
  top: 74px;
  right: 24px;
  z-index: 30;
  max-width: 360px;
  margin: 0;
  padding: 11px 15px;
  border-radius: 12px;
  border: 1px solid rgb(var(--ui-edge) / 0.1);
  background: var(--ui-surface);
  color: var(--ui-danger);
  font-size: 12.5px;
  box-shadow: 0 8px 24px rgb(var(--ui-edge) / 0.08);
}

.make-mask {
  position: fixed;
  inset: 0;
  z-index: 40;
  display: grid;
  place-items: center;
  padding: 20px;
  background: rgba(0, 0, 0, 0.35);
  backdrop-filter: blur(2px);
}
.make-card {
  width: 320px;
  padding: 26px;
  border-radius: 18px;
  border: 1px solid rgb(var(--ui-edge) / 0.08);
  background: var(--ui-surface);
  box-shadow: 0 20px 48px rgb(var(--ui-edge) / 0.14);
  text-align: center;
}
.make-card p {
  margin: 0;
  font-size: 13.5px;
  color: var(--ink);
}
.make-card span {
  display: block;
  margin-top: 8px;
  font-size: 11.5px;
  color: var(--ink-dim);
}
.make-spinner {
  width: 24px;
  height: 24px;
  margin: 0 auto 16px;
  border-radius: 50%;
  border: 2px solid rgb(var(--ui-edge) / 0.1);
  border-top-color: var(--ui-ink);
  animation: make-spin 0.9s linear infinite;
}
@keyframes make-spin {
  to { transform: rotate(360deg); }
}

@media (prefers-reduced-motion: reduce) {
  .make-spinner { animation: none; }
}
</style>
