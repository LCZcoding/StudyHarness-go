import request from './request.js'

export const list = (limit = 50, offset = 0) =>
  request.get('/notes', { params: offset ? { limit, offset } : { limit } })
export const get = id => request.get(`/notes/${id}`)
export const save = (id, content) => request.put(`/notes/${id}`, { content })
export const fileNote = (id, data) => request.post(`/notes/${id}`, data)
export const organize = (id, data) => request.patch(`/notes/${id}`, data)
export const remove = id => request.delete(`/notes/${id}`)
export const folders = () => request.get('/notes/folders')
export const createFolder = name => request.post('/notes/folders', { name })
export const renameFolder = (id, name) => request.put(`/notes/folders/${id}`, { name })
export const removeFolder = id => request.delete(`/notes/folders/${id}`)
