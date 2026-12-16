<template>
  <section class="account" aria-label="账号信息">
    <header>
      <span class="initial" aria-hidden="true">{{ Array.from(currentUsername)[0]?.toUpperCase() }}</span>
      <div>
        <h2>{{ currentUsername }}</h2>
        <p>{{ emailStatus }}</p>
      </div>
    </header>
    <div class="row">
      <span>用户名</span><strong>{{ currentUsername }}</strong>
      <button aria-label="修改用户名" @click="open('username')">修改</button>
    </div>
    <div class="row">
      <span>登录密码</span><strong aria-label="已设置密码">••••••••</strong>
      <button aria-label="修改密码" @click="open('password')">修改</button>
    </div>
    <div class="row">
      <span>绑定邮箱</span><strong>{{ profile.email || emailStatus }}</strong>
      <button v-if="profile.emailEnabled" :aria-label="titles.bind" @click="open('bind')">{{ profile.email ? '更换' : '绑定' }}</button>
      <button v-else-if="loadError" @click="load">重试</button>
    </div>
    <p v-if="notice" role="status">{{ notice }}</p>

    <dialog ref="dialog" aria-labelledby="edit-account-title" @close="purpose = ''" @cancel="busy && $event.preventDefault()">
      <form v-if="purpose" :key="purpose" @submit.prevent="save">
        <h2 id="edit-account-title">{{ titles[purpose] }}</h2>
        <label v-if="purpose === 'username'">新用户名
          <input name="username" required minlength="2" maxlength="50" autocomplete="off" placeholder="输入新用户名">
        </label>
        <EmailCode v-if="purpose === 'bind'" purpose="bind" />
        <template v-if="purpose === 'reset'">
          <p>向已绑定的邮箱发送验证码，无需输入当前密码。</p>
          <EmailCode purpose="reset" :bound-email="profile.email" />
        </template>
        <PasswordField v-else name="password" label="当前密码" autocomplete="current-password" placeholder="输入当前密码"/>
        <template v-if="changesPassword">
          <PasswordField name="newPassword" label="新密码" autocomplete="new-password" placeholder="至少 6 个字符"/>
          <PasswordField name="confirm" label="确认新密码" autocomplete="new-password" placeholder="再次输入新密码"/>
          <p>保存后，所有设备都需要重新登录。</p>
          <button v-if="profile.email && profile.emailEnabled" type="button" class="alternative" :disabled="busy"
            @click="open(purpose === 'password' ? 'reset' : 'password')">
            {{ purpose === 'password' ? '通过邮箱找回密码' : '改用当前密码验证' }}
          </button>
          <p v-else-if="profile.emailEnabled">绑定邮箱后，可通过邮件找回密码。</p>
        </template>
        <p v-if="error" role="alert">{{ error }}</p>
        <footer>
          <button type="button" :disabled="busy" @click="dialog.close()">取消</button>
          <button class="save" :disabled="busy">{{ busy ? '保存中…' : purpose === 'reset' ? '重置密码' : '保存更改' }}</button>
        </footer>
      </form>
    </dialog>
  </section>
</template>

<script setup>
import { computed, ref, onMounted, nextTick } from 'vue'
import request from '../api/request.js'
import { clearAuth, currentUsername, setAuth } from '../stores/auth.js'
import { getSession } from '../api/auth.js'
import { useRouter } from 'vue-router'
import PasswordField from './PasswordField.vue'
import EmailCode from './EmailCode.vue'

const router = useRouter()
const dialog = ref(null)
const purpose = ref('')
const busy = ref(false)
const notice = ref('')
const error = ref('')
const profile = ref({})
const loadError = ref(false)
const titles = computed(() => ({
  username: '修改用户名', password: '修改密码', reset: '通过邮箱找回密码',
  bind: profile.value.email ? '更换邮箱' : '绑定邮箱'
}))
const emailStatus = computed(() => {
  if (loadError.value) return '无法读取邮箱设置'
  if (profile.value.emailEnabled == null) return '正在读取邮箱设置…'
  if (!profile.value.emailEnabled) return '邮箱服务未启用'
  return profile.value.email ? '邮箱已验证' : '未绑定邮箱'
})
const changesPassword = computed(() => ['password', 'reset'].includes(purpose.value))

