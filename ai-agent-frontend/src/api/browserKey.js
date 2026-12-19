const deepSeekURL = 'https://api.deepseek.com'
const storagePrefix = 'studyharness.deepseek-key.'
const lifetime = 30 * 24 * 60 * 60 * 1000
let account = ''

export class BrowserKeyError extends Error {}

// 账号 ID 来自已验证的登录或会话响应。登出只停止访问，供同一账号下次继续使用。
export function setBrowserKeyAccount(userId) {
  account = userId || ''
  readBrowserKey()
}

function storageName() {
  if (!account) throw new BrowserKeyError('请重新登录后操作浏览器 Key。')
  return storagePrefix + account
}

function readBrowserKey() {
  if (!account || globalThis.location?.protocol !== 'https:') return null
  try {
    const name = storageName()
    const raw = localStorage.getItem(name)
    if (raw === null) return null
    const record = JSON.parse(raw)
    if (typeof record?.key === 'string' && record.key && Number.isFinite(record.expiresAt) && Date.now() < record.expiresAt) {
      return record
    }
    localStorage.removeItem(name)
  } catch {
    // 隐私模式或浏览器策略可能禁用持久存储，会话模式仍可使用。
  }
  return null
}

export function getBrowserKeyExpiry() {
  return readBrowserKey()?.expiresAt ?? null
}

export function keyAccountHeaders() {
  return { 'X-Study-Settings-Account': account }
}

// 所有带 Key 的浏览器请求只走官方 HTTPS 地址。禁用 Cookie、缓存和自动重定向。
function callDeepSeek(path, key, options = {}) {
  const headers = { Authorization: `Bearer ${key}` }
  if (options.body && !(options.body instanceof FormData)) headers['Content-Type'] = 'application/json'
  return fetch(deepSeekURL + path, {
    ...options, headers, credentials: 'omit', cache: 'no-store', redirect: 'error', referrerPolicy: 'no-referrer'
  })
}

export async function recognizeFile(file, signal) {
  const record = readBrowserKey()
  if (!record) throw new BrowserKeyError('请重新配置浏览器 Key')
  const body = new FormData()
  body.append('purpose','rich_layout_recognition')
  body.append('file',file,'study.pdf')
  const response = await callDeepSeek('/v1/tools/ocr',record.key,{method:'POST',body,signal})
  if (!response.ok) throw new BrowserKeyError('DeepSeek OCR 请求失败（'+response.status+'）')
  return response.json()
}

// 未传入草稿时只读取当前账号的本机 Key，不刷新过期时间。
export async function testBrowserKey(draft) {
  const key = draft === undefined ? readBrowserKey()?.key : draft
  if (location.protocol !== 'https:' || !key || !/^[!-~]{1,512}$/.test(key)) {
    throw new BrowserKeyError('请通过 HTTPS 填写有效的 DeepSeek API Key。')
  }
  const signal = AbortSignal.timeout(15000)
  try {
    const response = await callDeepSeek('/chat/completions', key, {
      method: 'POST', signal,
      body: JSON.stringify({
        model: 'deepseek-flash', messages: [{ role: 'user', content: 'Reply OK' }],
        max_tokens: 8, thinking: { type: 'disabled' }
      })
    })
    if ([401, 403].includes(response.status)) throw new BrowserKeyError('DeepSeek API Key 无效或权限不足，请检查密钥。')
    if (response.status === 402) throw new BrowserKeyError('DeepSeek 账户余额不足，请充值后重试。')
    if (response.status === 429) throw new BrowserKeyError('DeepSeek 请求过于频繁，请稍后重试。')
    if (!response.ok) throw new BrowserKeyError('DeepSeek 服务暂时不可用，请稍后重试。')
    const data = await response.json()
    const content = data?.choices?.[0]?.message?.content
    if (typeof content !== 'string' || !content.trim()) throw new BrowserKeyError('DeepSeek 未返回有效回复，请重试。')
  } catch (e) {
    if (e instanceof BrowserKeyError) throw e
    throw new BrowserKeyError(signal.aborted ? '连接 DeepSeek 超时，请重试。' : '浏览器无法完成测试，请检查网络后重试。')
  }
}

