<template>
  <label>邮箱<input v-model.trim="email" :readonly="!!boundEmail" type="email" name="email" required maxlength="254" autocomplete="email" placeholder="输入邮箱地址"></label>
  <label>邮箱验证码
    <span><input name="code" required inputmode="numeric" pattern="[0-9]{6}" maxlength="6" autocomplete="one-time-code" placeholder="6 位数字">
      <button type="button" :disabled="!email || sending || seconds>0" @click="send">{{ seconds ? seconds+' 秒' : sending ? '发送中…' : '获取验证码' }}</button>
    </span>
  </label>
  <small v-if="notice" role="status">{{ notice }}</small>
</template>
<script setup>
import { onBeforeUnmount, ref } from 'vue'
import request from '../api/request.js'
const props=defineProps({purpose:String, boundEmail:String})
const email=ref(props.boundEmail || ''), notice=ref(''), sending=ref(false), seconds=ref(0)
let timer
const controller = new AbortController()
onBeforeUnmount(() => {
  controller.abort()
  clearInterval(timer)
})
async function send(){
  sending.value=true
  notice.value=''
  try {
    await request.post('/auth/email-code',{email:email.value,purpose:props.purpose}, {signal:controller.signal})
    if(controller.signal.aborted) return
    notice.value=props.purpose==='reset'?'如果邮箱已绑定，请在 5 分钟内查收验证码。':'验证码已发送，5 分钟内有效。'
    seconds.value=60
    timer=setInterval(()=>{ if(--seconds.value<=0) clearInterval(timer) },1000)
  } catch(e){ notice.value=e.response?.data?.message || '发送失败，请重试' }
  finally { sending.value=false }
}
</script>
<style scoped>
label {display:grid;gap:7px;font-size:14px;margin:12px 0}
span {display:flex;gap:6px}
input {flex:1;min-width:0;color:inherit;background:transparent;border:1px solid #8886;border-radius:10px;padding:11px}
button {color:var(--ui-accent);padding-inline:6px}
button:disabled {opacity:.55}
</style>
