import { ref } from 'vue'

const key = 'studyharness.theme'
const system = globalThis.matchMedia?.('(prefers-color-scheme: dark)')
let preference
try { preference = localStorage.getItem(key) } catch { /* storage unavailable */ }
export const dark = ref(false)

function apply() {
  dark.value = preference ? preference === 'dark' : !!system?.matches
  if (typeof document !== 'undefined') {
    document.documentElement.dataset.theme = dark.value ? 'dark' : 'light'
    document.documentElement.style.colorScheme = document.documentElement.dataset.theme
  }
}
apply()
system?.addEventListener('change', apply)

export function toggleTheme() {
  preference = dark.value ? 'light' : 'dark'
  apply()
  try { localStorage.setItem(key, preference) } catch { /* session only */ }
}
