import request from './request.js'

const path = '/material-folders'

export const listMaterialFolders = () => request.get(path)
export const createMaterialFolder = (name) => request.post(path, { name })
export const renameMaterialFolder = (id, name) => request.patch(`${path}/${id}`, { name })
