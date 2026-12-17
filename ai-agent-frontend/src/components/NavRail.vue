<template>
  <nav class="rail" aria-label="StudyHarness" @scroll="hideTip" @click="hideTip">
    <Teleport to="body">
      <div v-if="tip" id="rail-tip" role="tooltip" class="rail-tip" :style="tip.style">
        <strong>{{ tip.label }}</strong>
        <span>{{ tip.detail }}</span>
      </div>
    </Teleport>
    <RouterLink
      v-for="item in items"
      :key="item.to"
      :to="item.to"
      :class="['rail-item', { active: isActive(item.to), friends: item.to === '/friends' }]"
      v-bind="tipAttrs(item.label, item.detail)"
    >
      <!-- 图标用内联 SVG：不引入图标库，避免多一个依赖 -->
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"
           stroke-linecap="round" stroke-linejoin="round" v-html="item.path" />
      <span v-if="item.to === '/friends'">友链</span>
    </RouterLink>

    <button class="rail-item" v-bind="tipAttrs(themeLabel, '更改界面配色')" @click="toggleTheme">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round">
        <g v-if="dark"><circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5"/></g>
        <path v-else d="M21 13a9 9 0 1 1-10-10 8 8 0 0 0 10 10Z"/>
      </svg>
    </button>
    <RouterLink to="/settings" class="rail-item settings" active-class="active" v-bind="tipAttrs('设置', '管理账号与 AI 配置')">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round">
        <path d="M9.5 2h5l.6 2.6 1.9 1.1 2.6-.7 2.4 4.2-2 1.9v2l2 1.8-2.4 4.1-2.6-.7-1.9 1.1-.6 2.6h-5l-.6-2.6L7 18.3l-2.6.7L2 14.9 4 13v-2L2 9.2 4.4 5l2.6.7 1.9-1.1Z"/>
        <circle cx="12" cy="12" r="3.5"/>
      </svg>
      <span>设置</span>
    </RouterLink>
    <div class="rail-foot">
      <button class="logout" type="button" @click="error = ''; dialog.showModal()" v-bind="tipAttrs('退出登录', '退出当前账号')">
        <svg viewBox="0 0 24 24" width="18" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
          <path d="M10 4H4v16h6M9 12h12m-5-5 5 5-5 5"/>
        </svg>
        退出登录
      </button>
      <dialog ref="dialog" aria-labelledby="logout-title" @cancel="busy && $event.preventDefault()">
        <h2 id="logout-title">退出登录？</h2>
        <p>当前账号 · {{ currentUsername }}</p>
        <p v-if="error" role="alert">{{ error }}</p>
        <div class="actions">
          <button autofocus :disabled="busy" @click="dialog.close()">取消</button>
          <button :disabled="busy" @click="signOut">{{ busy ? '退出中…' : '确认退出' }}</button>
        </div>
      </dialog>
    </div>
  </nav>
</template>

