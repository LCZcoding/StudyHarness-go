<template>
  <button type="button" class="search-launch" title="全局搜索" aria-label="全局搜索" @click="open">
    <svg width="21" height="21" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2" fill="none"><circle cx="10" cy="10" r="7"/><path d="M15 15l6 6"/></svg>
    <span>搜索<span>资料、批注和对话…</span></span>
  </button>
  <Teleport to="body">
    <dialog ref="dialog" aria-label="全局搜索" @close="stop">
      <header><input v-model="q" maxlength="80" type="search" autofocus placeholder="搜索资料、批注和历史对话" aria-label="关键词"><button @click="dialog.close()">关闭</button></header>
      <nav><button v-for="(label,id) in filters" :key="id" :aria-pressed="kind===id" @click="kind=id">{{ label }}</button></nav>
      <small v-if="indexing">正在提取课件文字，结果将自动更新…</small>
      <small v-if="partial">部分课件暂时无法提取文字。</small>
      <p role="status">{{ status }}</p>
      <button v-for="(row,i) in results" :key="i" class="result" @click="visit(row)">
        <b><template v-for="(s,j) in split(row.title)" :key="j"><mark v-if="j%2">{{ s }}</mark><template v-else>{{ s }}</template></template></b>
        <small v-if="row.page"> · 第 {{ row.page }} 页</small>
        <div><template v-for="(s,j) in split(row.body)" :key="j"><mark v-if="j%2">{{ s }}</mark><template v-else>{{ s }}</template></template></div>
      </button>
    </dialog>
  </Teleport>
</template>
<script setup>
import { ref, watch, onBeforeUnmount } from 'vue'
import { useRouter } from 'vue-router'
import request from '../api/request.js'
const filters = { '':'全部', document:'文档', annotation:'批注', chat:'对话' }
const router = useRouter()
const dialog = ref(), q = ref(''), kind = ref(''), results = ref([]), status = ref('')
const indexing = ref(false), partial = ref(false)
let index, search, timer
function split(text) {
  const term = q.value.trim()
  if (!term) return [text]
  const escaped = Array.from(term, c => '^$.*+?()[]{}|\\'.includes(c) ? '\\'+c : c).join('')
  return text.split(new RegExp('('+escaped+')','ig'))
}
function stop() {
  clearTimeout(timer)
  index?.abort()
  search?.abort()
  results.value = []
}
onBeforeUnmount(stop)
async function open(){
  dialog.value.showModal()
  lookup()
  index = new AbortController()
  const signal = index.signal
  indexing.value = true
  partial.value = false
  let after = ''
  try {
    while (!signal.aborted) {
      const data = await request.post('/search/index', {after}, {signal, timeout:95000})
      if (data.done || !data.after) break
      after = data.after
      if (data.failed) partial.value = true
    }
  } catch { if (!signal.aborted) partial.value = true }
  finally { if (!signal.aborted) { indexing.value=false; if(after) lookup() } }
}
watch([q,kind], () => {
  clearTimeout(timer)
  search?.abort()
  results.value=[]
  timer=setTimeout(lookup,240)
})
async function lookup(){
  if (!dialog.value?.open) return
  search?.abort()
  status.value=''
  if (!q.value.trim()) return
  search=new AbortController()
  const signal=search.signal
  status.value='正在搜索…'
  try {
    const rows=await request.get('/search',{params:{q:q.value.trim(),kind:kind.value},signal})
    if (signal.aborted) return
    results.value=rows
    status.value=rows.length ? (rows.length===60?'显示前 60 条，请缩小搜索范围':'') : '没有匹配结果'
  } catch { if(!signal.aborted) status.value='搜索失败，请稍后重试' }
}
function visit(row){
  const path={document:'/materials/documents/',section:'/materials/',note:'/notes/',chat:'/guide/'}[row.kind]
  const query={}
  if(row.page) query.page=row.page
  if(row.item) query[row.kind==='chat'?'message':'annotation']=row.item
  dialog.value.close()
  router.push({path:path+encodeURIComponent(row.target),query})
}
</script>
<style scoped>
.search-launch {
  min-width: 0;
  width: clamp(240px, 29vw, 460px);
  height: 36px;
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 0 12px;
  border-radius: 10px;
  background: var(--ui-surface-soft);
  color: light-dark(#586274, #c1cada);
  border: 1px solid var(--line);
  box-shadow: 0 1px 3px #2236530a;
  font-size: 14px;
  transition: border-color .16s, box-shadow .16s;
}
.search-launch svg { flex: none; width: 19px; height: 19px; }
.search-launch span { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.search-launch:hover, .search-launch:focus-visible {
  border-color: #6681f8;
  box-shadow: 0 0 0 3px #6681f81a;
}
.search-launch:is(:hover, :focus-visible) svg { color: var(--ui-accent); }
@media (max-width: 760px) {
  .search-launch { height: 36px; gap: 7px; padding: 0 12px; font-size: 13px; }
}
@media (max-width: 650px) {
  .search-launch { gap: 5px; padding: 0 8px; width: auto; }
  .search-launch span span { display: none; }
}
@media (max-width: 460px) {
  .search-launch { background: transparent; border-color: transparent; box-shadow: none; }
  .search-launch span { display: none; }
}
dialog {margin:10vh auto;width:min(92vw,620px);max-height:75vh;border:1px solid #8884;border-radius:20px;background:var(--ui-surface);color:var(--ui-ink);padding:20px}
dialog::backdrop {background:#10142466}
header,nav {display:flex;align-items:center;gap:8px;margin-bottom:12px}
input {flex:1;min-width:0;background:var(--ui-bg);color:inherit;border:1px solid #8885;border-radius:12px;padding:12px;font-size:16px}
dialog button {padding:7px 10px;border-radius:10px}
dialog button:hover,[aria-pressed=true] {background:var(--ui-hover);color:var(--ui-accent)}
.result {display:block;text-align:left;width:100%;padding:12px;overflow-wrap:anywhere;line-height:1.6}
small,.result div,p {color:var(--ui-ink-soft);font-size:13px}
</style>
