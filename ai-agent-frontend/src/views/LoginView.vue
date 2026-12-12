<template>
  <div class="login">
    <header class="topbar">
      <BackLink v-if="isRegister" @return="toggleMode" />
      <span class="brand">Study Harness</span>
    </header>

    <main class="card">
      <h1>{{ isRegister ? '注册' : '登录' }}</h1>
      <p class="sub">
        {{ isRegister ? '注册后自动登录，数据归属于这个新账号' : '登录后，会话与消息才会归属到你的账号' }}
      </p>

      <!-- @submit.prevent：阻止表单默认的"整页刷新"提交，改由 submit() 接管 -->
      <form @submit.prevent="submit">
        <label class="field">
          <span>用户名</span>
          <!-- v-model：输入框的值与 username 这个 ref 双向同步 -->
          <input
            v-model.trim="username"
            type="text"
            autocomplete="username"
            placeholder="请输入用户名"
          />
        </label>

        <PasswordField :key="mode" v-model="password" label="密码" placeholder="请输入密码"
                       :autocomplete="isRegister ? 'new-password' : 'current-password'" />
        <PasswordField v-if="isRegister" v-model="confirm" label="确认密码"
                       autocomplete="new-password" placeholder="再输入一次密码" />

        <div v-if="needsCaptcha" class="captcha">
          <label class="field">
            <span>图形验证码</span>
            <input
              v-model.trim="captchaAnswer"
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

        <button type="submit" :disabled="loading || !canSubmit">
          {{ submitText }}
        </button>
      </form>
      <RouterLink v-if="!isRegister" class="friends-link" to="/friends">浏览友链 ↗</RouterLink>

      <p class="switch">
        {{ isRegister ? '已有账号？' : '还没有账号？' }}
        <a href="#" @click.prevent="toggleMode">{{ isRegister ? '去登录' : '去注册' }}</a>
      </p>
    </main>
  </div>
</template>

<script setup>
import BackLink from '../components/BackLink.vue'
import PasswordField from '../components/PasswordField.vue'
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { getCaptcha, login, register } from '../api/auth.js'
import { setAuth } from '../stores/auth.js'

const router = useRouter()
const route = useRoute()

const username = ref('')
const password = ref('')
const confirm = ref('')
const loading = ref(false)
const error = ref('')
// 'login' | 'register'：同一个表单两种用途，避免再建一个页面
const mode = ref('login')

const isRegister = computed(() => mode.value === 'register')
const loginNeedsCaptcha = ref(false)
const needsCaptcha = computed(() => isRegister.value || loginNeedsCaptcha.value)
const captcha = ref(null)
const captchaAnswer = ref('')
const captchaLoading = ref(false)
const captchaError = ref('')
let captchaRequest = 0

const canSubmit = computed(() => {
  if (!username.value || !password.value) return false
  if (needsCaptcha.value && (!captcha.value || !/^\d{5}$/.test(captchaAnswer.value))) return false
  return isRegister.value ? password.value === confirm.value : true
})

const submitText = computed(() => {
  if (loading.value) return isRegister.value ? '注册中…' : '登录中…'
  return isRegister.value ? '注册并登录' : '登录'
})

function toggleMode() {
  if (loading.value) return
  mode.value = isRegister.value ? 'login' : 'register'
  error.value = ''
  confirm.value = ''
  if (needsCaptcha.value) {
    refreshCaptcha()
  } else {
    captchaRequest++
    captcha.value = null
    captchaAnswer.value = ''
    captchaError.value = ''
    captchaLoading.value = false
  }
}

async function refreshCaptcha() {
  const current = ++captchaRequest
  captcha.value = null
  captchaAnswer.value = ''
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

async function submit() {
  if (loading.value || !canSubmit.value) return
  error.value = ''
  const proof = needsCaptcha.value
    ? { captchaId: captcha.value.id, captchaAnswer: captchaAnswer.value }
    : undefined
  loading.value = true
  try {
    // 注册成功也会建立会话。使用服务端确认的账号 ID 区分本机保存的模型 Key。
    const session = isRegister.value
      ? await register(username.value, password.value, proof)
      : await login(username.value, password.value, proof)
    setAuth({ ...session, username: session.username || username.value })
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
  --bg: #fcfcfc;
  --surface: #ffffff;
  --ink: #0d0d0d;
  --ink-soft: #565869;
  --ink-dim: #8e8ea0;

  height: 100%;
  overflow: auto;
  padding-bottom: 24px;
  display: flex;
  flex-direction: column;
  background: var(--bg);
}

.topbar {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 18px 30px;
  color: var(--ink);
}
.brand {
  font-size: 13.5px;
  font-weight: 600;
  letter-spacing: 0.2px;
}
.friends-link {
  margin-top: 12px;
  padding: 11px;
  border: 1px solid #ccc;
  border-radius: 999px;
  text-align: center;
  font-size: 14px;
  font-weight: 500;
}
.friends-link:hover { background: #f2f2f2; border-color: #999; }

.card {
  flex: 1 0 auto;
  display: flex;
  flex-direction: column;
  justify-content: center;
  width: min(400px, 90vw);
  margin: 0 auto;
}
.card h1 {
  margin: 0;
  font-size: 28px;
  font-weight: 400;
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
  border: 1px solid rgba(0, 0, 0, 0.12);
  background: #ffffff;
  color: var(--ink);
  font-size: 14px;
  outline: none;
  transition: border-color 0.16s ease;
}
.field input:focus {
  border-color: rgba(0, 0, 0, 0.32);
}
.field input::placeholder {
  color: #9b9ba8;
}

.error {
  margin: 0;
  font-size: 13px;
  color: #b4341a;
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
  background: #f2f2f2;
}

.switch {
  margin: 18px 0 0;
  font-size: 13px;
  color: var(--ink-dim);
  text-align: center;
}
.switch a {
  color: #4d6bfe;
  margin-left: 4px;
}
.switch a:hover {
  text-decoration: underline;
}

button {
  margin-top: 6px;
  padding: 12px;
  border-radius: 999px;
  font-size: 14px;
  font-weight: 500;
  color: #ffffff;
  background: #0d0d0d;
  transition: background 0.16s ease, opacity 0.16s ease;
}
button:not(:disabled):hover {
  background: #2f2f2f;
}
button:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
</style>
