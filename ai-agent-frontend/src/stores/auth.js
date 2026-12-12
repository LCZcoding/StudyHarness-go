import { ref } from 'vue'
import { getSession } from '../api/auth.js'
import { setBrowserKeyAccount } from '../api/browserKey.js'

// JSESSIONID 是 HttpOnly Cookie，JS 读不到；而且"有 Cookie ≠ 已登录"
// （未登录请求也会被 Spring 发一个空会话）。所以登录态由前端用一个显式标记记住，
// 写进 localStorage，刷新后仍然有效。
const AUTH_KEY = 'ai-agent-auth'

// 用户名只用于界面展示"我是谁"，不参与任何身份判定 —— 身份权威仍在服务端 session 里。
// 所以它只是一份可随时丢弃的显示缓存，丢了也不影响鉴权。
const USERNAME_KEY = 'ai-agent-username'

const storage = typeof localStorage === 'undefined' ? null : localStorage
let sessionCheck

export const isAuthenticated = ref(storage?.getItem(AUTH_KEY) === '1')

export const currentUsername = ref(storage?.getItem(USERNAME_KEY) || '')
export const currentUserId = ref('')

// 新页面用服务端确认的会话恢复登录。同一次导航共用请求，短时断网后允许重试。
export function restoreAuth() {
  if (sessionCheck) return sessionCheck
  const check = getSession().then((session) => {
    if (sessionCheck === check && session?.userId) setAuth(session)
  }).catch((error) => {
    if (sessionCheck !== check) return
    if (error.response?.status === 401) clearAuth()
    else sessionCheck = undefined
  })
  sessionCheck = check
  return check
}

export function setAuth({ username, userId, requiresKey }) {
  storage?.setItem(AUTH_KEY, '1')
  storage?.setItem(USERNAME_KEY, username || '')
  currentUsername.value = username || ''
  currentUserId.value = userId || ''
  setBrowserKeyAccount(requiresKey ? userId : '')
  isAuthenticated.value = true
  sessionCheck = Promise.resolve()
}

// setAuth 的撤销出口：登出时调用
export function clearAuth() {
  storage?.removeItem(AUTH_KEY)
  storage?.removeItem(USERNAME_KEY)
  currentUsername.value = ''
  currentUserId.value = ''
  setBrowserKeyAccount('')
  isAuthenticated.value = false
  sessionCheck = undefined
}
