<template>
  <main class="settings">
    <header class="settings-header">
      <h1>设置</h1>
      <p>管理账户信息与模型连接。</p>
    </header>
    <AccountSettings />
    <section class="panel" aria-labelledby="model-title">
      <div class="panel-heading">
        <div>
          <h2 id="model-title">DeepSeek API Key</h2>
          <p class="model">deepseek-flash</p>
        </div>
        <span v-if="configuration?.requiresKey" class="state" :class="{ connected: configuration.configured }">
          {{ statusText }}
        </span>
      </div>

      <p v-if="loading" role="status">正在读取配置…</p>
      <p v-else-if="configuration && !configuration.requiresKey">当前实例由部署方配置模型。</p>
      <form v-else-if="configuration" class="form" autocomplete="off" @submit.prevent="save">
        <label for="deepseek-key">{{ configuration.configured ? '替换 API Key' : '输入 API Key' }}</label>
        <input
          id="deepseek-key"
          v-model="draft"
          type="password"
          autocomplete="off"
          spellcheck="false"
          maxlength="512"
          :disabled="busy || !securePage"
          required
          aria-describedby="deepseek-key-help deepseek-key-disclaimer"
        />
        <p id="deepseek-key-help" class="help">
          {{ storageMode === 'session'
            ? '你的 Key 会发送给 StudyHarness 后端，只保存在当前登录会话的内存中。后端使用它调用 DeepSeek，费用计入你的 DeepSeek 账户。'
            : 'Key 保存在当前浏览器，只发给 DeepSeek。费用计入你的 DeepSeek 账户。' }}
        </p>
        <div class="key-guidance">
          <a href="https://note.sichenai.cc/faq/get-api-key" target="_blank" rel="noopener noreferrer">查看 API Key 图文申请教程 ↗</a>
          <a href="https://platform.deepseek.com/api_keys" target="_blank" rel="noopener noreferrer">前往 DeepSeek 开放平台 ↗</a>
          <p id="deepseek-key-disclaimer" class="help">
            <strong>免责声明。</strong> 请妥善保管自己的 API Key，按需小额充值，避免保留过高余额。模型调用费用由你的 DeepSeek 账户承担。如怀疑 Key 泄露，请立即到 DeepSeek 平台撤销并更换。
          </p>
        </div>
        <p v-if="configuration.expiresAt" class="help">本机 Key 将于 {{ new Date(configuration.expiresAt).toLocaleString() }} 过期。</p>
        <p v-if="!securePage" class="error" role="status">请通过 HTTPS 打开本页后再填写 Key。</p>
        <fieldset class="storage" :disabled="busy || !securePage">
          <legend>保存方式</legend>
          <label class="option">
            <input v-model="storageMode" type="radio" name="key-storage" value="session" />
            <span>仅本次会话使用(推荐)
              <small>刷新后可用。登出、会话闲置过期、清除或服务重启后需重新填写。</small>
            </span>
          </label>
          <label class="option">
            <input v-model="storageMode" type="radio" name="key-storage" value="browser" />
            <span>在此浏览器保存 30 天
              <small>同一浏览器内用此账号登录可继续使用。可在本页或清除本站数据时移除。公用设备建议选仅本次会话。</small>
            </span>
          </label>
        </fieldset>
        <label v-if="requiresForget" class="option confirmation">
          <input v-model="confirmForget" type="checkbox" :disabled="busy || !securePage" required />
          <span>确认移除当前浏览器保存的 Key。新 Key 验证成功后才会移除。</span>
        </label>
        <div class="actions">
          <button class="primary" type="submit" :disabled="busy || !securePage || !draft.trim() || (requiresForget && !confirmForget)">
            {{ pending === 'save' ? '正在验证…' : '验证并保存' }}
          </button>
          <button v-if="configuration.configured && !confirmRemove" type="button" :disabled="busy" @click="confirmRemove = true">
            清除 Key
          </button>
        </div>
        <div v-if="confirmRemove" class="confirmation">
          <p v-if="configuration.storageMode === 'browser'">清除当前浏览器为此账号保存的 Key。</p>
          <p v-else>清除当前会话的临时 Key。</p>
          <div class="actions">
            <button type="button" :disabled="busy" @click="confirmRemove = false">取消</button>
            <button type="button" :disabled="busy" @click="remove">
              {{ pending === 'remove' ? '正在清除…' : '确认清除' }}
            </button>
          </div>
        </div>
      </form>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <p v-if="notice" class="notice" role="status">{{ notice }}</p>
      <button v-if="!loading && !configuration && error" type="button" @click="load()">重新加载</button>
    </section>
    <SiteActivity />
  </main>
</template>

<script setup>
import AccountSettings from '../components/AccountSettings.vue'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { getAISettings, removeDeepSeekKey, saveDeepSeekKey } from '../api/aiSettings.js'
import { messageOf, redirectOn401 } from '../utils/apiError.js'
import SiteActivity from '../components/SiteActivity.vue'

const router = useRouter()
const route = useRoute()
const configuration = ref(null)
const loading = ref(true)
const draft = ref('')
const storageMode = ref('session')
const confirmForget = ref(false)
const confirmRemove = ref(false)
const pending = ref('')
const error = ref('')
const notice = ref('')
const busy = computed(() => !!pending.value)
const securePage = typeof window !== 'undefined' && window.location.protocol === 'https:'
const requiresForget = computed(() => storageMode.value === 'session' && configuration.value?.storageMode === 'browser')
const statusText = computed(() => {
  switch (configuration.value?.storageMode) {
    case 'session': return '仅本次会话'
    case 'browser': return '已保存在此浏览器'
    default: return '未配置'
  }
})

