<template>
  <section>
    <h2>账户设置</h2>
    <p>{{ currentUsername }} · {{ profile.email || '未绑定邮箱' }}</p>
    <nav>
      <button v-for="(label,key) in actions" :key="key" :disabled="busy" :aria-pressed="purpose===key" @click="purpose=key; notice=''">{{ label }}</button>
    </nav>
    <form :key="purpose" @submit.prevent="save">
      <label v-if="purpose==='username'">新用户名<input name="username" required minlength="2" maxlength="50" autocomplete="username"></label>
      <EmailCode v-if="purpose==='bind'" purpose="bind"/>
      <PasswordField name="password" label="当前密码" autocomplete="current-password" placeholder="验证当前密码"/>
      <template v-if="purpose==='password'">
        <PasswordField name="newPassword" label="新密码" autocomplete="new-password" placeholder="至少 6 个字符"/>
        <PasswordField name="confirm" label="确认新密码" autocomplete="new-password" placeholder="再次输入新密码"/>
        <small>保存后，所有设备都需要重新登录。</small>
      </template>
      <p role="status">{{ notice }}</p>
      <button class="save" :disabled="busy">{{ busy?'保存中…':'保存更改' }}</button>
    </form>
  </section>
</template>
<script setup>
import { computed,ref,onMounted } from 'vue'
import request from '../api/request.js'
import { clearAuth,currentUsername,setAuth } from '../stores/auth.js'
import { getSession } from '../api/auth.js'
import { useRouter } from 'vue-router'
import PasswordField from './PasswordField.vue'
import EmailCode from './EmailCode.vue'
const router=useRouter()
const purpose=ref('username'),busy=ref(false),notice=ref(''),profile=ref({})
const actions=computed(()=>({username:'修改用户名',password:'修改密码',...(profile.value.emailEnabled?{bind:profile.value.email?'更换邮箱':'绑定邮箱'}:{})}))
onMounted(async()=>{try {profile.value=await request.get('/auth/account')} catch {notice.value='无法读取邮箱设置'}})
async function save(e){
  if(busy.value) return
  const form=e.currentTarget
  const {confirm,...fields}=Object.fromEntries(new FormData(form))
  if(confirm!==fields.newPassword){notice.value='两次密码不一致';return}
  busy.value=true
  try {
    await request.put('/auth/account',{...fields,purpose:purpose.value})
    form.reset()
    if(purpose.value==='password'){clearAuth();await router.replace('/login');return}
    if(purpose.value==='username') setAuth(await getSession())
    else profile.value.email=fields.email
    notice.value='已保存'
  } catch(e){notice.value=e.response?.data?.message||'更新失败，请重试'}
  finally {busy.value=false}
}
</script>
<style scoped>
section {margin-top:24px;background:var(--ui-surface);border:1px solid #8884;border-radius:12px;padding:24px}
h2 {font-size:18px;margin:0}
p,small,label {font-size:14px;color:var(--ui-ink-soft);overflow-wrap:anywhere}
nav {display:flex;flex-wrap:wrap;gap:4px;margin:16px 0}
button {padding:8px 12px;border-radius:12px}
[aria-pressed=true] {background:var(--ui-selected)}
form,label {display:grid;gap:10px}
input {padding:12px;color:inherit;background:transparent;border:1px solid #8886;border-radius:10px}
.save {justify-self:start;background:var(--ui-ink);color:var(--ui-surface)}
</style>
