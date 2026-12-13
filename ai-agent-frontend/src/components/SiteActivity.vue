<template>
  <section v-if="activity" class="activity" aria-labelledby="activity-title">
    <header>
      <h2 id="activity-title">站点活跃统计</h2>
      <select v-model.number="days" aria-label="统计周期" @change="load">
        <option :value="7">最近 7 天</option>
        <option :value="30">最近 30 天</option>
      </select>
    </header>
    <dl>
      <div><dt>独立访客 UV</dt><dd>{{ activity.uv.toLocaleString() }}</dd></div>
      <div><dt>页面访问 PV</dt><dd>{{ activity.pv.toLocaleString() }}</dd></div>
    </dl>
    <p>按浏览器去重，日期使用北京时间。</p>
    <p v-if="error" role="status">{{ error }}</p>
    <details>
      <summary>查看每日明细</summary>
      <table aria-label="每日访问统计">
        <thead><tr><th scope="col">日期</th><th scope="col">UV</th><th scope="col">PV</th></tr></thead>
        <tbody>
          <tr v-for="day in activity.daily" :key="day.date">
            <th scope="row">{{ day.date }}</th><td>{{ day.uv }}</td><td>{{ day.pv }}</td>
          </tr>
        </tbody>
      </table>
    </details>
  </section>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { getSiteActivity } from '../api/site.js'

const days = ref(7)
const activity = ref(null)
const error = ref('')
let loadVersion = 0

async function load() {
  const version = ++loadVersion
  error.value = ''
  try {
    const result = await getSiteActivity(days.value)
    if (version === loadVersion) activity.value = result
  } catch {
    if (version === loadVersion) error.value = '无法读取活跃统计，请稍后重试。'
  }
}

onMounted(load)
</script>

<style scoped>
.activity { margin-top: 16px; padding: 20px; border: 1px solid light-dark(#dfdfdb, #404550); border-radius: 12px; background: var(--ui-surface); }
header { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px; }
h2 { margin: 0; font-size: 18px; }
select { padding: 6px; font: inherit; }
dl { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); margin: 16px 0 8px; gap: 12px; }
dl div { padding: 12px; border-top: 2px solid light-dark(#4d5d50, #b8bfcc); }
dt, p { color: light-dark(#535750, #b8bfcc); font-size: 13px; }
dd { margin: 4px 0 0; font-size: 25px; font-variant-numeric: tabular-nums; }
summary { cursor: pointer; }
table { width: 100%; margin-top: 8px; border-collapse: collapse; font-size: 13px; text-align: right; }
th:first-child { text-align: left; }
th, td { padding: 6px 0; border-top: 1px solid light-dark(#e9e9e7, #262932); }
</style>