watch(storageMode, () => { confirmForget.value = false })

async function load(quiet = false) {
  if (!quiet) {
    loading.value = true
    error.value = ''
  }
  try {
    configuration.value = await getAISettings()
    if (!quiet) storageMode.value = configuration.value.storageMode || 'session'
  } catch (e) {
    if (!quiet && !redirectOn401(e, router, route)) error.value = messageOf(e, '无法读取模型配置')
  } finally {
    loading.value = false
  }
}

async function save() {
  if (busy.value || !securePage || !draft.value.trim() || (requiresForget.value && !confirmForget.value)) return
  error.value = ''
  notice.value = ''
  pending.value = 'save'
  try {
    const mode = storageMode.value
    await saveDeepSeekKey(draft.value.trim(), mode)
    draft.value = ''
    confirmRemove.value = false
    confirmForget.value = false
    await load()
    notice.value = mode === 'browser' ? '已验证，Key 已在此浏览器保存 30 天' : '已验证，本次会话可使用 DeepSeek Key'
  } catch (e) {
    if (!redirectOn401(e, router, route)) {
      error.value = messageOf(e, '保存失败，请稍后重试')
    }
  } finally {
    pending.value = ''
  }
}

async function remove() {
  if (busy.value || !confirmRemove.value) return
  error.value = ''
  notice.value = ''
  pending.value = 'remove'
  try {
    await removeDeepSeekKey(configuration.value.storageMode)
    draft.value = ''
    confirmRemove.value = false
    configuration.value = null
    await load()
    notice.value = '已清除所选 Key'
  } catch (e) {
    if (!redirectOn401(e, router, route)) error.value = messageOf(e, '清除失败，请稍后重试')
  } finally {
    pending.value = ''
  }
}

function refreshLocalStatus() {
  if (!busy.value && !loading.value) void load(true)
}

function storageChanged(event) {
  if (event.key === null || event.key.startsWith('studyharness.deepseek-key.')) refreshLocalStatus()
}

onMounted(() => {
  void load()
  window.addEventListener('storage', storageChanged)
  window.addEventListener('focus', refreshLocalStatus)
})
onUnmounted(() => {
  window.removeEventListener('storage', storageChanged)
  window.removeEventListener('focus', refreshLocalStatus)
})
</script>

<style scoped>
.settings {
  width: min(100%, 740px);
  padding: clamp(24px, 5vw, 64px);
  margin-inline: auto;
}
.settings-header {
  padding-bottom: 22px;
  border-bottom: 1px solid light-dark(#e4e4e2, #262932);
}
h1, h2, p { margin: 0; }
h1 { font-size: clamp(25px, 5vw, 34px); }
h2 { font-size: 18px; }
p { font-size: 14px; line-height: 1.6; color: light-dark(#57575e, #b8bfcc); }
.settings-header p { margin-top: 6px; }
.panel {
  margin-top: 24px;
  padding: clamp(16px, 4vw, 28px);
  border: 1px solid light-dark(#e4e4e2, #262932);
  border-radius: 12px;
  background: var(--ui-surface);
}
.panel-heading {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 12px;
  margin-bottom: 20px;
}
.model { margin-top: 4px; font: 12px/1.5 ui-monospace, monospace; }
.state { padding: 4px 9px; border-radius: 5px; background: light-dark(#f1f1ef, #262932); color: light-dark(#47474c, #b8bfcc); font-size: 12px; }
.state.connected { background: light-dark(#edf4ef, #262932); color: light-dark(#275537, #6dd7b5); }
.form { display: grid; gap: 9px; }
label { font-size: 14px; font-weight: 600; }
#deepseek-key {
  width: 100%;
  padding: 10px 11px;
  border: 1px solid light-dark(#c7c7ca, #404550);
  border-radius: 6px;
  color: light-dark(#191919, #e8e9ee);
  background: var(--ui-surface);
  font: 14px/1.4 ui-monospace, monospace;
}
.help { font-size: 13px; }
.key-guidance { display: grid; gap: 6px; padding: 11px 14px; border: 1px solid light-dark(#e7e2d8, #404550); border-radius: 8px; background: light-dark(#faf8f3, #373028); }
.key-guidance a { justify-self: start; font-size: 13px; font-weight: 600; color: light-dark(#344b82, #91b7ff); }
.storage {
  display: grid;
  gap: 12px;
  margin: 4px 0 0;
  padding: 0;
  border: 0;
}
legend { margin-bottom: 7px; font-size: 14px; font-weight: 600; }
.option { display: flex; align-items: flex-start; gap: 8px; line-height: 1.5; }
.option input { margin-top: 4px; accent-color: var(--ui-ink); }
.option small { display: block; color: light-dark(#57575e, #b8bfcc); font-size: 12px; font-weight: 400; }
.actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 3px; }
button {
  padding: 8px 13px;
  border: 1px solid light-dark(#c7c7ca, #404550);
  border-radius: 6px;
  background: var(--ui-surface);
  color: light-dark(#191919, #e8e9ee);
  font: inherit;
  font-size: 14px;
  cursor: pointer;
}
.primary { border-color: var(--ui-ink); background: var(--ui-ink); color: var(--ui-surface); }
:is(input, button):focus-visible { outline: 2px solid light-dark(#345782, #91b7ff); outline-offset: 2px; }
button:disabled { opacity: .5; cursor: default; }
.confirmation { padding: 10px 12px; border-left: 2px solid light-dark(#9d5b2a, #efbd73); background: light-dark(#faf5ef, #373028); }
.notice, .error { margin-top: 12px; }
.notice { color: light-dark(#275537, #6dd7b5); }
.error { color: light-dark(#982a2a, #ff9589); }
</style>
