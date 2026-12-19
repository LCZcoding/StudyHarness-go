import { createRouter, createWebHistory } from 'vue-router'
import AppShell from '../components/AppShell.vue'
import { isAuthenticated, restoreAuth } from '../stores/auth.js'
import { recordPageView } from '../api/site.js'

const routes = [
  {
    path: '/',
    name: 'home',
    redirect: '/guide'
  },
  {
    path: '/login',
    name: 'login',
    component: () => import('../views/LoginView.vue')
  },
  {
    path: '/friends',
    name: 'friends',
    component: () => import('../views/FriendsView.vue')
  },
  {
    // 登录后的页面统一套一层「左侧 68px 图标栏 + 右侧页面」，
    path: '/',
    component: AppShell,
    children: [
      {
        path: 'guide',
        name: 'guide',
        // 不带会话 id：进入后默认打开「最近一条会话」，没有会话则停在空白态（懒创建）
        component: () => import('../views/GuideChatView.vue'),
        meta: { requiresAuth: true }
      },
      {
        path: 'guide/:conversationId',
        name: 'guide-conversation',
        // 带会话 id：直接打开该会话，刷新后仍留在同一会话
        component: () => import('../views/GuideChatView.vue'),
        meta: { requiresAuth: true }
      },
      {
        // 笔记列表页：仅展示手动收藏和升级保留的笔记。
        // 静态段必须排在 notes/:messageId 之前，免得以后有人改成前缀匹配时被动态段吃掉。
        path: 'notes',
        name: 'notes',
        component: () => import('../views/NotesView.vue'),
        meta: { requiresAuth: true }
      },
      {
        // 笔记详情页：路由参数为原始回复的 messageId。
        // 页面与这里的动态 import 必须同一提交落盘（旧版把组件造在更早的任务里，
        // 路由 import 了一个还不存在的文件，两头互赖）。
        path: 'notes/:messageId',
        name: 'note-detail',
        component: () => import('../views/NoteDetailView.vue'),
        meta: { requiresAuth: true }
      },
      {
        path: 'materials',
        name: 'materials',
        component: () => import('../views/MaterialsView.vue'),
        meta: { requiresAuth: true }
      },
      {
        path: 'materials/guides/:guideId',
        name: 'study-guide',
        component: () => import('../views/StudyGuideView.vue'),
        meta: { requiresAuth: true }
      },
      {
        path: 'materials/documents/:documentId',
        alias: 'materials/document/:documentId',
        name: 'study-document',
        component: () => import('../views/StudyDocumentView.vue'),
        meta: { requiresAuth: true }
      },
      {
        // 章节阅读页：知识单元是章节，id 用 knowledgeItemId
        path: 'materials/:knowledgeItemId',
        name: 'section-read',
        component: () => import('../views/SectionReadView.vue'),
        meta: { requiresAuth: true }
      },
      {
        path: 'quiz/:conversationId',
        name: 'quiz',
        component: () => import('../views/QuizView.vue'),
        meta: { requiresAuth: true }
      },
      {
        path: 'todo',
        name: 'todo',
        component: () => import('../views/TodoView.vue'),
        meta: { requiresAuth: true }
      },
      {
        path: 'progress',
        name: 'progress',
        component: () => import('../views/ProgressView.vue'),
        meta: { requiresAuth: true }
      },
      {
        path: 'settings',
        name: 'settings',
        component: () => import('../views/SettingsView.vue'),
        meta: { requiresAuth: true }
      }
    ]
  }
]

const router = createRouter({
  history: createWebHistory(),
  routes,
  scrollBehavior: () => ({ top: 0 })
})

// 全局前置守卫：目标路由标了 requiresAuth 且未登录 → 转去 /login
router.beforeEach(async (to) => {
  if (to.meta.requiresAuth || to.name === 'login' || to.name === 'friends') await restoreAuth()
  if (to.name === 'login' && isAuthenticated.value) return { name: 'guide' }
  if (to.meta.requiresAuth && !isAuthenticated.value) {
    if (to.fullPath === '/guide') return { name: 'login' }
    return { name: 'login', query: { redirect: to.fullPath } }
  }
})

router.afterEach((to, from, failure) => {
  if (!failure && to.name && (!from.name || to.path !== from.path)) recordPageView()
})

export default router
