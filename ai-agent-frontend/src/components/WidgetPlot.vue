<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
const { widget } = defineProps({ widget: Object })
const p = widget.props
const descent = widget.type === 'gradient_descent', pca = widget.type === 'pca'
function limit(value, fallback, min, max) {
  return Number.isFinite(value) ? Math.max(min, Math.min(max, value)) : fallback
}
const initial = limit(p.initialX,5,-6,6)
const maxSteps = Math.round(limit(p.maxIterations,100,1,300))
const defaultValue = pca ? limit(p.angle,0,0,180) : descent ? limit(p.learningRate,.1,.01,1.5) : limit(p.a,1,-3,3)
const value = ref(defaultValue)
const path = ref([initial])
const last = computed(() => path.value.at(-1))
const running = ref(false)
const status = computed(() => {
  if (Math.abs(last.value) < .001) return '已收敛'
  if (Math.abs(last.value) > 100) return '发散，已停止'
  if (path.value.length > maxSteps) return '已达到迭代上限'
  return ''
})
let timer
function pause() {
  clearInterval(timer)
  running.value = false
}
function step() {
  if (!status.value) path.value.push(last.value * (1 - 2 * value.value))
  if (status.value) pause()
}
function toggle() {
  if (running.value) return pause()
  running.value = true
  timer = setInterval(step,400)
}
function restart() {
  pause()
  path.value = [initial]
}
onBeforeUnmount(pause)

const formulas = {
  quadratic: ['a·x²', (x,a)=>a*x*x],
  linear: ['a·x', (x,a)=>a*x],
  sin: ['sin(a·x)', (x,a)=>Math.sin(a*x)],
  sigmoid: ['1 / (1 + exp(−a·x))', (x,a)=>1/(1+Math.exp(-a*x))]
}
const formula = formulas[p.function]
const extent = computed(() => descent ? Math.max(6,...path.value.map(Math.abs)) : 4)
function point(x) {
  const r = extent.value
  const y = descent ? x*x : formula[1](x,value.value)
  return { x:150+140*x/r, y:descent ? 156-144*y/(r*r) : 84-18*y }
}
const curve = computed(() => Array.from({length:241},(_,i)=>{
  const {x,y} = point((i/120-1)*extent.value)
  return x+','+y
}).join(' '))

// Centered pairs keep the mean projection at zero for every orientation.
const samples = [[96,42],[72,59],[55,22],[32,43],[28,-7],[9,16]].flatMap(([x,y])=>[[x,y],[-x,-y]])
const axis = computed(() => {
  const rad = value.value*Math.PI/180
  return { x:Math.cos(rad), y:Math.sin(rad) }
})
const projections = computed(() => samples.map(([x,y])=>{
  const u = axis.value
  const d = x*u.x+y*u.y
  return {x,y,px:d*u.x,py:d*u.y,d}
}))
const variance = computed(()=>projections.value.reduce((sum,q)=>sum+(q.d/20)**2,0)/samples.length)
</script>

<template>
  <template v-if="pca">
    <svg viewBox="-120 -120 240 240" role="img" aria-label="样本和投影点">
      <g transform="scale(1,-1)">
        <line :x1="-115*axis.x" :y1="-115*axis.y" :x2="115*axis.x" :y2="115*axis.y" stroke="var(--accent)" stroke-width="2"/>
        <g v-for="(q,i) in projections" :key="i">
          <line :x1="q.x" :y1="q.y" :x2="q.px" :y2="q.py" stroke="currentColor" stroke-dasharray="3 3" opacity=".4"/>
          <circle :cx="q.x" :cy="q.y" r="3" fill="currentColor"/>
          <circle :cx="q.px" :cy="q.py" r="3" fill="#e18838"/>
        </g>
      </g>
    </svg>
    示例数据 · 橙点为投影 · 方差 {{ variance.toFixed(3) }}
  </template>
  <template v-else>
    <div class="formula">{{ descent ? 'L(x) = x²' : 'y = '+formula[0] }}</div>
    <svg viewBox="0 0 300 174" role="img" aria-label="函数与坐标轴">
      <path v-if="!descent" d="M10 48H290M10 120H290M80 10V156M220 10V156" stroke="currentColor" opacity=".08" stroke-dasharray="3 3"/>
      <path :d="'M10 '+(descent?156:84)+'h280l-5 -3m5 3 -5 3 M150 160V5l-3 5m3 -5 3 5'" fill="none" stroke="currentColor" opacity=".53"/>
      <polyline :points="curve" fill="none" stroke="var(--accent)" stroke-width="2.5"/>
      <g v-if="descent">
        <circle v-for="(x,i) in path" :key="i" :cx="point(x).x" :cy="point(x).y" :r="i===path.length-1?5:3" fill="#e18838" :opacity="i===path.length-1?1:.45"/>
      </g>
      <g fill="currentColor" font-size="11">
        <text x="4" y="170">−{{ +extent.toFixed(1) }}</text>
        <text x="295" y="170" text-anchor="end">{{ +extent.toFixed(1) }} x</text>
        <text x="156" y="13">{{ descent ? +(extent**2).toFixed(1) : 4 }}</text>
      </g>
    </svg>
  </template>
  <label>{{ pca ? '投影角度' : descent ? '学习率' : '参数 a' }} · {{ value }}{{ pca?'°':'' }}
    <input v-model.number="value" type="range" :min="pca?0:descent?.01:-3" :max="pca?180:descent?1.5:3" :step="pca?1:.01" @input="restart">
  </label>
  <div v-if="descent">第 {{ path.length-1 }} 步 · x = {{ +last.toFixed(4) }} · 损失 {{ +(last**2).toFixed(5) }} {{ status }}</div>
  <div class="controls">
    <template v-if="descent">
      <button type="button" :disabled="!!status" @click="toggle">{{ running?'暂停':'开始' }}</button>
      <button type="button" :disabled="running || !!status" @click="step">单步执行</button>
    </template>
    <button type="button" @click="value=defaultValue;restart()">重置</button>
  </div>
</template>

<style scoped>
svg { display:block; width:100%; max-height:260px; overflow:hidden }
label,input { display:block; width:100%; margin:6px 0; accent-color:var(--accent) }
.controls { display:flex; flex-wrap:wrap; gap:6px; margin-top:8px }
</style>
