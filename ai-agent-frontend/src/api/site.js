// 串行提交，确保首次收到匿名访客 Cookie 后再上报后续访问。
let visits = Promise.resolve()

export function recordPageView() {
  visits = visits.then(() => fetch('/api/site/visit', {
    method: 'POST',
    keepalive: true,
    signal: AbortSignal.timeout?.(8000)
  })).catch(() => {})
}

export async function getSiteActivity(days) {
  const response = await fetch('/api/site/activity?days=' + days)
  if (response.status === 404) return null
  if (!response.ok) throw new Error('无法读取活跃统计')
  return response.json()
}

export async function getFriendLinks() {
  const response = await fetch('/api/site/links')
  if (!response.ok) throw new Error('无法加载友链')
  return response.json()
}
