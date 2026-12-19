<script setup>
import {computed,ref,onMounted,onBeforeUnmount} from 'vue'
import {useRoute} from 'vue-router'
import {fetchGuide,generate,requestedStarts,analyze,saveGuide,tags} from '../utils/studyGuide.js'
import DocumentAnnotationAnswer from '../components/DocumentAnnotationAnswer.vue'
import BackLink from '../components/BackLink.vue'

const route=useRoute()
const guide=ref(),view=ref('map'),status=ref(''),error=ref(''),running=ref(false)
const query=ref(''),filter=ref('全部'),zoom=ref(1),folded=ref(new Set()),selected=ref(null)
const draft=ref(''),editing=ref(false),saving=ref(false),question=ref(''),answer=ref(''),asking=ref(false)
const body=computed(()=>guide.value?.body)
const point=computed(()=>body.value?.points[selected.value])
const tabs={map:'思维导图',notes:'知识点总结',links:'重点与题型'}
const symbols={'普通':'','重点':'★','资料强调':'●','易错':'⚠','例题':'✎','同题复现':'↻','同类题型':'◆','知识关联':'↗'}
const issue=e=>e.response?.data?.message || e.message || '请求失败，请重试'
let controller,askController
const done=computed(()=>body.value.files.filter(f=>f.total && f.total===f.done).length)
const visible=computed(()=>{
  const list=[]
  const needle=query.value.trim().toLowerCase()
  body.value.points.forEach((p,id)=>{
    if (filter.value!=='全部' && p.tag!==filter.value) return
    if (!needle || [p.title,p.topic,p.detail,p.exercise,body.value.files[p.file].name].join(' ').toLowerCase().includes(needle)) list.push(id)
  })
  return list
})
const branches=computed(()=>{
  const files=new Map()
  for (const id of visible.value) {
    const p=body.value.points[id]
    if(!files.has(p.file)) files.set(p.file,new Map())
    const topics=files.get(p.file)
    if(!topics.has(p.topic)) topics.set(p.topic,[])
    topics.get(p.topic).push(id)
  }
  return [...files].map(([file,topics])=>({file,topics:[...topics]}))
})
const relations=computed(()=>body.value.links.filter(l=>l.ids.some(i=>visible.value.includes(i))))
const exerciseMarks=computed(()=>{
  const marks=new Map()
  for (const link of body.value.links) {
    if (link.kind==='知识关联') continue
    for (const id of link.ids) {
      if (!marks.has(id) || link.kind==='同题复现') marks.set(id,link.kind)
    }
  }
  return marks
})
let drag
function beginDrag(e) {
  if (view.value!=='map' || e.pointerType!=='mouse' || e.button!==0 || e.target.closest('button')) return
  const el=e.currentTarget
  drag={x:e.clientX+el.scrollLeft,y:e.clientY+el.scrollTop}
  el.setPointerCapture(e.pointerId)
}
function pan(e) {
  if (!drag || !e.currentTarget.hasPointerCapture(e.pointerId)) return
  e.currentTarget.scrollTo(drag.x-e.clientX,drag.y-e.clientY)
}
function source(p) {
  const f=body.value.files[p.file]
  return f.name+' · 第 '+p.source+(f.pages?' 页':' 章')
}
function url(p) {
  const f=body.value.files[p.file]
  const query={folder:guide.value.folder||undefined}
  return f.pages ? {name:'study-document',params:{documentId:f.id},query:{...query,page:p.source}} :
    {name:'section-read',params:{knowledgeItemId:f.sections[p.source-1]},query}
}
function choose(id){
  askController?.abort()
  selected.value=id
  question.value=answer.value=''
  editing.value=false
}
function toggle(id){
  if(!folded.value.delete(id)) folded.value.add(id)
}
async function run(){
  if(running.value) return
  running.value=true
  error.value=''
  controller=new AbortController()
  try {await generate(guide.value,controller.signal,s=>status.value=s)}
  catch(e){if(!controller.signal.aborted)error.value=issue(e)}
  finally{running.value=false;status.value=''}
}
async function edit(){
  const p=point.value
  const old=p.detail
  saving.value=true
  p.detail=draft.value
  try {await saveGuide(guide.value);editing.value=false}
  catch(e){p.detail=old;error.value=issue(e)}
  finally{saving.value=false}
}
async function ask(){
  if(!question.value.trim()||asking.value)return
  asking.value=true
  answer.value=''
  askController=new AbortController()
  try {answer.value=await analyze('ask',JSON.stringify({point:point.value,question:question.value}),'',askController.signal)}
  catch(e){if(!askController.signal.aborted)answer.value=issue(e)}
  finally{asking.value=false}
}
let disposed=false
onMounted(async()=>{
  try {
    const id=route.params.guideId
    guide.value=await fetchGuide(id)
    view.value=['map','notes'].includes(route.query.view) ? route.query.view : body.value.view
    if(!disposed && requestedStarts.delete(id) && !guide.value.complete) await run()
  }catch(e){error.value=issue(e)}
})
onBeforeUnmount(()=>{disposed=true;controller?.abort();askController?.abort()})
</script>
<template>
  <main class="guide">
    <header>
      <BackLink to="/materials"/>
      <strong>{{ guide?.title || '复习资料' }}</strong>
      <nav><button v-for="(name,key) in tabs" :key="key" :aria-pressed="view===key" @click="view=key">{{ name }}</button></nav>
    </header>
    <p v-if="error" role="alert">{{ error }}</p>
    <template v-if="guide">
      <section v-if="!guide.complete" class="task">
        <strong>{{ status || '已暂停 · 从上次保存的位置继续' }}</strong>
        <progress :value="done" :max="body.files.length"/>
        <span>{{ done }} / {{ body.files.length }} 份 · {{ body.points.length }} 个知识点</span>
        <button v-if="running" @click="controller.abort()">暂停生成</button>
        <button v-else @click="run">继续生成</button>
        <small>完成每批后自动保存，离开本页会暂停。继续会调用模型，未保存的批次需重新处理。</small>
      </section>
      <details class="coverage">
        <summary>{{ body.files.length }} 份来源 · {{ body.points.length }} 个知识点 · {{ body.links.length }} 组关联
          {{ body.files.some(f=>f.missing.length)?' · 有批次未提取到内容':'' }}</summary>
        <p>{{ body.instruction }}</p>
        <div v-for="file in body.files" :key="file.id">{{ file.name }} · 已分析 {{ file.analyzed }}/{{ file.pages || file.sections.length }} {{ file.pages?'页':'章' }}
          <span v-if="file.missing.length"> · 未提取到要点的范围 {{ file.missing.join('、') }}</span>
        </div>
      </details>
      <div v-if="body.points.length" class="tools">
        <input v-model="query" type="search" aria-label="搜索知识点" placeholder="搜索知识点、例题或文件">
        <select v-model="filter" aria-label="筛选重点"><option v-for="tag in ['全部',...tags]" :key="tag">{{ tag }}</option></select>
        <template v-if="view==='map'">
          <button @click="zoom=Math.max(.55,zoom-.1)" aria-label="缩小导图">−</button>
          <button @click="zoom=1">{{ Math.round(zoom*100) }}%</button>
          <button @click="zoom=Math.min(2,zoom+.1)" aria-label="放大导图">＋</button>
          <button @click="folded=folded.size?new Set():new Set(branches.map(b=>b.file))">{{ folded.size?'展开全部':'收起全部' }}</button>
        </template>
      </div>
      <div v-if="body.points.length" class="workspace">
        <div class="paper" @pointerdown="beginDrag" @pointermove="pan" @lostpointercapture="drag=null">
          <p v-if="!visible.length">没有匹配的知识点</p>
          <div v-else-if="view==='map'" class="tree" :style="{zoom}">
            <strong class="root">{{ guide.title }}</strong>
            <ul><li v-for="(b,i) in branches" :key="b.file" :style="{'--tone':['#278876','#597aca','#ba7632','#a05691'][i%4]}">
              <button class="branch" :aria-expanded="!folded.has(b.file)" @click="toggle(b.file)">{{ body.files[b.file].name }} {{ folded.has(b.file)?'+':'−' }}</button>
              <ul v-if="!folded.has(b.file)"><li v-for="[topic,ids] in b.topics" :key="topic">
                <button class="branch" @click="toggle(b.file+':'+topic)">{{ topic }}</button>
                <ul v-if="!folded.has(b.file+':'+topic)"><li v-for="id in ids" :key="id">
                  <button class="leaf" :aria-pressed="selected===id" @click="choose(id)">
                    <b v-if="exerciseMarks.has(id)" class="repeat">{{ symbols[exerciseMarks.get(id)] }} {{ exerciseMarks.get(id) }} · </b>
                    <b :title="body.points[id].tag">{{ symbols[body.points[id].tag] }}</b> {{ body.points[id].title }}
                  </button>
                </li></ul>
              </li></ul>
            </li></ul>
          </div>
          <article v-else-if="view==='notes'">
            <section v-for="id in visible" :key="id">
              <small>{{ body.points[id].topic }} · {{ body.points[id].tag }}</small>
              <h3>{{ body.points[id].title }}</h3>
              <DocumentAnnotationAnswer :text="body.points[id].detail"/>
              <RouterLink :to="url(body.points[id])">{{ source(body.points[id]) }}</RouterLink>
              <button @click="choose(id)">查看与追问</button>
            </section>
          </article>
          <article v-else>
            <h3>重复题型与跨章节联系</h3>
            <p v-if="!relations.length">当前范围未发现可确认的关联</p>
            <section v-for="(l,i) in relations" :key="i"><b>{{ symbols[l.kind] }} {{ l.kind }}</b>
              <p>{{ l.reason }}</p><button v-for="id in l.ids" :key="id" @click="choose(id)">{{ body.points[id].title }} · {{ source(body.points[id]) }}</button>
            </section>
            <h3>复习清单</h3>
            <button v-for="id in visible.filter(id=>body.points[id].tag!=='普通')" :key="id" @click="choose(id)">
              {{ symbols[body.points[id].tag] }} {{ body.points[id].tag }} · {{ body.points[id].title }}
            </button>
          </article>
        </div>
        <aside v-if="point">
          <button style="float:right" @click="choose(null)">关闭</button>
          <small>{{ point.topic }} · {{ point.tag }}</small><h2>{{ point.title }}</h2>
          <template v-if="editing">
            <textarea v-model="draft" rows="7" maxlength="6000" aria-label="知识点内容"/>
            <button :disabled="saving||!draft.trim()" @click="edit">保存修改</button><button @click="editing=false">取消</button>
          </template>
          <template v-else>
            <DocumentAnnotationAnswer :text="point.detail"/>
            <button v-if="guide.complete" @click="draft=point.detail;editing=true">编辑说明</button>
          </template>
          <p v-if="point.exercise">例题 · {{ point.exercise }}</p>
          <blockquote v-if="point.evidence">{{ point.evidence }}</blockquote>
          <RouterLink :to="url(point)">{{ source(point) }} ↗</RouterLink>
          <form @submit.prevent="ask">
            <textarea v-model="question" rows="3" placeholder="针对这个知识点继续追问…" maxlength="1000"/>
            <button :disabled="asking||!question.trim()">{{ asking?'思考中…':'发送追问' }}</button>
          </form>
          <DocumentAnnotationAnswer v-if="answer" :text="answer"/>
        </aside>
      </div>
    </template>
  </main>
