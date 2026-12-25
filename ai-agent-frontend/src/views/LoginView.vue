<template>
  <div class="login">
    <header class="topbar">
      <BackLink v-if="isRegister" @return="toggleMode" />
      <span class="brand"><BrandMark /> StudyHarness</span>
      <ProjectLinks />
    </header>

    <main v-if="reset" class="card">
      <h1>通过邮箱找回密码</h1>
      <p class="sub">输入账号已绑定的邮箱，用 6 位验证码设置新密码。成功后所有设备都需要重新登录。</p>
      <form @submit.prevent="recover">
        <EmailCode purpose="reset"/>
        <PasswordField name="password" label="新密码" autocomplete="new-password" placeholder="至少 6 个字符"/>
        <PasswordField name="confirm" label="确认密码" autocomplete="new-password" placeholder="再输入一次"/>
        <p v-if="error" class="error" role="alert">{{ error }}</p>
        <button :disabled="loading">{{ loading ? '正在重置…' : '重置密码' }}</button>
      </form>
      <button type="button" class="return-login" :disabled="loading" @click="reset=false;error=''">返回登录</button>
    </main>
    <main v-else class="card">
      <h1>{{ isRegister ? '注册' : '登录' }}</h1>
      <p class="sub">
        {{ isRegister ? '注册后自动登录，数据归属于这个新账号' : '登录后，会话与消息才会归属到你的账号' }}
      </p>

      <!-- @submit.prevent：阻止表单默认的"整页刷新"提交，改由 submit() 接管 -->
      <form @submit.prevent="submit">
        <label class="field">
          <span>{{ emailEnabled && !isRegister ? '用户名或邮箱':'用户名' }}</span>
          <input
            name="username" required
            type="text"
            autocomplete="username"
            :placeholder="emailEnabled && !isRegister ? '请输入用户名或邮箱' : '请输入用户名'"
          />
        </label>

        <PasswordField :key="mode" name="password" label="密码" placeholder="请输入密码"
                       :autocomplete="isRegister ? 'new-password' : 'current-password'" />
        <PasswordField v-if="isRegister" name="confirm" label="确认密码"
                       autocomplete="new-password" placeholder="再输入一次密码" />

        <EmailCode v-if="isRegister && emailEnabled" purpose="register"/>
        <div v-if="needsCaptcha" class="captcha">
          <label class="field">
            <span>图形验证码</span>
            <input
              :key="captcha?.id" name="captchaAnswer" required pattern="[0-9]{5}"
              type="text"
              inputmode="numeric"
              autocomplete="off"
              maxlength="5"
              placeholder="输入图片中的 5 位数字"
            />
          </label>
          <div class="captcha-image">
            <img v-if="captcha" :src="captcha.imageUrl" width="176" height="60"
                 alt="图形验证码" @error="captchaImageError" />
            <button type="button" class="captcha-refresh" :disabled="captchaLoading || loading"
                    @click="refreshCaptcha">
              {{ captchaLoading ? '加载中…' : '换一张' }}
            </button>
          </div>
          <p v-if="captchaError" class="error" role="status">{{ captchaError }}</p>
        </div>

        <p v-if="error" class="error" role="status">{{ error }}</p>

        <button type="submit" :disabled="loading || (needsCaptcha && !captcha)">
          {{ submitText }}
        </button>
      </form>
      <RouterLink v-if="!isRegister" class="friends-link" to="/friends">浏览友链 ↗</RouterLink>

      <p v-if="!isRegister && emailEnabled" class="switch"><a href="#" @click.prevent="reset=true;error=''">忘记密码？</a></p>
      <p class="switch">
        {{ isRegister ? '已有账号？' : '还没有账号？' }}
        <a href="#" @click.prevent="toggleMode">{{ isRegister ? '去登录' : '去注册' }}</a>
      </p>
    </main>
  </div>
</template>

<script setup>
import EmailCode from '../components/EmailCode.vue'
import request from '../api/request.js'
import { onMounted } from 'vue'
import BrandMark from '../components/BrandMark.vue'
import ProjectLinks from '../components/ProjectLinks.vue'
import BackLink from '../components/BackLink.vue'
import PasswordField from '../components/PasswordField.vue'
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { getCaptcha, login, register } from '../api/auth.js'
import { setAuth } from '../stores/auth.js'