<script setup>
import { computed, onUnmounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { logout } from '../api/auth.js'
import { currentUsername, clearAuth } from '../stores/auth.js'

import { dark, toggleTheme } from '../stores/theme.js'
const themeLabel = computed(() => dark.value ? '切换到浅色模式' : '切换到深色模式')
const route = useRoute()
const router = useRouter()
const dialog = ref(null)
const busy = ref(false)
const error = ref('')

const tip = ref(null)
let tipTimer
function hideTip() {
  clearTimeout(tipTimer)
  tip.value = null
  window.removeEventListener('keydown', dismissTip)
  window.removeEventListener('resize', hideTip)
}
function dismissTip(event) {
  if (event.key === 'Escape') hideTip()
}
onUnmounted(hideTip)

function tipAttrs(label, detail) {
  function show(event) {
    const el = event.currentTarget
    if (event.pointerType === 'touch' || (event.type === 'focus' && !el.matches(':focus-visible'))) return
    hideTip()
    window.addEventListener('keydown', dismissTip)
    window.addEventListener('resize', hideTip)
    tipTimer = setTimeout(() => {
      const rect = el.getBoundingClientRect()
      const left = el.closest('.rail').getBoundingClientRect().right + 8
      const top = Math.max(42, Math.min(window.innerHeight - 42, rect.top + rect.height / 2))
      tip.value = { label, detail, style: { left: left + 'px', top: top + 'px' } }
    }, event.type === 'focus' ? 0 : 90)
  }
  return {
    'aria-label': label,
    'aria-describedby': tip.value?.label === label ? 'rail-tip' : undefined,
    onPointerenter: show, onPointerleave: hideTip, onFocus: show, onBlur: hideTip
  }
}

async function signOut() {
  busy.value = true
  try {
    await logout()
  } catch (e) {
    if (e.response?.status !== 401) {
      error.value = '未能退出登录，请检查网络后重试。'
      return
    }
  } finally {
    busy.value = false
  }
  dialog.value?.close()
  clearAuth()
  await router.replace('/login')
}

// path 里只放 <path> 片段，由 v-html 塞进 24×24 的 svg 画布
const items = [
  {
    to: '/guide',
    label: '对话', detail: '向 AI 提问，继续之前的对话',
    path: '<path d="M21 11.5a8.4 8.4 0 0 1-9 8.4 9.6 9.6 0 0 1-3.3-.6L3 21l1.7-4.7A8.4 8.4 0 0 1 12 3.1a8.4 8.4 0 0 1 9 8.4z"/>'
  },
  {
    to: '/materials',
    label: '资料库', detail: '导入资料，阅读和批注课件',
    path: '<path d="M4 5.5A2.5 2.5 0 0 1 6.5 3H19v18H6.5A2.5 2.5 0 0 1 4 18.5z"/><path d="M8 7h7M8 11h7M8 15h4"/>'
  },
  {
    // 笔记：折角纸 + 两条文字，与「资料库」那本带书脊的书区分开
    to: '/notes',
    label: '笔记', detail: '整理、编辑和回顾笔记',
    path: '<path d="M6 3h8.2L19 7.8V21H6z"/><path d="M14 3v5h5"/><path d="M9 13h6M9 17h4"/>'
  },
  {
    to: '/todo',
    label: '待办', detail: '查看待复习、补讲和未测资料',
    path: '<path d="M9 5h9M9 12h9M9 19h9"/><path d="M4 5l1.4 1.4L7.5 4.5M4 12l1.4 1.4L7.5 10.5M4 19l1.4 1.4L7.5 17.5"/>'
  },
  {
    to: '/progress',
    label: '进度', detail: '查看掌握情况与作答记录',
    path: '<path d="M4 19V9M10 19V5M16 19v-6M22 19H2"/>'
  },
  {
    to: '/friends',
    label: '友链', detail: '浏览推荐网站',
    path: '<path d="M10 13a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-2 2M14 11a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l2-2"/>'
  }
]

// 前缀匹配：/quiz/:id 与 /guide/:id 都能点亮对应入口
const isActive = (to) => route.path === to || route.path.startsWith(to + '/')

</script>

<style scoped>
.rail {
  flex: none;
  width: 64px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  padding: 16px 0 14px;
  border-right: 1px solid rgb(var(--ui-edge) / 0.06);
  background: var(--ui-bg);
}

.rail { min-height: 0; overflow-y: auto; overscroll-behavior: contain; }
.rail-item { flex: none; }
.rail-item.friends { margin-top: auto; height: 50px; gap: 2px; align-content: center; font-size: 11px; color: light-dark(#27272a, #e8e9ee); }
.rail-foot { display: grid; justify-items: center; gap: 12px; }
.logout { display: grid; justify-items: center; gap: 4px; padding: 8px 0; color: var(--ui-ink-soft); font-size: 11px; }
.logout:hover, [role="alert"] { color: light-dark(#b42318, #ff9589); }
dialog { width: min(340px, 90vw); padding: 22px; border: 0; border-radius: 16px; }
dialog::backdrop { background: #1115; }
h2 { margin: 0; font-size: 18px; }
p { font-size: 14px; overflow-wrap: anywhere; }
.actions { display: flex; justify-content: end; gap: 8px; }
.actions button { border: 1px solid light-dark(#ddd, #404550); border-radius: 20px; padding: 8px 16px; }
.actions button:last-child { background: light-dark(#171717, #e8e9ee); color: var(--ui-surface); }
.rail-item {
  position: relative;
  width: 40px;
  height: 40px;
  display: grid;
  place-items: center;
  border-radius: 10px;
  color: light-dark(#7b7b88, #b8bfcc);
  transition: background 0.16s ease, color 0.16s ease;
}
.rail-item.settings { width: 52px; height: 52px; gap: 4px; align-content: center; font-size: 11px; color: var(--ink-soft); }
.rail-item svg {
  width: 19px;
  height: 19px;
}
.rail-tip {
  position: fixed;
  z-index: 10000;
  transform: translateY(-50%);
  pointer-events: none;
  display: grid;
  gap: 3px;
  width: max-content;
  max-width: calc(100vw - 88px);
  padding: 10px 14px;
  background: light-dark(#222735, #f5f6fc);
  color: light-dark(#fff, #191d29);
  border-radius: 11px;
  box-shadow: 0 6px 20px #11182a30, 0 2px 5px #11182a12;
  line-height: 1.5;
}
.rail-tip::before {
  content: '';
  position: absolute;
  left: -4px;
  top: calc(50% - 4px);
  width: 8px;
  height: 8px;
  transform: rotate(45deg);
  background: inherit;
}
.rail-tip strong { font-size: 14px; font-weight: 650; }
.rail-tip span { font-size: 12px; opacity: .82; }
.rail-item:hover, .rail-item:focus-visible {
  background: var(--ui-hover);
  color: var(--ui-ink);
}
.rail-item.active {
  background: var(--ui-selected);
  color: var(--ui-ink);
}



@media (max-width: 820px) {
  .rail {
    width: 54px;
  }
}
</style>
