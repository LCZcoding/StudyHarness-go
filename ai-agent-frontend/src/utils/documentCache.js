const databaseName = 'studyharness-document-cache'
const channelName = 'studyharness-document-events'
let opening

function open() {
  if (!opening) {
    opening = new Promise((resolve, reject) => {
      const request = indexedDB.open(databaseName, 1)
      request.onupgradeneeded = () => {
        const db = request.result
        db.createObjectStore('files')
        const entries = db.createObjectStore('entries', { keyPath: ['account', 'id'] })
        entries.createIndex('account', 'account')
      }
      request.onsuccess = () => {
        const db = request.result
        db.onversionchange = () => { db.close(); opening = undefined }
        resolve(db)
      }
      request.onerror = () => reject(request.error)
    }).catch(error => {
      opening = undefined
      throw error
    })
  }
  return opening
}

async function read(store, query) {
  const db = await open()
  return new Promise((resolve, reject) => {
    const request = query(db.transaction(store).objectStore(store))
    request.onsuccess = () => resolve(request.result)
    request.onerror = () => reject(request.error)
  })
}

async function update(callback) {
  const db = await open()
  return new Promise((resolve, reject) => {
    // 文件与占用信息同批提交。浏览器配额不足时两者都不写入。
    const tx = db.transaction(['files', 'entries'], 'readwrite')
    tx.oncomplete = resolve
    tx.onabort = () => reject(tx.error || new Error('本地缓存操作中断'))
    try {
      callback(tx.objectStore('files'), tx.objectStore('entries'))
    } catch (error) {
      tx.abort()
      reject(error)
    }
  })
}

export function loadCachedDocument(account, id) {
  if (!account) return null
  return read('files', store => store.get([account, id])).catch(() => null)
}

export function listCachedDocuments(account) {
  return read('entries', store => store.index('account').getAll(account))
}

export async function saveCachedDocument(account, document, blob, canSave) {
  if (!account || !blob.size || !canSave()) return
  let saved = false
  await update((files, entries) => {
    if (!canSave()) return
    files.put(blob, [account, document.id])
    entries.put({ account, id: document.id, name: document.filename, format: document.format, size: blob.size })
    saved = true
  })
  if (saved) announce({ type: 'cache', account })
}

export async function deleteCachedDocument(account, id) {
  await update((files, entries) => {
    files.delete([account, id])
    entries.delete([account, id])
  })
  announce({ type: 'cache', account })
}

function announce(event) {
  if (typeof BroadcastChannel === 'undefined') return
  const channel = new BroadcastChannel(channelName)
  channel.postMessage(event)
  channel.close()
}

export function announceStudyDocumentDeletion(account, documentId) {
  announce({ type: 'document', account, documentId })
}

export function announceKnowledgeDocumentDeletion(account, sectionIds) {
  announce({ type: 'knowledge-document', account, sectionIds })
}

export function watchDocumentEvents(listener) {
  if (typeof BroadcastChannel === 'undefined') return () => {}
  const channel = new BroadcastChannel(channelName)
  channel.onmessage = event => listener(event.data)
  return () => channel.close()
}