const router = useRouter()
const route = useRoute()

const loading = ref(false)
const error = ref('')
// 'login' | 'register'：同一个表单两种用途，避免再建一个页面
const mode = ref('login')

const isRegister = computed(() => mode.value === 'register')
const reset=ref(false)
const emailEnabled=ref(false)
onMounted(async()=>{
  try { emailEnabled.value=(await request.get('/auth/options')).emailEnabled } catch { /* 旧服务仍支持图形验证码 */ }
})
async function recover(e){
  if (loading.value) return
  error.value = ''
  const {email,code,password,confirm}=Object.fromEntries(new FormData(e.currentTarget))
  if(password!==confirm){error.value='两次输入的密码不一致';return}
  loading.value=true
  try {
    await request.post('/auth/reset',{email,code,newPassword:password,purpose:'reset'})
    reset.value=false
    error.value='密码已重置，请重新登录'
  } catch(e){error.value=e.response?.data?.message || '重置失败'}
  finally { loading.value=false }
}
const loginNeedsCaptcha = ref(false)
const needsCaptcha = computed(() => isRegister.value ? !emailEnabled.value : loginNeedsCaptcha.value)
const captcha = ref(null)
const captchaLoading = ref(false)
const captchaError = ref('')
let captchaRequest = 0

const submitText = computed(() => {
  if (loading.value) return isRegister.value ? '注册中…' : '登录中…'
  return isRegister.value ? '注册并登录' : '登录'
})

function toggleMode() {
  if (loading.value) return
  mode.value = isRegister.value ? 'login' : 'register'
  error.value = ''
  if (needsCaptcha.value) {
    refreshCaptcha()
  } else {
    captchaRequest++
    captcha.value = null
    captchaError.value = ''
    captchaLoading.value = false
  }
}

async function refreshCaptcha() {
  const current = ++captchaRequest
  captcha.value = null
  captchaError.value = ''
  captchaLoading.value = true
  try {
    const challenge = await getCaptcha(mode.value)
    if (current === captchaRequest) captcha.value = challenge
  } catch (e) {
    if (current === captchaRequest) {
      captchaError.value = e.response?.data?.message || '验证码加载失败，请重试'
    }
  } finally {
    if (current === captchaRequest) captchaLoading.value = false
  }
}

function captchaImageError() {
  captcha.value = null
  captchaError.value = '验证码图片无法加载，请换一张'
}

async function submit(event) {
  if (loading.value || (needsCaptcha.value && !captcha.value)) return
  // 密码管理器可能直接写入输入框，不触发 Vue 的 input 事件。
  const fields = new FormData(event.currentTarget)
  const username = fields.get('username').trim()
  const password = fields.get('password')
  if (!username || !password) {
    error.value = '请输入用户名和密码'
    return
  }
  if (isRegister.value && password !== fields.get('confirm')) {
    error.value = '两次输入的密码不一致'
    return
  }
  error.value = ''
  const proof = needsCaptcha.value
    ? { captchaId: captcha.value.id, captchaAnswer: fields.get('captchaAnswer') }
    : undefined
  loading.value = true
  try {
    // 注册成功也会建立会话。使用服务端确认的账号 ID 区分本机保存的模型 Key。
    const session = isRegister.value
      ? await register(username, password, emailEnabled.value ? {email:fields.get('email'),code:fields.get('code')} : proof)
      : await login(username, password, proof)
    setAuth({ ...session, username: session.username || username })
    // 原来写死 router.push('/')；改成回到"被打断前想去的地方"，没有就回首页
    router.replace(safeRedirect(route.query.redirect))
  } catch (e) {
    const data = e.response?.data
    error.value = data?.message || (isRegister.value ? '注册失败，请稍后重试' : '登录失败，请稍后重试')
    if (data?.code === 'captcha_required' && !isRegister.value) loginNeedsCaptcha.value = true
    if (proof || data?.code === 'captcha_required') refreshCaptcha()
  } finally {
    loading.value = false
  }
}
// redirect 是用户可改的参数，必须只放行站内路径：
// 否则 ?redirect=//evil.com 会把用户跳出站（open redirect）
function safeRedirect(target) {
  if (typeof target !== 'string') return '/'      // 同名参数多次出现时 query 会是数组
  if (!target.startsWith('/') || target.startsWith('//')) return '/'
  return target
}

