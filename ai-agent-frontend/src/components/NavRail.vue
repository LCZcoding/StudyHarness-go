<template>
  <nav class="rail" aria-label="Study Harness">
    <RouterLink
      v-for="item in items"
      :key="item.to"
      :to="item.to"
      :class="['rail-item', { active: isActive(item.to), friends: item.to === '/friends' }]"
      :title="item.label"
      :aria-label="item.label"
    >
      <!-- 图标用内联 SVG：不引入图标库，避免多一个依赖 -->
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"
           stroke-linecap="round" stroke-linejoin="round" v-html="item.path" />
      <span v-if="item.to === '/friends'">友链</span>
    </RouterLink>

    <div class="rail-foot">
      <button class="logout" type="button" @click="error = ''; dialog.showModal()" aria-label="退出登录">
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
      <span class="avatar" :title="currentUsername">{{ avatarText }}</span>
    </div>
  </nav>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { logout } from '../api/auth.js'
import { currentUsername, clearAuth } from '../stores/auth.js'

const route = useRoute()
const router = useRouter()
const dialog = ref(null)
const busy = ref(false)
const error = ref('')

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
    label: '对话',
    path: '<path d="M21 11.5a8.4 8.4 0 0 1-9 8.4 9.6 9.6 0 0 1-3.3-.6L3 21l1.7-4.7A8.4 8.4 0 0 1 12 3.1a8.4 8.4 0 0 1 9 8.4z"/>'
  },
  {
    to: '/materials',
    label: '资料库',
    path: '<path d="M4 5.5A2.5 2.5 0 0 1 6.5 3H19v18H6.5A2.5 2.5 0 0 1 4 18.5z"/><path d="M8 7h7M8 11h7M8 15h4"/>'
  },
  {
    // 笔记：折角纸 + 两条文字，与「资料库」那本带书脊的书区分开
    to: '/notes',
    label: '笔记',
    path: '<path d="M6 3h8.2L19 7.8V21H6z"/><path d="M14 3v5h5"/><path d="M9 13h6M9 17h4"/>'
  },
  {
    to: '/todo',
    label: '待办',
    path: '<path d="M9 5h9M9 12h9M9 19h9"/><path d="M4 5l1.4 1.4L7.5 4.5M4 12l1.4 1.4L7.5 10.5M4 19l1.4 1.4L7.5 17.5"/>'
  },
  {
    to: '/progress',
    label: '进度',
    path: '<path d="M4 19V9M10 19V5M16 19v-6M22 19H2"/>'
  },
  {
    to: '/settings',
    label: '设置',
    path: '<path d="M4 7h16M4 17h16M9 4v6m6 4v6"/>'
  },
  {
    to: '/friends',
    label: '友链',
    path: '<path d="M10 13a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-2 2M14 11a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l2-2"/>'
  }
]

// 前缀匹配：/quiz/:id 与 /guide/:id 都能点亮对应入口
const isActive = (to) => route.path === to || route.path.startsWith(to + '/')

const avatarText = computed(() => (currentUsername.value || '我').slice(0, 1))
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
  border-right: 1px solid rgba(0, 0, 0, 0.06);
  background: #fcfcfc;
}

.rail { overflow-y: auto; }
.rail-item { flex: none; }
.rail-item.friends { margin-top: auto; height: 50px; gap: 2px; align-content: center; font-size: 11px; color: #27272a; }
.rail-foot { display: grid; justify-items: center; gap: 12px; }
.logout { display: grid; justify-items: center; gap: 4px; padding: 8px 0; color: #565869; font-size: 11px; }
.logout:hover, [role="alert"] { color: #b42318; }
dialog { width: min(340px, 90vw); padding: 22px; border: 0; border-radius: 16px; }
dialog::backdrop { background: #1115; }
h2 { margin: 0; font-size: 18px; }
p { font-size: 14px; overflow-wrap: anywhere; }
.actions { display: flex; justify-content: end; gap: 8px; }
.actions button { border: 1px solid #ddd; border-radius: 20px; padding: 8px 16px; }
.actions button:last-child { background: #171717; color: white; }
.rail-item {
  position: relative;
  width: 40px;
  height: 40px;
  display: grid;
  place-items: center;
  border-radius: 10px;
  color: #7b7b88;
  transition: background 0.16s ease, color 0.16s ease;
}
.rail-item svg {
  width: 19px;
  height: 19px;
}
.rail-item:hover {
  background: #f0f0f2;
  color: #0d0d0d;
}
.rail-item.active {
  background: #ececef;
  color: #0d0d0d;
}

.avatar {
  width: 28px;
  height: 28px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  background: #ececef;
  color: #0d0d0d;
  font-size: 12px;
  font-weight: 600;
}

@media (max-width: 820px) {
  .rail {
    width: 54px;
  }
}
</style>
