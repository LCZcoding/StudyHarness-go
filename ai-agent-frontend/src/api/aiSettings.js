import request from './request.js'

export const getAISettings = () => request.get('/settings/ai')

export const saveDeepSeekKey = (key, storageMode, forgetRemembered) =>
  request.put('/settings/ai/key', { key, storageMode, forgetRemembered })

export const removeDeepSeekKey = () => request.delete('/settings/ai/key')