</script>

<style scoped>
/* 浅色令牌：与 ChatGPT / DeepSeek 网页版一致 */
.login {
  --bg: var(--ui-bg);
  --surface: var(--ui-surface);
  --ink: var(--ui-ink);
  --ink-soft: var(--ui-ink-soft);
  --ink-dim: var(--ui-ink-dim);

  height: 100%;
  overflow: auto;
  padding-bottom: 24px;
  display: flex;
  flex-direction: column;
  background: linear-gradient(180deg, var(--ui-nav), var(--ui-bg) 80%);
}

.topbar {
  flex-wrap: wrap;
  gap: 12px;
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 18px 30px;
  color: var(--ink);
}
.brand :deep(svg) { width: 32px; height: 32px; }
.brand { display:inline-flex; align-items:center; gap:8px;
  font-size: 20px;
  font-weight: 700;
  letter-spacing: -.65px;
}
.friends-link {
  margin-top: 12px;
  padding: 11px;
  color: var(--ui-accent);
  border: 1px solid var(--line);
  border-radius: 11px;
  text-align: center;
  font-size: 14px;
  font-weight: 500;
}
.friends-link:hover { background: light-dark(#f2f2f2, #262932); border-color: light-dark(#999, #b8bfcc); }

.card {
  flex: none;
  display: flex;
  flex-direction: column;
  justify-content: center;
  width: min(446px, 92vw);
  margin: auto;
  padding: clamp(24px, 4vw, 38px);
  background: var(--surface);
  border: 1px solid var(--line-soft);
  border-radius: 22px;
  box-shadow: 0 14px 56px #1e38640e, 0 2px 6px #1e386407;
}
.card h1 {
  margin: 0;
  font-size: 28px;
  font-weight: 650;
  letter-spacing: -0.02em;
  color: var(--ink);
}
.sub {
  margin: 8px 0 26px;
  font-size: 13px;
  line-height: 1.7;
  color: var(--ink-dim);
}

form {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.field span {
  font-size: 12px;
  color: var(--ink-soft);
}
.field input {
  padding: 12px 14px;
  border-radius: 10px;
  border: 1px solid rgb(var(--ui-edge) / 0.12);
  background: var(--ui-surface);
  color: var(--ink);
  font-size: 14px;
  outline: none;
  transition: border-color 0.16s ease;
}
.field input:focus {
  border-color: var(--ui-accent);
  box-shadow: 0 0 0 3px var(--ui-tint);
}
.field input::placeholder {
  color: light-dark(#9b9ba8, #b8bfcc);
}

.error {
  margin: 0;
  font-size: 13px;
  color: var(--ui-danger);
}

.captcha {
  display: grid;
  gap: 8px;
}
.captcha-image {
  display: flex;
  align-items: center;
  gap: 12px;
}
.captcha-image img {
  display: block;
  border-radius: 6px;
}
button.captcha-refresh {
  margin-top: 0;
  padding: 8px 10px;
  background: transparent;
  color: var(--ink-soft);
}
button.captcha-refresh:not(:disabled):hover {
  background: light-dark(#f2f2f2, #262932);
}

.switch {
  margin: 18px 0 0;
  font-size: 13px;
  color: var(--ink-dim);
  text-align: center;
}
.switch a {
  color: var(--ui-accent);
  margin-left: 4px;
}
.switch a:hover {
  text-decoration: underline;
}

button {
  margin-top: 6px;
  padding: 12px;
  border-radius: 11px;
  font-size: 14px;
  font-weight: 500;
  color: white;
  background: var(--ui-primary);
  transition: background 0.16s ease, opacity 0.16s ease;
}
button:not(:disabled):hover {
  background: var(--ui-primary-hover);
}
button.return-login, button.return-login:not(:disabled):hover { color: var(--ui-accent); background: transparent; }
button:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
@media (max-width: 560px) {
  .topbar { padding: 14px; gap: 8px; }
  .brand { font-size: 16px; }
  .brand :deep(svg) { width: 24px; height: 24px; }
  .card { padding: 22px 18px; border-radius: 17px; }
  .captcha-image { flex-wrap: wrap; }
}
</style>
