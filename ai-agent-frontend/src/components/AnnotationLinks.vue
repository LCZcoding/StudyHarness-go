<template>
  <span ref="host" hidden></span>
  <Teleport to="body">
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
const host=ref(),picker=ref(),choices=ref([])
let root,observer,frame,active,hover,previous
function ids(el){
  if (!el) return []
  const noteIds=el.dataset.notes || el.dataset.hoverNotes
  if(noteIds) return noteIds.split(',').map(Number).filter(id=>props.tree.has(id))
  const source=el.closest('[data-annotation-id]')?.dataset
  const parent=source?.annotationId
  const block=el.closest('[data-block-key]')?.dataset.blockKey
  return [...props.tree.values()].filter(n=>n.quote===el.textContent &&
    (parent ? n.parentId===Number(parent) && (n.parentVersion || 1)===Number(source.version || 1) : block && !n.parentId && n.groupKey===block)).map(n=>n.id)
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
function schedule(){if(!frame) frame=requestAnimationFrame(syncHighlights)}
function syncHighlights(){
  frame=0
  const selected=hover||active
  const current=selected && card(selected)
  if(previous!==current){
    previous?.classList.remove('linked-card')
    current?.classList.add('linked-card')
    previous=current
  }
  for(const el of root.querySelectorAll(selector)){
    el.classList.toggle('linked-source', ids(el).includes(selected))
  }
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
  observer.observe(root,{childList:true,subtree:true,characterData:true})
  root.addEventListener('click',click)
  root.addEventListener('pointerover',over)
  root.addEventListener('pointerleave',leave)
  fromSearch()
  schedule()
})
onUnmounted(()=>{
  observer?.disconnect()
  root?.removeEventListener('click',click)
  root?.removeEventListener('pointerover',over)
  root?.removeEventListener('pointerleave',leave)
  cancelAnimationFrame(frame)
})
</script>
<style scoped>
dialog {margin:auto;max-width:min(440px,92vw);border:1px solid #8885;border-radius:16px;padding:14px}
button {display:block;text-align:left;width:100%;padding:12px;overflow-wrap:anywhere}
button:hover {background:var(--ui-hover)}
</style>
