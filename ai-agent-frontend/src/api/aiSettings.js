import request from './request.js'
import { getBrowserKeyExpiry, keyAccountHeaders, removeBrowserKey, saveBrowserKey, testBrowserKey } from './browserKey.js'

export async function testDeepSeekKey(mode, draft) {
  const headers = keyAccountHeaders()
  if (mode === 'browser') {
    await request.get('/settings/ai', { headers })
    if (headers['X-Study-Settings-Account'] !== keyAccountHeaders()['X-Study-Settings-Account']) {
      throw new Error('Account changed')
    }
    return testBrowserKey(draft)
  }
  const body = draft === undefined ? { target: 'session' } : { target: 'draft', key: draft }
  await request.post('/settings/ai/key/test', body, { headers, timeout: 20000 })
}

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
