import { ref, watch } from 'vue'
import request from '../api/request.js'
import { currentUserId } from '../stores/auth.js'

export const readingTimes = ref({})
let owner = ''
export async function loadTimes() {
  const account = currentUserId.value
  if (account !== owner) {
    readingTimes.value = {}
    owner = account
  }
  try {
    const totals = await request.get('/reading-times')
    if (account !== currentUserId.value) return
    for (const [id,n] of Object.entries(totals)) {
      readingTimes.value[id] = Math.max(n, readingTimes.value[id] || 0)
    }
  } catch { /* Reading remains available offline. */ }
}

export function duration(id) {
  const n = readingTimes.value[id] || 0
  if (!n) return '未计时'
  if (n < 60) return n + ' 秒'
  return (n >= 3600 ? Math.floor(n/3600)+' 小时 ' : '') + Math.floor(n%3600/60)+' 分'
}

export function useReadingTime(getID, kind) {
  watch([getID,currentUserId], ([id,account],_,cleanup) => {
    if (!id || !account) return
    void loadTimes()
    let last = null, pending = 0, away = false, unsent = 0
    function tick(flush = false) {
      const now = performance.now()
      if (last !== null) pending += Math.min(10000,now-last)
      last = !away && document.visibilityState === 'visible' && document.hasFocus() ? now : null
      if (account !== currentUserId.value) return
      const elapsed = Math.floor(pending/1000)
      pending -= elapsed*1000
      if (elapsed) {
        unsent += elapsed
        readingTimes.value[id] = (readingTimes.value[id] || 0) + elapsed
      }
      if (!unsent || (!flush && unsent < 30 && last !== null)) return
      const seconds = unsent
      unsent = 0
      fetch('/api/reading-times', {
        method:'POST', credentials:'same-origin', keepalive:true,
        headers:{'Content-Type':'application/json'},
        body:JSON.stringify({id,kind,account,seconds})
      }).then(async response=>{
        if (!response.ok) return
        const total = await response.json()
        if (currentUserId.value === account && Number.isFinite(total)) {
          readingTimes.value[id] = Math.max(total,readingTimes.value[id] || 0)
        }
      }).catch(()=>{})
    }
    function change(e) {
      if (e.type==='pagehide' || e.type==='blur') away=true
      if (e.type==='pageshow' || e.type==='focus') away=false
      tick(true)
    }
    const events = ['focus','blur','pagehide','pageshow']
    events.forEach(e=>window.addEventListener(e,change))
    document.addEventListener('visibilitychange',change)
    const timer=setInterval(()=>tick(),1000)
    tick()
    cleanup(()=>{
      clearInterval(timer)
      events.forEach(e=>window.removeEventListener(e,change))
      document.removeEventListener('visibilitychange',change)
      tick(true)
    })
  },{immediate:true})
}
