<template>
  <span ref="host" hidden></span>
  <Teleport to="body">
    <svg class="annotation-links" aria-hidden="true">
      <path v-for="l in lines" :key="l.id" :d="l.d" :class="{active:l.active}" pathLength="1"/>
    </svg>
    <dialog ref="picker" aria-label="选择批注">
      <button v-for="note in choices" :key="note.id" @click="picker.close(); focus(note.id)">{{ note.question }}</button>
      <button @click="picker.close()">取消</button>
    </dialog>
  </Teleport>
</template>
<script setup>
import { ref, onMounted, onUnmounted, nextTick, watch, inject } from 'vue'
import { routeLocationKey } from 'vue-router'
const props=defineProps({tree:Map,expanded:Object})
const emit=defineEmits(['activate'])
const route=inject(routeLocationKey,null)
const host=ref(),picker=ref(),choices=ref([]),lines=ref([])
let root,observer,resize,frame,active,hover,previous
function ids(el){
  if (!el) return []
  const noteIds=el.dataset.notes || el.dataset.hoverNotes
  if(noteIds) return noteIds.split(',').map(Number).filter(id=>props.tree.has(id))
  const parent=el.closest('[data-annotation-id]')?.dataset.annotationId
  const block=el.closest('[data-block-key]')?.dataset.blockKey
  return [...props.tree.values()].filter(n=>n.quote===el.textContent &&
    (parent ? n.parentId===Number(parent) : block && !n.parentId && n.groupKey===block)).map(n=>n.id)
}
const selector='mark.quote-hit,[data-notes]'
function card(id){return root.querySelector('[data-annotation-id="'+Number(id)+'"]')}
function choose(list){
  if(list.length===1) focus(list[0])
  else if(list.length){
    choices.value=list.map(id=>props.tree.get(id))
    picker.value.showModal()
  }
}
async function focus(id,scroll=true){
  let note=props.tree.get(Number(id))
  if(!note)return
  active=note.id
  const parents=[]
  while(note.parentId && parents.length<8){
    parents.push(note.parentId)
    note=props.tree.get(note.parentId)
    if(!note)return
  }
  props.expanded.openAll(parents)
  emit('activate',note)
  await nextTick()
  const target=card(id)
  if(scroll) target?.scrollIntoView({block:'nearest',behavior:matchMedia('(prefers-reduced-motion:reduce)').matches?'auto':'smooth'})
  if(target && !matchMedia('(prefers-reduced-motion:reduce)').matches){
    target.animate([{opacity:.35,transform:'translateY(7px)'},{opacity:1,transform:'translateY(0)',offset:.24,boxShadow:'0 0 0 2px var(--ui-accent)'},{boxShadow:'none'}],{duration:1800})
  }
  schedule()
}
defineExpose({focus,choose})
function click(e){
  const mark=e.target.closest(selector)
  if(mark && getSelection()?.isCollapsed!==false){choose(ids(mark));return}
  const source=e.target.closest('.annotation-card > .card-head')
  if(source){
    const id=Number(source.parentElement.dataset.annotationId)
    const anchor=[...root.querySelectorAll(selector)].find(el=>ids(el).includes(id))
    if(anchor){
      active=id
      anchor.scrollIntoView({block:'nearest',inline:'nearest'})
      schedule()
    }
  }
}
function over(e){
  const el=e.target.closest(selector+', [data-hover-notes], [data-annotation-id]')
  const next=el?.dataset.annotationId ? Number(el.dataset.annotationId) : ids(el)[0]
  if(hover!==next){hover=next;schedule()}
}
function leave(){hover=null;schedule()}
function schedule(){if(!frame) frame=requestAnimationFrame(draw)}
function visible(el,r){
  if(!r.width || r.bottom<0 || r.top>innerHeight || r.right<0 || r.left>innerWidth)return false
  for(let a=el.parentElement;a && a!==root;a=a.parentElement){
    if(a.scrollHeight<=a.clientHeight && a.scrollWidth<=a.clientWidth)continue
    if(getComputedStyle(a).overflow==='visible')continue
    const box=a.getBoundingClientRect()
    if(r.right<box.left || r.left>box.right || r.top>box.bottom || r.bottom<box.top)return false
  }
  return true
}
function draw(){
  frame=0
  const selected=hover||active
  const next=[]
  const seen=new Set()
  const current=selected && card(selected)
  if(previous!==current){
    previous?.classList.remove('linked-card')
    current?.classList.add('linked-card')
    previous=current
  }
  for(const el of root.querySelectorAll(selector)){
    const list=ids(el)
    el.classList.toggle('linked-source',list.includes(selected))
    if(innerWidth<800 || !list.length || el.closest('.page-text'))continue
    for(const id of list){
      if(seen.has(id) || (props.tree.size>6 && selected!==id))continue
      const dest=card(id)?.querySelector('.card-head')
      if(!dest)continue
      const a=el.getBoundingClientRect(), b=dest.getBoundingClientRect()
      if(!visible(el,a)||!visible(dest,b))continue
      const x=a.right,y=a.top+a.height/2,u=b.left-6,v=b.top+b.height/2
      if(u<x && !el.closest('.answer'))continue
      const mid= u>x ? (x+u)/2 : Math.max(x,b.right)+10
      next.push({id,active:id===selected,d:'M'+x+' '+y+' C'+mid+' '+y+' '+mid+' '+v+' '+(u>x?u:b.right)+' '+v})
      seen.add(id)
    }
  }
  lines.value=next
}
function fromSearch(){
  const id=route?.query.annotation
  if(id && props.tree.has(Number(id)))focus(id)
}
watch(()=>route?.query.annotation,fromSearch)
watch(()=>props.tree,(tree,old)=>{
  if(!tree.has(active))active=null
  if(!old?.has(Number(route?.query.annotation)))fromSearch()
  schedule()
})
onMounted(()=>{
  root=host.value.parentElement
  observer=new MutationObserver(schedule)
  observer.observe(root,{childList:true,subtree:true,characterData:true,attributes:true,attributeFilter:['style','hidden']})
  resize=new ResizeObserver(schedule)
  resize.observe(root)
  root.addEventListener('click',click)
  root.addEventListener('pointerover',over)
  root.addEventListener('pointerleave',leave)
  window.addEventListener('scroll',schedule,true)
  window.addEventListener('resize',schedule)
  fromSearch()
  schedule()
})
onUnmounted(()=>{
  observer?.disconnect()
  resize?.disconnect()
  root?.removeEventListener('click',click)
  root?.removeEventListener('pointerover',over)
  root?.removeEventListener('pointerleave',leave)
  window.removeEventListener('scroll',schedule,true)
  window.removeEventListener('resize',schedule)
  cancelAnimationFrame(frame)
})
</script>
<style scoped>
.annotation-links {position:fixed;inset:0;width:100%;height:100%;pointer-events:none;z-index:3;fill:none;stroke:#9296a766;stroke-width:1}
.active {stroke:var(--ui-accent);stroke-width:1.4}
@media(prefers-reduced-motion:no-preference){
.active {stroke-dasharray:1;animation:trace .35s ease-out}
@keyframes trace {from{stroke-dashoffset:1}}
}
dialog {margin:auto;max-width:min(440px,92vw);border:1px solid #8885;border-radius:16px;padding:14px}
button {display:block;text-align:left;width:100%;padding:12px;overflow-wrap:anywhere}
button:hover {background:var(--ui-hover)}
</style>