async function load() {
  loadError.value = false
  try { profile.value = await request.get('/auth/account') }
  catch { loadError.value = true }
}
onMounted(load)

async function open(action) {
  purpose.value = action
  notice.value = error.value = ''
  await nextTick()
  if (!dialog.value.open) dialog.value.showModal()
  dialog.value.querySelector('input:not([readonly])')?.focus()
}

async function save(event) {
  if (busy.value) return
  const { confirm, ...fields } = Object.fromEntries(new FormData(event.currentTarget))
  if (changesPassword.value && confirm !== fields.newPassword) {
    error.value = '两次输入的密码不一致'
    return
  }
  busy.value = true
  error.value = ''
  try {
    const data = { ...fields, purpose: purpose.value }
    if (purpose.value === 'reset') await request.post('/auth/reset', data)
    else await request.put('/auth/account', data)
    if (changesPassword.value) {
      clearAuth()
      await router.replace('/login')
      return
    }
    if (purpose.value === 'username') setAuth(await getSession())
    else profile.value.email = fields.email
    dialog.value.close()
    notice.value = '已保存更改'
  } catch (e) {
    error.value = e.response?.data?.message || '更新失败，请重试'
  } finally {
    busy.value = false
  }
}
</script>

<style scoped>
.account, dialog {
  padding: clamp(16px, 4vw, 28px);
  border: 1px solid var(--line);
  border-radius: 14px;
  color: var(--ui-ink);
  background: var(--ui-surface);
  overflow-wrap: anywhere;
}
.account { margin-top: 24px; padding-bottom: 10px; }
header, footer { display: flex; align-items: center; gap: 14px; }
header { padding-bottom: 22px; }
.initial {
  display: grid; place-items: center; flex: 0 0 50px; height: 50px;
  border-radius: 50%; background: light-dark(#edf1ff, #283453); color: var(--ui-accent);
  font-size: 21px; font-weight: 600;
}
h2, p { margin: 0; }
h2 { font-size: 19px; }
p { color: var(--ui-ink-soft); font-size: 13px; line-height: 1.6; }
header p { margin-top: 4px; }
.row {
  display: grid; grid-template-columns: minmax(76px, 26%) minmax(0, 1fr) auto;
  align-items: center; min-height: 69px; border-top: 1px solid var(--line);
  gap: 10px; font-size: 14px; padding-block: 10px;
}
.row span { color: var(--ui-ink-soft); }
strong { font-weight: 500; }
button { padding: 9px 14px; font-size: 14px; border-radius: 9px; }
.row button, footer button { border: 1px solid var(--line); }
button:hover { background: var(--ui-hover); }
button:disabled { opacity: .55; }
dialog { margin: auto; width: min(430px, 92vw); max-height: 90dvh; }
dialog::backdrop { background: #11182759; }
form, label { display: grid; gap: 14px; min-width: 0; }
form :deep(label) { font-size: 14px; margin: 0; gap: 7px; }
form :deep(input) { min-width: 0; border: 1px solid rgb(var(--ui-edge) / .18); background: var(--ui-bg); color: inherit; padding: 11px 12px; border-radius: 9px; font-size: 14px; }
form :deep(.password-field input) { padding-right: 44px; }
form :deep(input:focus) { outline: 2px solid var(--ui-accent); outline-offset: 1px; }
.alternative { justify-self: start; color: var(--ui-accent); padding: 0; }
footer { justify-content: flex-end; gap: 8px; margin-top: 8px; }
.save, .save:hover { background: var(--ui-ink); color: var(--ui-surface); }
[role="alert"] { color: var(--ui-danger); }
[role="status"] { padding-block: 8px; color: var(--ui-accent); }
@media (max-width: 520px) {
  .row { grid-template-columns: minmax(0, 1fr) auto; gap: 5px 8px; }
  .row button { grid-column: 2; grid-row: 1 / span 2; }
  strong { grid-column: 1; }
}
</style>
