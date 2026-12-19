<script setup>
import {useGuideMap} from '../utils/useGuideMap.js'
import {currentUserId} from '../stores/auth.js'
import {computed,ref,onMounted,onBeforeUnmount,nextTick,watch} from 'vue'
import {useRoute} from 'vue-router'
import {fetchGuide,generate,requestedStarts,analyze,saveGuide,tags} from '../utils/studyGuide.js'
import DocumentAnnotationAnswer from '../components/DocumentAnnotationAnswer.vue'
import FolderLabel from '../components/FolderLabel.vue'
import BackLink from '../components/BackLink.vue'

const route=useRoute()
const guide=ref(),view=ref('map'),status=ref(''),error=ref(''),running=ref(false)
const query=ref(''),filter=ref('全部'),selected=ref(null)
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
  for (const id of [...visible.value].sort((a,b)=>body.value.points[a].source-body.value.points[b].source)) {
    const p=body.value.points[id]
    if(!files.has(p.file)) files.set(p.file,new Map())
    const topics=files.get(p.file)
    if(!topics.has(p.topic || "本章要点")) topics.set(p.topic || "本章要点",[])
    topics.get(p.topic || "本章要点").push(id)
  }
  return [...files].map(([file,topics])=>({
    file,topics:[...topics],count:[...topics.values()].reduce((n,ids)=>n+ids.length,0)
  })).sort((a,b)=>body.value.files[a.file].name.localeCompare(body.value.files[b.file].name,'zh-CN',{numeric:true}))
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
const paper=ref(null),tree=ref(null),full=ref(false),target=ref(null)
const {zoom,transform,center,scale,locate,offset,events}=useGuideMap(paper,tree)
const expanded=ref({notes:new Set(),map:new Set()})
const matches=ref(null)
const opened=computed(()=>matches.value || expanded.value[view.value])
const keys=computed(()=>branches.value.flatMap(b=>[b.file,...b.topics.map(([t])=>b.file+':'+t)]))
const allOpen=computed(()=>keys.value.every(k=>opened.value?.has(k)))
const storageKey='guide-folders:'+currentUserId.value+':'+route.params.guideId
let scroll=0
function remember() {
  if (!guide.value) return
  if (view.value==='notes' && !matches.value && paper.value) scroll=paper.value.scrollTop
  try {
    sessionStorage.setItem(storageKey,JSON.stringify({notes:[...expanded.value.notes],map:[...expanded.value.map],scroll}))
  } catch { /* Storage is optional. */ }
}
function restore() {
  try {
    const saved=JSON.parse(sessionStorage.getItem(storageKey))
    if (!saved) return
    expanded.value={notes:new Set(saved.notes),map:new Set(saved.map)}
    scroll=saved.scroll

  } catch { /* Ignore unavailable storage. */ }
}
watch([query,filter],async()=>{
  remember()
  matches.value=query.value.trim() || filter.value!=='全部' ? new Set(keys.value) : null
  await nextTick()
  if (view.value==='map') center(true)
  else if (paper.value) paper.value.scrollTop=matches.value ? 0 : scroll
})
function switchView(key) {
  if (view.value===key) return
  remember()
  view.value=key
  full.value=false
  nextTick(()=>{ if (paper.value) paper.value.scrollTop=key==='notes' && !matches.value ? scroll : 0 })
}
async function toggle(key,event) {
  const node=event.currentTarget
  const before=node.getBoundingClientRect()
  if (!opened.value.delete(key)) opened.value.add(key)
  remember()
  await nextTick()
  if (tree.value && node.isConnected) {
    const after=node.getBoundingClientRect()
    // Preserve the clicked branch's screen position across a tree reflow.
    offset(before.left-after.left,before.top-after.top)
  }
}
async function toggleAll() {
  const collapse=allOpen.value
  for (const key of keys.value) collapse ? opened.value.delete(key) : opened.value.add(key)
  remember()
  await nextTick()
  if (tree.value) center(true)
  else if (paper.value) paper.value.scrollTop=0
}
async function jump(id,key) {
  const p=body.value.points[id]
  choose(null)
  switchView(key)
  opened.value.add(p.file)
  opened.value.add(p.file+':'+(p.topic || '本章要点'))
  target.value=id
  await nextTick()
  const node=paper.value.querySelector('[data-point="'+id+'"]')
  if (!node) return
  if (tree.value) {
    scale(1)
    locate(node)
  } else node.scrollIntoView({block:'center'})
  node.focus({preventScroll:true})
  remember()
}
function escape(e) { if(e.key==='Escape') full.value=false }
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
    window.addEventListener('keydown',escape)
    window.addEventListener('pagehide',remember)
    const id=route.params.guideId
    const result=await fetchGuide(id)
    restore()
    guide.value=result
    view.value=['map','notes'].includes(route.query.view) ? route.query.view : body.value.view
    await nextTick()
    if (!disposed && view.value==='notes' && paper.value) paper.value.scrollTop=scroll
    if(!disposed && requestedStarts.delete(id) && !guide.value.complete) await run()
  }catch(e){error.value=issue(e)}
})
onBeforeUnmount(()=>{window.removeEventListener('pagehide',remember);remember();window.removeEventListener('keydown',escape);disposed=true;controller?.abort();askController?.abort()})
</script>
<template>
  <main class="guide" :class="{full}">
    <header>
      <BackLink to="/materials"/>
      <strong>{{ guide?.title || '复习资料' }}</strong>
      <nav><button v-for="(name,key) in tabs" :key="key" :aria-pressed="view===key" @click="switchView(key)">{{ name }}</button></nav>
    </header>
    <p v-if="error" role="alert">{{ error }}</p>
    <template v-if="guide">
      <section v-if="!guide.complete || body.comparisonPending" class="task">
        <strong>文件解析</strong>
        <progress aria-label="文件解析" :value="done" :max="body.files.length"/>
        <span>{{ done }} / {{ body.files.length }} 份 · {{ body.points.length }} 个知识点</span>
        <template v-if="done===body.files.length && body.points.length">
          <strong>关联比对</strong>
          <progress aria-label="关联比对" :value="body.compared || 0" :max="body.points.length"/>
          <span>{{ body.compared || 0 }} / {{ body.points.length }} 个知识点</span>
        </template>
        <span v-if="running">{{ status }}</span>
        <button v-if="running" @click="controller.abort()">暂停生成</button>
        <button v-else :disabled="saving || editing" @click="run">{{ guide.complete ? '继续比对' : '继续生成' }}</button>
        <small v-if="guide.complete">讲义和思维导图已生成。{{ running ? '正在补充题型和知识关联。' : '关联比对未完成，可正常阅读和编辑。继续比对只处理剩余知识点，会消耗 Token。' }}</small>
        <small v-else>完成每批后自动保存，离开本页会暂停。继续会调用模型，未保存的批次需重新处理。</small>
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
          <button @click="scale(zoom/1.2)" aria-label="缩小导图">−</button>
          <button @click="scale(1)">{{ Math.round(zoom*100) }}%</button>
          <button @click="scale(zoom*1.2)" aria-label="放大导图">＋</button>
          <button @click="center(true)">适应屏幕</button>
          <button @click="center()">回到中心</button>
          <button @click="full=!full">{{ full?'退出全屏':'全屏' }}</button>
        </template>
        <button v-if="view!=='links' && visible.length" @click="toggleAll">{{ allOpen?'全部收起':'全部展开' }}</button>
      </div>
      <div v-if="body.points.length" class="workspace">
        <div ref="paper" class="paper" :class="{canvas:view==='map'}" v-on="events">
          <p v-if="!visible.length">没有匹配的知识点</p>
          <div v-else-if="view==='map'" ref="tree" class="tree" :style="transform">
            <strong class="root">{{ guide.title }}</strong>
            <ul><li v-for="(b,i) in branches" :key="b.file" :style="{'--tone':['#278876','#597aca','#ba7632','#a05691'][i%4]}">
              <button class="branch" :aria-expanded="opened.has(b.file)" @click="toggle(b.file,$event)">{{ body.files[b.file].name }} {{ !opened.has(b.file)?'+':'−' }}</button>
              <ul v-if="opened.has(b.file)"><li v-for="[topic,ids] in b.topics" :key="topic">
                <button class="branch" :aria-expanded="opened.has(b.file+':'+topic)" @click="toggle(b.file+':'+topic,$event)">{{ topic }}</button>
                <ul v-if="opened.has(b.file+':'+topic)"><li v-for="id in ids" :key="id">
                  <button class="leaf" :data-point="id" :class="{located:target===id}" :aria-pressed="selected===id" @click="choose(id)">
                    <b v-if="exerciseMarks.has(id)" class="repeat">{{ symbols[exerciseMarks.get(id)] }} {{ exerciseMarks.get(id) }} · </b>
                    <b :title="body.points[id].tag">{{ symbols[body.points[id].tag] }}</b> {{ body.points[id].title }}
                  </button>
                </li></ul>
              </li></ul>
            </li></ul>
          </div>
          <article v-else-if="view==='notes'" class="directory">
            <details v-for="b in branches" :key="b.file" class="branch" :open="opened.has(b.file)">
              <summary @click.prevent="toggle(b.file,$event)">
                <FolderLabel unit="个知识点" :name="body.files[b.file].name" :count="b.count"/>
              </summary>
              <template v-if="opened.has(b.file)">
                <details v-for="[topic,ids] in b.topics" :key="topic" class="branch" :open="opened.has(b.file+':'+topic)">
                  <summary @click.prevent="toggle(b.file+':'+topic,$event)">
                    <FolderLabel unit="个知识点" :name="topic" :count="ids.length"/>
                  </summary>
                  <template v-if="opened.has(b.file+':'+topic)">
                    <section v-for="id in ids" :key="id" :data-point="id" tabindex="-1" :class="{located:target===id}">
                      <small>{{ symbols[body.points[id].tag] }} {{ body.points[id].tag }}</small>
                      <h3>{{ body.points[id].title }}</h3>
                      <DocumentAnnotationAnswer :text="body.points[id].detail"/>
                      <RouterLink :to="url(body.points[id])">{{ source(body.points[id]) }}</RouterLink>
                      <button @click="choose(id)">查看与追问</button>
                      <button @click="jump(id,'map')">在导图中查看</button>
                    </section>
                  </template>
                </details>
              </template>
            </details>
          </article>
          <article v-else>
            <h3>重复题型与跨章节联系</h3>
            <p v-if="!relations.length">{{ body.comparisonPending || !guide.complete ? '关联比对尚未完成' : '当前范围未发现可确认的关联' }}</p>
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
          <button v-if="view==='map' && !editing" @click="jump(selected,'notes')">在讲义中查看</button>
          <template v-if="editing">
            <textarea v-model="draft" rows="7" maxlength="6000" aria-label="知识点内容"/>
            <button :disabled="saving||!draft.trim()" @click="edit">保存修改</button><button @click="editing=false">取消</button>
          </template>
          <template v-else>
            <DocumentAnnotationAnswer :text="point.detail"/>
            <button v-if="guide.complete && !running" @click="draft=point.detail;editing=true">编辑说明</button>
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
<style scoped src="../utils/folderRows.css"></style>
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
.guide.full{position:fixed;inset:0;z-index:2000}
.full header,.full .coverage,.full .task{display:none}
.canvas{overflow:clip;touch-action:none;cursor:grab;user-select:none;background:radial-gradient(var(--line) 1px, transparent 1px) 0 0 / 19px 19px}
.canvas:active{cursor:grabbing}
.tree{transform-origin:0 0;width:max-content;padding:32px;display:flex;align-items:center}
.directory{--ink-soft:var(--ui-ink-soft);background:var(--ui-surface);border:1px solid var(--line);border-radius:10px;margin:16px auto;padding:0 16px 16px}
.directory summary{font-weight:600}
.directory>.branch:first-child{border-top:none}
.located{outline:2px solid var(--ui-accent);outline-offset:2px;border-radius:8px}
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
.tree .branch,.leaf,.root{overflow-wrap:anywhere;text-align:left;line-height:1.6}
.tree .branch{border-color:var(--tone);background:color-mix(in srgb,var(--tone) 10%,var(--ui-surface));max-width:175px;font-weight:600}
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