export async function saveBrowserKey(key, clearSessionKey) {
  const name = storageName()
  if (location.protocol !== 'https:' || !/^[!-~]{1,512}$/.test(key)) {
    throw new BrowserKeyError('请通过 HTTPS 填写有效的 DeepSeek API Key。')
  }
  let response
  let models
  try {
    response = await callDeepSeek('/models', key, { signal: AbortSignal.timeout(10000) })
    if (response.ok) models = await response.json()
    else await response.body?.cancel()
  } catch {
    throw new BrowserKeyError('当前浏览器无法连接 DeepSeek 验证 Key，请检查网络后重试。')
  }
  if (response.status === 401 || response.status === 403) {
    throw new BrowserKeyError('DeepSeek API Key 无效或权限不足。')
  }
  if (!response.ok) throw new BrowserKeyError('DeepSeek 暂时无法验证 Key，请稍后重试。')
  if (!Array.isArray(models?.data) || !models.data.some((model) => model.id === 'deepseek-flash')) {
    throw new BrowserKeyError('这把 Key 无法使用 deepseek-flash。')
  }
  if (name !== storageName()) throw new BrowserKeyError('登录账号已变化，请重新操作。')

  const next = JSON.stringify({ key, expiresAt: Date.now() + lifetime })
  let previous
  try {
    previous = localStorage.getItem(name)
    localStorage.setItem(name, next)
  } catch {
    throw new BrowserKeyError('浏览器无法保存 Key，可以改用仅本次会话。')
  }
  try {
    await clearSessionKey?.()
  } catch (error) {
    // 服务端未确认清除临时 Key 时撤销本次本地修改，避免覆盖另一标签页新存的 Key。
    if (localStorage.getItem(name) === next) {
      if (previous === null) localStorage.removeItem(name)
      else localStorage.setItem(name, previous)
    }
    throw error
  }
}

export function removeBrowserKey() {
  const name = storageName()
  try {
    localStorage.removeItem(name)
  } catch {
    throw new BrowserKeyError('浏览器未能清除 Key，请检查本站的存储权限。')
  }
}

const relayError = () => new BrowserKeyError('无法通过当前浏览器连接 DeepSeek，请重试。')

// 一条通道仅用于发起它的学习请求。转回状态码和响应字节，不转发 DeepSeek 请求头或 Cookie。
export async function openBrowserModel(signal) {
  if (!readBrowserKey()) return null
  signal?.throwIfAborted()
  const owner = account
  const controller = new AbortController()
  const socket = new WebSocket(`wss://${location.host}/api/ai/browser-model`)
  const close = () => {
    controller.abort()
    signal?.removeEventListener('abort', close)
    socket.close()
  }
  signal?.addEventListener('abort', close, { once: true })
  socket.addEventListener('close', close, { once: true })

  try {
    return await new Promise((resolve, reject) => {
      const timeout = setTimeout(() => reject(relayError()), 10000)
      let ready = false
      let executing = false
      const fail = () => {
        clearTimeout(timeout)
        reject(signal?.aborted ? signal.reason : relayError())
      }
      socket.addEventListener('close', fail, { once: true })
      socket.addEventListener('error', fail, { once: true })
      socket.addEventListener('message', async (event) => {
        try {
          const message = JSON.parse(event.data)
          if (!ready) {
            if (!/^[a-f0-9]{64}$/.test(message.id)) throw relayError()
            if (message.userId !== owner) {
              reject(new BrowserKeyError('登录账号已变化，请刷新页面后再试。'))
              return
            }
            clearTimeout(timeout)
            ready = true
            resolve({ id: message.id, close })
            return
          }
          if (executing || !message.body || account !== owner) throw relayError()
          executing = true
          const record = readBrowserKey()
          if (!record) {
            socket.send(JSON.stringify({ status: 401 }))
            executing = false
            return
          }
          const response = await callDeepSeek('/chat/completions', record.key, {
            method: 'POST', body: JSON.stringify(message.body), signal: controller.signal
          })
          socket.send(JSON.stringify({ status: response.status }))
          if (response.status === 200) await sendResponse(socket, response.body, controller.signal)
          else void response.body?.cancel().catch(() => {})
          executing = false
        } catch {
          fail()
          close()
        }
      })
    })
  } catch (error) {
    close()
    throw error
  }
}

async function sendResponse(socket, body, signal) {
  const reader = body.getReader()
  try {
    for (;;) {
      const { done, value } = await reader.read()
      if (done) break
      for (let offset = 0; offset < value.length; offset += 32768) {
        // 对慢连接限速，避免 WebSocket 发送队列持续占用浏览器内存。
        while (socket.bufferedAmount > 512 * 1024) {
          signal.throwIfAborted()
          await new Promise((resolve) => setTimeout(resolve, 20))
        }
        signal.throwIfAborted()
        socket.send(value.subarray(offset, offset + 32768))
      }
    }
    signal.throwIfAborted()
    socket.send(new Uint8Array(0))
  } finally {
    reader.releaseLock()
  }
}
