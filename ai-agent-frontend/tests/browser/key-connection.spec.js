import { test, expect } from '@playwright/test'

for (const mode of ['session', 'browser']) {
  test('独立测试草稿与已保存密钥 · ' + mode, async ({ page, baseURL }) => {
    const requests = []
    const stored = JSON.stringify({ key: 'original', expiresAt: Date.now() + 60000 })
    if (mode === 'browser') {
      await page.addInitScript(value => localStorage.setItem('studyharness.deepseek-key.alice', value), stored)
      await page.setViewportSize({ width: 375, height: 812 })
    }
    // 通过虚拟 HTTPS 域名加载本地页面，所有模型调用都在浏览器内拦截。
    await page.route('https://study.test/**', async route => {
      const request = route.request()
      const path = new URL(request.url()).pathname
      if (!path.startsWith('/api/')) {
        const response = await route.fetch({ url: request.url().replace('https://study.test', baseURL) })
        return route.fulfill({ response })
      }
      if (path === '/api/auth/session') return route.fulfill({ json: { userId: 'alice', username: 'alice', requiresKey: true } })
      if (path === '/api/settings/ai' && request.method() === 'GET') {
        return route.fulfill({ json: { requiresKey: true, configured: mode === 'session', storageMode: mode === 'session' ? mode : '' } })
      }
      if (path.startsWith('/api/settings/ai')) {
        requests.push([path, request.postDataJSON()])
        return route.fulfill({ status: 204 })
      }
      return route.fulfill({ json: {} })
    })
    await page.route('https://api.deepseek.com/**', route => {
      const auth = route.request().headers().authorization
      requests.push(auth)
      if (auth === 'Bearer candidate') return route.fulfill({ status: 402, json: {} })
      return route.fulfill({ json: { choices: [{ message: { content: 'OK' } }] } })
    })
    await page.goto('https://study.test/settings?tab=key')
    const input = page.locator('#deepseek-key')
    await input.fill('candidate')
    await page.getByRole('button', { name: '测试连接' }).click()
    await expect(page.locator('.result')).toContainText(mode === 'browser' ? '余额不足' : '连接成功')
    await page.getByRole('button', { name: '测试已保存的 Key' }).click()
    await expect(page.locator('.connection')).toContainText('连接正常')
    await expect(input).toHaveValue('candidate')
    await input.fill('changed')
    await expect(page.locator('.result')).toBeEmpty()
    if (mode === 'browser') {
      expect(requests).toEqual(['Bearer candidate', 'Bearer original'])
      expect(await page.evaluate(() => localStorage.getItem('studyharness.deepseek-key.alice'))).toBe(stored)
    } else {
      expect(requests).toEqual([
        ['/api/settings/ai/key/test', { target: 'draft', key: 'candidate' }],
        ['/api/settings/ai/key/test', { target: 'session' }]
      ])
    }
  })
}
