import { test, expect } from '@playwright/test'

test('Markdown 在窄屏下保留表格、引用、列表和代码排版', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 640 })
  await page.goto('/')
  const sample = [
    '### 对照', '', '|项目|低级通信|高级通信|', '|---|---|---|',
    '|对用户|不透明|透明|', '', '> 说明', '', '- 列表', '',
    '```', 'x'.repeat(120), '```'
  ].join('\n')
  await page.evaluate(async text => {
    const { renderMarkdown, splitBlocks } = await import('/src/utils/markdown.js')
    const host = document.createElement('section')
    host.id = 'sample'
    host.style.width = '280px'
    document.body.append(host)
    const { mountAnswer } = await import('/tests/browser/mount-answer.js')
    mountAnswer(host, text)
    for (const html of [renderMarkdown(text), ...splitBlocks(text).map(b => b.html)]) {
      const block = document.createElement('div')
      block.className = 'markdown-body'
      block.innerHTML = html
      host.append(block)
    }
  }, sample)
  const root = page.locator('#sample')
  await expect(root.locator('table')).toHaveCount(3)
  await expect(root.locator('td .quote-hit')).toHaveText('不透明')
  for (const cell of await root.locator('td').all()) {
    await expect(cell).toHaveCSS('border-left-style', 'solid')
    await expect(cell).toHaveCSS('padding-left', '10px')
  }
  await expect(root.locator('blockquote').first()).toHaveCSS('border-left-style', 'solid')
  await expect(root.locator('ul').first()).toHaveCSS('padding-left', '22px')
  await expect(root.locator('pre').first()).toHaveCSS('overflow-x', 'auto')
  expect(await root.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
})
