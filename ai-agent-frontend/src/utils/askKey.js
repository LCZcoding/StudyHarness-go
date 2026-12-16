export function askKey(e, send) {
  if (e.isComposing || e.keyCode === 229 || e.key !== 'Enter' || e.shiftKey) return
  e.preventDefault()
  if (!e.repeat) send()
}
