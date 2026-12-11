import request from './request.js'
import { getBrowserKeyExpiry, keyAccountHeaders, removeBrowserKey, saveBrowserKey } from './browserKey.js'

export async function getAISettings() {
  const settings = await request.get('/settings/ai', { headers: keyAccountHeaders() })
  const expiresAt = settings.requiresKey ? getBrowserKeyExpiry() : null
  if (expiresAt) return { ...settings, configured: true, storageMode: 'browser', expiresAt }
  return settings
}

export async function saveDeepSeekKey(key, storageMode) {
  const headers = keyAccountHeaders()
  if (storageMode === 'browser') return saveBrowserKey(key, () => clearSessionKey(headers))
  await request.put('/settings/ai/key', { key, storageMode: 'session' }, { headers })
  if (getBrowserKeyExpiry()) removeBrowserKey()
}

const clearSessionKey = (headers) => request.delete('/settings/ai/key', { headers })

export async function removeDeepSeekKey(storageMode) {
  const headers = keyAccountHeaders()
  if (storageMode === 'browser') {
    await request.get('/settings/ai', { headers })
    if (keyAccountHeaders()['X-Study-Settings-Account'] === headers['X-Study-Settings-Account']) removeBrowserKey()
    return
  }
  await clearSessionKey(headers)
}
