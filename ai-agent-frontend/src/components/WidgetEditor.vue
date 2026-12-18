<script setup>
import { ref } from 'vue'
import { answerBlocks } from '../utils/widgets.js'
import StudyWidget from './StudyWidget.vue'

const model = defineModel({ type: String })
defineProps({ busy: Boolean })
const parts = ref(answerBlocks(model.value).map((block,id)=>({ ...block,id })))
let next = parts.value.length
function update() {
  model.value = parts.value.map(b=>b.text).filter(Boolean).reduce((s,t)=>
    s + (s && !s.endsWith('\n') && !t.startsWith('\n') ? '\n' : '') + t, '')
}
function move(i,delta) {
  const [item] = parts.value.splice(i,1)
  parts.value.splice(i+delta,0,item)
  update()
}
function remove(i) {
  if (!window.confirm('移除此组件？保存后生效，取消编辑可恢复。')) return
  parts.value.splice(i,1)
  if (!parts.value.length) addText(0)
  update()
}
function addText(i) {
  parts.value.splice(i,0,{type:'text',text:'',id:next++})
}
</script>
<template>
  <fieldset :disabled="busy" class="parts">
    <button v-if="parts[0]?.type==='widget'" type="button" @click="addText(0)">在前面添加文字</button>
    <div v-for="(part,i) in parts" :key="part.id">
      <textarea v-if="part.type==='text'" v-model="part.text" rows="4" :aria-label="'文字段落 '+(i+1)" @input="update"/>
      <template v-else>
        <div inert><StudyWidget :widget="part.widget"/></div>
        <div class="actions">
          <button type="button" :disabled="!i" @click="move(i,-1)">上移</button>
          <button type="button" :disabled="i===parts.length-1" @click="move(i,1)">下移</button>
          <button type="button" @click="remove(i)">移除</button>
          <button v-if="parts[i+1]?.type!=='text'" type="button" @click="addText(i+1)">添加文字</button>
        </div>
      </template>
    </div>
  </fieldset>
</template>
<style scoped>
.parts { border:0; padding:0; margin:0; min-width:0 }
textarea { box-sizing:border-box; width:100%; font:inherit; color:inherit; background:transparent; border:1px solid #8899a888; padding:8px; border-radius:8px; resize:vertical; field-sizing:content }
.actions { display:flex; flex-wrap:wrap; gap:8px; margin-bottom:8px }
button { font:inherit; color:inherit; background:transparent; border:1px solid #8899a888; border-radius:6px; cursor:pointer; padding:3px 7px }
button:disabled { opacity:.4 }
</style>
