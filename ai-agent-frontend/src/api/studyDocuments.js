import request from './request.js'

const root = '/study-documents'

export const listStudyDocuments = () => request.get(root)
export const getStudyDocument = (id) => request.get(root + '/' + id)
export const studyDocumentUrl = (id) => `/api${root}/${id}`
export const studyPdfUrl = (id) => `${studyDocumentUrl(id)}/preview-pdf`
export const studyOriginalUrl = (id) => `${studyDocumentUrl(id)}/file`
export const renameStudyDocument = (id, filename) => request.patch(root + '/' + id, { filename })
export const moveStudyDocument = (id, folderId) => request.patch(`${root}/${id}/folder`, { folderId })
export const deleteStudyDocument = (id) => request.delete(`${root}/${id}`)
export const getStudyPageText = (id, page, signal) =>
  request.get(root + '/' + id + '/pages/' + page + '/text', { signal })

export function importStudyDocument(file, folderId) {
  const form = new FormData()
  form.append('file', file)
  if (folderId) form.append('folderId', folderId)
  return request.post(root, form, { timeout: 180_000 })
}
