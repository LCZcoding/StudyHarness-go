<template>
  <main class="settings">
    <header class="settings-header">
      <h1>设置</h1>
      <p>管理当前账号的模型连接。</p>
    </header>
    <section class="panel" aria-labelledby="model-title">
      <div class="panel-heading">
        <div>
          <h2 id="model-title">DeepSeek API Key</h2>
          <p class="model">deepseek-flash</p>
        </div>
        <span v-if="configuration?.requiresKey" class="state" :class="{ connected: configuration.configured }">
          {{ configuration.configured ? '已保存' : '未配置' }}
        </span>
      </div>

      <p v-if="loading" role="status">正在读取配置…</p>
      <p v-else-if="configuration && !configuration.requiresKey">当前实例由部署方配置模型。</p>
      <form v-else-if="configuration" class="form" @submit.prevent="save">
        <label for="deepseek-key">{{ configuration.configured ? '替换 API Key' : '输入 API Key' }}</label>
        <input
          id="deepseek-key"
          v-model="draft"
          type="password"
          autocomplete="new-password"
          spellcheck="false"
          maxlength="512"
          :disabled="busy"
          required
        />
        <p class="help">模型调用计入你的 DeepSeek 账户。Key 加密保存，页面只显示配置状态。</p>
        <div class="actions">
          <button class="primary" type="submit" :disabled="busy || !draft.trim()">
            {{ pending === 'save' ? '正在验证…' : '验证并保存' }}
          </button>
          <button v-if="configuration.configured && !confirmRemove" type="button" :disabled="busy" @click="confirmRemove = true">
            清除 Key
          </button>
        </div>
        <div v-if="confirmRemove" class="confirmation">
          <p>清除后，发起新的 AI 请求前需要重新配置。</p>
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
      <button v-if="!loading && !configuration && error" type="button" @click="load">重新加载</button>
    </section>
  </main>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { getAISettings, removeDeepSeekKey, saveDeepSeekKey } from '../api/aiSettings.js'
import { messageOf, redirectOn401 } from '../utils/apiError.js'

const router = useRouter()
const route = useRoute()
const configuration = ref(null)
const loading = ref(true)
const draft = ref('')
const confirmRemove = ref(false)
const pending = ref('')
const error = ref('')
const notice = ref('')
const busy = computed(() => !!pending.value)

async function load() {
  loading.value = true
  error.value = ''
  try {
    configuration.value = await getAISettings()
  } catch (e) {
    if (!redirectOn401(e, router, route)) error.value = messageOf(e, '无法读取模型配置')
  } finally {
    loading.value = false
  }
}

async function save() {
  if (busy.value || !draft.value.trim()) return
  error.value = ''
  notice.value = ''
  pending.value = 'save'
  try {
    await saveDeepSeekKey(draft.value.trim())
    draft.value = ''
    confirmRemove.value = false
    configuration.value.configured = true
    notice.value = 'DeepSeek API Key 已验证并保存'
  } catch (e) {
    if (!redirectOn401(e, router, route)) error.value = messageOf(e, '保存失败，请稍后重试')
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
    await removeDeepSeekKey()
    draft.value = ''
    confirmRemove.value = false
    configuration.value.configured = false
    notice.value = 'DeepSeek API Key 已清除'
  } catch (e) {
    if (!redirectOn401(e, router, route)) error.value = messageOf(e, '清除失败，请稍后重试')
  } finally {
    pending.value = ''
  }
}

onMounted(load)
</script>

<style scoped>
.settings {
  width: min(100%, 740px);
  padding: clamp(24px, 5vw, 64px);
  margin-inline: auto;
}
.settings-header {
  padding-bottom: 22px;
  border-bottom: 1px solid #e4e4e2;
}
h1, h2, p { margin: 0; }
h1 { font-size: clamp(25px, 5vw, 34px); }
h2 { font-size: 18px; }
p { font-size: 14px; line-height: 1.6; color: #57575e; }
.settings-header p { margin-top: 6px; }
.panel {
  margin-top: 24px;
  padding: clamp(16px, 4vw, 28px);
  border: 1px solid #e4e4e2;
  border-radius: 12px;
  background: #fff;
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
.state { padding: 4px 9px; border-radius: 5px; background: #f1f1ef; color: #47474c; font-size: 12px; }
.state.connected { background: #edf4ef; color: #275537; }
.form { display: grid; gap: 9px; }
label { font-size: 14px; font-weight: 600; }
input {
  width: 100%;
  padding: 10px 11px;
  border: 1px solid #c7c7ca;
  border-radius: 6px;
  color: #191919;
  background: #fff;
  font: 14px/1.4 ui-monospace, monospace;
}
.help { font-size: 13px; }
.actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 3px; }
button {
  padding: 8px 13px;
  border: 1px solid #c7c7ca;
  border-radius: 6px;
  background: #fff;
  color: #191919;
  font: inherit;
  font-size: 14px;
  cursor: pointer;
}
.primary { border-color: #0d0d0d; background: #0d0d0d; color: #fff; }
:is(input, button):focus-visible { outline: 2px solid #345782; outline-offset: 2px; }
button:disabled { opacity: .5; cursor: default; }
.confirmation { padding: 10px 12px; border-left: 2px solid #9d5b2a; background: #faf5ef; }
.notice, .error { margin-top: 12px; }
.notice { color: #275537; }
.error { color: #982a2a; }
</style>
