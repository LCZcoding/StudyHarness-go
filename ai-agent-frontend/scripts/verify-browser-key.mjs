import assert from 'node:assert/strict'

const storage = new Map()
globalThis.location = new URL('https://study.test/settings')
globalThis.localStorage = {
  getItem: (name) => storage.get(name) ?? null,
  setItem: (name, value) => storage.set(name, value),
  removeItem: (name) => storage.delete(name)
}
const { BrowserKeyError, getBrowserKeyExpiry, openBrowserModel, removeBrowserKey, saveBrowserKey, setBrowserKeyAccount } =
  await import('../src/api/browserKey.js')

const now = Date.now
const start = now()
Date.now = () => start
let keyUsed
globalThis.fetch = async (url, init) => {
  assert.ok(['https://api.deepseek.com/models', 'https://api.deepseek.com/chat/completions'].includes(url))
  assert.equal(init.credentials, 'omit')
  assert.equal(init.redirect, 'error')
  keyUsed = init.headers.Authorization
  if (keyUsed === 'Bearer invalid') return new Response('', { status: 401 })
  return url.endsWith('/models')
    ? Response.json({ data: [{ id: 'deepseek-flash' }] })
    : new Response('浏览器返回的数据')
}

setBrowserKeyAccount('alice')
assert.equal(getBrowserKeyExpiry(), null)
assert.equal(await openBrowserModel(), null)
let cleared = 0
await saveBrowserKey('mock-alice', async () => { cleared++ })
const expiry = start + 30 * 24 * 60 * 60 * 1000
assert.equal(getBrowserKeyExpiry(), expiry)
assert.equal(cleared, 1)
await assert.rejects(saveBrowserKey('invalid', () => { cleared++ }), BrowserKeyError)
assert.equal(cleared, 1)
await assert.rejects(saveBrowserKey('mock-replacement', () => { throw new Error('session clear failed') }))
assert.equal(JSON.parse(storage.get('studyharness.deepseek-key.alice')).key, 'mock-alice')
setBrowserKeyAccount('bob')
assert.equal(getBrowserKeyExpiry(), null)
await saveBrowserKey('mock-bob')
removeBrowserKey()
assert.equal(await openBrowserModel(), null)
setBrowserKeyAccount('')
assert.equal(getBrowserKeyExpiry(), null)
setBrowserKeyAccount('alice')
assert.equal(getBrowserKeyExpiry(), expiry)

const sent = []
let socket
globalThis.WebSocket = class extends EventTarget {
  bufferedAmount = 0
  closed = false
  constructor(url) {
    super()
    assert.equal(url, 'wss://study.test/api/ai/browser-model')
    socket = this
  }
  send(data) { sent.push(data) }
  close() {
    if (this.closed) return
    this.closed = true
    this.dispatchEvent(new Event('close'))
  }
  receive(json) { this.dispatchEvent(new MessageEvent('message', { data: JSON.stringify(json) })) }
}
const pending = openBrowserModel()
socket.receive({ id: 'a'.repeat(64), userId: 'alice' })
const channel = await pending
socket.receive({ body: { model: 'deepseek-flash' } })
await new Promise((resolve) => setImmediate(resolve))
assert.equal(channel.id, 'a'.repeat(64))
assert.equal(keyUsed, 'Bearer mock-alice')
assert.equal(sent[0], '{"status":200}')
assert.equal(new TextDecoder().decode(sent[1]), '浏览器返回的数据')
assert.equal(sent[2].length, 0)
assert.ok(!sent.some((data) => String(data).includes('mock-alice')))
channel.close()

const mismatched = openBrowserModel()
socket.receive({ id: 'b'.repeat(64), userId: 'bob' })
await assert.rejects(mismatched, /登录账号已变化/)

Date.now = () => expiry
assert.equal(getBrowserKeyExpiry(), null)
assert.equal(storage.has('studyharness.deepseek-key.alice'), false)
assert.equal(await openBrowserModel(), null)
Date.now = now
console.log('浏览器 Key 30 天过期、账号隔离、验证失败保留旧值和直连请求检查通过')
