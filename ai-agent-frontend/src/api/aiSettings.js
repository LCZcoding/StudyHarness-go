import request from './request.js'

export const getAISettings = () => request.get('/settings/ai')

export const saveDeepSeekKey = (key) => request.put('/settings/ai/key', { key })

export const removeDeepSeekKey = () => request.delete('/settings/ai/key')