</template>
<style scoped>
.guide{height:100%;display:flex;flex-direction:column;--line:rgb(var(--ui-edge)/.14);color:var(--ui-ink);background:var(--ui-surface);font-size:14px}
header,nav,.tools,.task{display:flex;align-items:center;flex-wrap:wrap;gap:8px}
header,.tools,.task,.coverage,[role=alert]{padding:12px 22px;border-bottom:1px solid var(--line)}
header strong{font-size:18px;margin-right:auto}
button,input,select,textarea{font:inherit;color:inherit;border-radius:9px;padding:7px 11px;background:var(--ui-surface);border:1px solid var(--line)}
button,summary{cursor:pointer}
button:hover,button[aria-pressed=true]{color:var(--ui-accent);border-color:currentColor;background:color-mix(in srgb,currentColor 6%,transparent)}
button:disabled{opacity:.45}
small,.coverage{font-size:13px;color:var(--ui-ink-soft);line-height:1.7}
.coverage{max-height:22vh;overflow:auto}
.task small{width:100%}
.task{background:rgb(68 146 160/.08)}
[role=alert]{color:light-dark(#93301b,#ffb29a)}
.workspace{display:flex;flex:1;min-height:0;position:relative}
.paper,aside{overflow:auto;overscroll-behavior:contain}
.paper{flex:1;min-width:0;background:var(--ui-bg)}
.repeat{color:light-dark(#ba3832,#ff9d95)}
.tree{cursor:grab;user-select:none;width:max-content;min-height:100%;padding:48px;display:flex;align-items:center;background:radial-gradient(var(--line) 1px, transparent 1px) 0 0 / 19px 19px}
.root{background:var(--ui-ink);color:var(--ui-surface);font-size:17px;padding:15px;border-radius:15px;max-width:190px}
ul,li{list-style:none;padding:0;margin:0;position:relative}
ul{padding-left:36px}
li{display:flex;align-items:center;padding:5px 0}
li:before,li:after,ul:before{content:'';position:absolute;left:-18px;width:18px;border-left:1px solid var(--line);pointer-events:none}
li:before{top:0;height:50%;border-bottom:1px solid var(--line)}
li:after{top:50%;bottom:0}
li:first-child:before{border-left:none}
li:last-child:after{display:none}
ul:before{top:50%;left:0;border-top:1px solid var(--line)}
.branch,.leaf,.root{overflow-wrap:anywhere;text-align:left;line-height:1.6}
.branch{border-color:var(--tone);background:color-mix(in srgb,var(--tone) 10%,var(--ui-surface));max-width:175px;font-weight:600}
.leaf{max-width:270px;border-left:3px solid var(--tone)}
b{color:light-dark(#af5310,#f6bb72)}
article,aside{line-height:1.8;overflow-wrap:anywhere}
article{max-width:790px;padding:20px 28px 80px;margin:auto}
article section{padding:20px 0;border-bottom:1px solid var(--line)}
article button{margin:5px}
h3,h2{margin:6px 0}
aside{width:min(395px,40%);border-left:1px solid var(--line);padding:20px;background:var(--ui-surface)}
blockquote{margin:16px 0;padding:0 14px;border-left:3px solid var(--line);color:var(--ui-ink-soft)}
a{color:var(--ui-accent)}
textarea{width:100%;resize:vertical;margin-top:14px}
@media(max-width:800px){aside{position:absolute;inset:0;width:100%}.tools,header,.coverage{padding:8px}.tree{padding:14px}.tools input{width:150px}}
</style>
