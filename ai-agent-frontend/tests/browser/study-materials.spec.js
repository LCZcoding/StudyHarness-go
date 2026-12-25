import { test, expect } from '@playwright/test'

const filename = '期末复习.pdf'
const pdfID = '1a8ed545-b5b3-458e-a731-474583afd709'
const sectionID = 'df7ce425-1c69-429f-8d65-12e15e684d26'
const pdf = { id: pdfID, filename, format: 'PDF', pageCount: 1, folderId: '' }
const markdown = '# 公式复习\n\n内联 $E=mc^2$，也可用 \\(x^2\\)。\n\n' +
  '$$\n\\frac{1}{2}\n$$\n\n\\[\n\\sum_{n=1}^{3} n\n\\]\n\n`$literal$`'
const friendURL = 'https://www.bitfoundrynest.xyz/notes'

test('资料列表超时时保留已加载资料，重试成功后才显示完整数量', async ({ page }) => {
  const state = await stubSite(page)
  state.folders = [{ id: 'ml', name: '机器学习' }]
  let reads = 0
  await page.route('/api/knowledge-items', route => {
    if (++reads <= 2) return route.fulfill({ status: 500, json: { message: '服务异常' } })
    return route.fulfill({ json: [{
      documentId: sectionID, folderId: 'ml', docTitle: '梯度下降', sectionCount: 1, passedCount: 0,
      sections: [{ knowledgeItemId: sectionID, title: '梯度下降', sectionNo: 1, chars: 20 }]
    }] })
  })
  await page.goto('/materials')
  await expect(page.getByRole('alert')).toContainText('章节资料未能加载')
  expect(reads).toBe(2)
  const folder = page.locator('[data-folder="ml"]')
  await expect(folder).toContainText('数量待确认')
  await expect(folder).not.toContainText('暂无资料')
  await expect(page.locator('[data-folder="root"]')).toContainText('已加载 1 份')
  await page.getByRole('button', { name: '重新加载失败项' }).click()
  await expect(folder.locator('summary small')).toHaveText('1 份')
  await expect(page.getByRole('alert')).toHaveCount(0)
  expect(reads).toBe(3)
})

const widget = (type, props = {}) => '```study-widget\n' + JSON.stringify({ version: 1, type, props }) + '\n```'

test('聊天交互组件支持五种操作并隔离错误配置', async ({ page }) => {
  await stubSite(page)
  const content = [
    '先试试', widget('quiz', { question:'选乙', options:['甲','乙'], answer:1 }),
    widget('flashcard', { front:'正面', back:'背面' }),
    widget('function_plot', { function:'sin' }), widget('gradient_descent'), widget('pca'),
    widget('quiz'), '```study-widget\n{"version":1,"type":"quiz","question":"顶层题干","options":["是","否"],"answer":0}\n```', '后续文字'
  ].join('\n\n')
  await page.route('/api/conversations/demo/messages', route => route.fulfill({ json: { messages: [] } }))
  await page.route('/api/ai/chat/stream', route => route.fulfill({
    contentType:'text/event-stream',
    body: [content.slice(0,30),content.slice(30)].map(text=>'event: delta\ndata: '+JSON.stringify({text})+'\n\n').join('')+
      'event: done\ndata: {"messageId":42}\n\n'
  }))
  await page.goto('/guide/demo')
  await page.locator('.chat-room textarea').fill('来个实验')
  await page.getByRole('button', { name:'发送', exact:true }).click()
  await expect(page.locator('.study-widget')).toHaveCount(7)
  await expect(page.getByText('顶层题干')).toBeVisible()
  await page.getByText('B · 乙').click()
  await page.getByText('提交答案').first().click()
  await expect(page.getByText(/回答正确/)).toBeVisible()
  await page.locator('.flip').click()
  await expect(page.locator('.flip')).toContainText('背面')
  await page.getByText('单步执行').click()
  await expect(page.getByText(/第 1 步 · x = 4/)).toBeVisible()
  const curve = page.locator('.study-widget polyline').first()
  const initial = await curve.getAttribute('points')
  await page.getByRole('slider').first().press('ArrowRight')
  await expect(curve).not.toHaveAttribute('points',initial)
  await page.getByRole('slider').last().press('ArrowRight')
  await expect(page.getByText(/投影角度/)).toContainText('1°')
  await expect(page.getByText(/组件配置不完整/)).toBeVisible()
  await expect(page.getByText('后续文字')).toBeVisible()
})

test('批注交互组件分块编辑、取消、移动、保存与追问', async ({ page }) => {
  await stubSite(page)
  const raw = widget('flashcard',{front:'正面',back:'背面'})
  const root = { id:1, blockKey:'p-1-v',quote:'整页图像',question:'问题',answer:'前文\n\n'+raw+'\n\n后文' }
  const child = { ...root,id:2,parentId:1,quote:'前文',answer:widget('pca') }
  await page.route('**/annotations?**', route => route.fulfill({json:[root,child]}))
  await page.route('**/annotations/1', route => {
    root.answer = route.request().postDataJSON().answer
    return route.fulfill({json:root})
  })
  await page.goto('/materials')
  await page.getByRole('link',{name:'开始阅读源文件'}).click()
  const card = page.locator('[data-annotation-id="1"]')
  const click = text=>card.getByText(text,{exact:true}).click()
  await click('编辑')
  await expect(card.locator('textarea')).toHaveCount(2)
  page.once('dialog', d=>d.accept())
  await click('移除')
  await expect(card.locator('.study-widget')).toHaveCount(0)
  await click('取消')
  await expect(card.locator('.flip')).toBeVisible()
  await click('编辑')
  await card.locator('textarea').first().fill('修改前文')
  await click('上移')
  await click('保存')
  await expect(card.locator('.answer')).toContainText('修改前文')
  expect(root.answer).toContain(raw+'\n修改前文')
  await expect(card.locator('mark')).toHaveText('前文')
  await card.getByText(/展开/).click()
  await expect(page.locator('[data-annotation-id="2"] input[type=range]')).toBeVisible()
  await card.locator('mark').evaluate(el=>{
    window.getSelection().selectAllChildren(el)
    el.dispatchEvent(new PointerEvent('pointerup',{bubbles:true}))
  })
  await expect(page.locator('.follow-up-ask')).toBeVisible()
})

function samplePDF(twoPages = false) {
  const content = 'BT /F1 20 Tf 30 720 Td (Study materials) Tj ET\n'
  const objects = [
    '<< /Type /Catalog /Pages 2 0 R >>',
    twoPages ? '<< /Type /Pages /Kids [3 0 R 6 0 R] /Count 2 >>' : '<< /Type /Pages /Kids [3 0 R] /Count 1 >>',
    '<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>',
    '<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>',
    `<< /Length ${content.length} >>\nstream\n${content}endstream`
  ]
  if (twoPages) objects.push(objects[2].replace('595 842', '1280 800'))
  let body = '%PDF-1.4\n'
  const offsets = ['0000000000 65535 f \n']
  for (const [index, object] of objects.entries()) {
    offsets.push(String(body.length).padStart(10, '0') + ' 00000 n \n')
    body += `${index + 1} 0 obj\n${object}\nendobj\n`
  }
  const xref = body.length
  body += `xref\n0 ${offsets.length}\n${offsets.join('')}trailer\n<< /Size ${offsets.length} /Root 1 0 R >>\nstartxref\n${xref}\n%%EOF\n`
  return Buffer.from(body)
}

async function stubSite(page) {
  const state = { user: 'alice', original: true, downloads: 0, visits: 0, uploaded: null, chapterDeletes: 0 }
  await page.route('/api/**', async route => {
    const path = new URL(route.request().url()).pathname
    const method = route.request().method()
    const reply = json => route.fulfill({ json })
    switch (path) {
      case '/api/auth/logout':
        state.user = null
        return route.fulfill({ status: 204 })
      case '/api/auth/login':
        state.user = 'alice'
        return reply({ userId: state.user, username: state.user })
      case '/api/conversations':
        return reply({ conversations: [] })
      case '/api/auth/session':
        if (!state.user) return route.fulfill({ status: 401 })
        return reply({ userId: state.user, username: state.user, requiresKey: true })
      case '/api/settings/ai':
        return reply({ requiresKey: true, configured: false })
      case '/api/site/links':
        return reply([{ name: 'Notes 学习笔记站', url: friendURL }])
      case '/api/site/visit':
        state.visits++
        return route.fulfill({ status: 204 })
      case '/api/site/activity':
        return reply({ uv: 3, pv: 8, daily: [{ date: '2026-12-12', uv: 3, pv: 8 }] })
      case '/api/study-guides':
        return reply([])
      case '/api/reading-times':
        return reply({})
      case '/api/material-folders':
        return reply(state.folders || [])
      case '/api/annotations':
        return reply([])
      case '/api/study-documents':
        return reply(state.original ? state.documents || [pdf] : [])
      case '/api/study-documents/' + pdf.id:
        if (method === 'DELETE') {
          state.original = false
          return route.fulfill({ status: 204 })
        }
        return state.original ? reply(pdf) : route.fulfill({ status: 404 })
      case '/api/study-documents/' + pdf.id + '/preview-pdf':
        state.downloads++
        return route.fulfill({ body: samplePDF(), contentType: 'application/pdf' })
      case '/api/knowledge-items':
        if (method === 'POST') {
          state.uploaded = route.request().postDataJSON()
          return route.fulfill({ status: 201, json: { sections: [{ knowledgeItemId: sectionID }] } })
        }
        return reply(state.uploaded ? [{
          documentId: sectionID, docTitle: '公式复习', sectionCount: 1, passedCount: 0,
          sections: [{ knowledgeItemId: sectionID, title: '公式复习', sectionNo: 1, chars: markdown.length }]
        }] : [])
      case '/api/knowledge-items/' + sectionID:
        return state.uploaded ? reply({
          knowledgeItemId: sectionID, title: '公式复习', docTitle: '公式复习', content: state.uploaded.content,
          chars: markdown.length, sectionNo: 1
        }) : route.fulfill({ status: 403 })
      case '/api/knowledge-items/documents/' + sectionID:
        if (method !== 'DELETE') return route.fulfill({ status: 405 })
        state.chapterDeletes++
        state.uploaded = null
        return route.fulfill({ status: 204 })
      default:
        return route.fulfill({ status: 404 })
    }
  })
  return state
}

test('文件阅读时长只累计前台时间，失焦上报并在列表展示', async ({page})=>{
  await stubSite(page)
  let seconds=0
  await page.route('/api/reading-times',route=>{
    if (route.request().method()==='POST'){
      const data=route.request().postDataJSON()
      expect(data).toMatchObject({account:'alice',kind:'study',id:pdfID})
      seconds+=data.seconds
      return route.fulfill({json:seconds})
    }
    return route.fulfill({json:{[pdfID]:seconds}})
  })
  await page.clock.install()
  await page.goto('/materials/documents/'+pdfID)
  await expect(page.locator('.sheet canvas')).toBeVisible()
  await page.clock.runFor(3200)
  await page.evaluate(()=>window.dispatchEvent(new Event('blur')))
  await expect.poll(()=>seconds).toBeGreaterThanOrEqual(3)
  const first=seconds
  await page.clock.runFor(45000)
  expect(seconds).toBe(first)
  await page.evaluate(()=>window.dispatchEvent(new Event('focus')))
  await page.clock.runFor(2200)
  await page.evaluate(()=>window.dispatchEvent(new Event('blur')))
  await expect.poll(()=>seconds).toBeGreaterThanOrEqual(first+2)
  expect(seconds).toBeLessThan(first+5)
  await page.goto('/materials')
  await expect(page.locator('.imported-row')).toContainText('阅读 '+seconds+' 秒')
})

test('复习资料按文件续跑，来源可追溯，切换视图和刷新不重复调用模型', async ({page})=>{
  const state=await stubSite(page)
  state.documents=[pdf,{...pdf,id:sectionID,filename:'复习题.pdf'}]
  let saved,requests=0
  await page.route('/api/study-documents/*/extraction',r=>r.fulfill({json:['高响应比优先调度算法通过比较各个作业的响应比，兼顾到达时间与服务时长。']}))
  await page.route('/api/study-guides/*',r=>{
    if (r.request().method()==='PUT'){
      saved=r.request().postDataJSON()
      return r.fulfill({json:++saved.revision})
    }
    if (r.request().method()==='GET') return r.fulfill({json:saved})
    requests++
    if(requests===2) return r.fulfill({status:502,json:{message:'模拟临时失败'}})
    const result=r.request().postDataJSON().mode==='compare'
      ? [{kind:'同类题型',ids:[0,1],reason:'比较两个作业的响应比'}]
      : [{source:1,topic:'调度',title:'高响应比优先',tag:'例题',detail:'计算各作业响应比'}]
    return r.fulfill({json:JSON.stringify(result)})
  })
  await page.goto('/materials')
  const button=name=>page.getByRole('button',{name,exact:true})
  const create = page.getByRole('button',{name:/根据文件生成知识点和思维导图/})
  await expect(page.locator('.create-set button')).toHaveCount(1)
  await expect(create).toContainText('该功能会大量消耗token')
  await expect(page.locator('.read-set')).toHaveCount(0)
  const tip = page.getByRole('tooltip')
  await create.hover()
  await expect(tip).toContainText('一次生成讲义和思维导图')
  await page.keyboard.press('Escape')
  await expect(tip).toHaveCount(0)
  await create.focus()
  await expect(tip).toContainText('先打开知识点总结')
  await create.click()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(page.getByRole('alert')).toHaveText('模拟临时失败')
  await page.reload()
  await button('继续生成').click()
  await expect(page.locator('.task')).toHaveCount(0)
  await button('全部展开').click()
  await expect(page.locator('article h3')).toHaveCount(2)
  await button('重点与题型').click()
  await expect(page.getByText('比较两个作业的响应比')).toBeVisible()
  await button('思维导图').click()
  await button('全部展开').click()
  await page.locator('.leaf[data-point="0"]').click()
  await expect(page.locator('aside a')).toHaveAttribute('href',new RegExp(pdfID+'.*page=1'))
  await page.reload()
  await expect(page.locator('article h3')).toHaveCount(2)
  expect(requests).toBe(4)
  expect(saved.body.recognition).toBe('auto')
  expect(saved.body.files).toHaveLength(2)
  expect(saved.body.instruction).toContain('重复例题')

  state.folders = [{ id: 'other', name: '其他课程' }]
  await page.route('/api/study-guides', r => r.fulfill({ json: [
    { id: 'pending', folder: '', complete: false, updated: Date.now() },
    { id: saved.id, folder: '', complete: true, updated: Date.now() },
    { id: 'old', folder: '', complete: true, updated: Date.now() },
  ] }))
  await page.goto('/materials')
  const root = page.locator('[data-folder="root"]')
  await expect(page.locator('[data-folder="other"] .read-set')).toHaveCount(0)
  await expect(root.locator('.versions a')).toHaveCount(2)
  await expect(root.locator('.create-set button')).toHaveCount(0)
  await expect(root.getByRole('link', { name: '阅读知识点总结' })).toBeVisible()
  await root.getByRole('link', { name: '阅读思维导图' }).hover()
  await expect(tip).toContainText('按文件、主题和知识点展开导图')
  await root.getByRole('link', { name: '阅读思维导图' }).click()
  await expect(page.locator('.leaf').first()).toBeVisible()
  await page.goBack()
  await root.getByRole('link', { name: '阅读知识点总结' }).click()
  await expect(page.locator('article h3')).toHaveCount(2)
  expect(requests).toBe(4)
})

test('旧任务比对失败后缩小批次，保留讲义和进度并支持刷新续跑', async ({ page }) => {
  await stubSite(page)
  let saved = { id:pdfID, revision:1, complete:false, title:'OS', folder:'',
    body:{view:'notes', files:[{name:filename,id:pdfID,pages:1,total:1,done:1,missing:[]}],
      points:Array.from({length:514},(_,i)=>({file:0,source:1,title:'知识点'+i,detail:'讲解',tag:'普通'})),
      links:[], compared:400 } }
  const batches=[]
  let fail=true
  await page.route('/api/study-guides/*', r=>{
    const req=r.request()
    if(req.method()==='GET') return r.fulfill({json:saved})
    if(req.method()==='PUT'){
      saved=req.postDataJSON()
      return r.fulfill({json:++saved.revision})
    }
    const {mode,text}=req.postDataJSON()
    expect(mode).toBe('compare')
    const batch=JSON.parse(text)
    batches.push(batch.length)
    const ok=!fail || batches.length===5
    return r.fulfill({json:ok ? JSON.stringify([{kind:'知识关联',ids:batch.slice(0,2).map(t=>t.id),reason:'关联'}]) : '[{'})
  })
  await page.route('/api/study-guides',r=>r.fulfill({json:[saved]}))
  await page.goto('/materials')
  await page.locator('.versions summary').click()
  await page.getByRole('link',{name:/继续生成/}).click()
  await page.getByRole('button',{name:'继续生成'}).click()
  await expect(page.getByRole('button',{name:'继续比对'})).toBeVisible({timeout:15000})
  expect(batches).toEqual([100,100,100,50,50,50,50,50,25,25,25])
  expect(saved.complete).toBe(true)
  expect(saved.body.compared).toBe(450)
  expect(saved.body.links).toHaveLength(1)
  await expect(page.getByRole('progressbar',{name:'关联比对'})).toHaveAttribute('value','450')
  await page.getByRole('button',{name:'全部展开'}).click()
  await page.getByRole('button',{name:'查看与追问'}).first().click()
  await expect(page.getByRole('button',{name:'编辑说明'})).toBeVisible()
  fail=false
  await page.reload()
  await page.getByRole('button',{name:'继续比对'}).click()
  await expect(page.locator('.task')).toHaveCount(0)
  expect(batches.at(-1)).toBe(64)
  expect(saved.body.compared).toBe(514)
  expect(saved.body.links).toHaveLength(2)
})

test('目录慢请求完成时保留用户滚动位置，即使之前保存了其他位置', async ({ page }) => {
  const state = await stubSite(page)
  state.documents = Array.from({ length: 30 }, (_, i) => ({ ...pdf, id: 'doc-' + i }))
  await page.addInitScript(() => sessionStorage.setItem('materials-scroll:alice:directory', '150'))
  let release
  const pending = new Promise(resolve => { release = resolve })
  await page.route('/api/knowledge-items', async route => {
    await pending
    await route.fulfill({ json: [] })
  })
  await page.goto('/materials')
  const pane = page.locator('main.content')
  await expect(pane.locator('.imported-row')).toHaveCount(30)
  await pane.hover()
  await page.mouse.wheel(0, 420)
  const position = () => pane.evaluate(el => el.scrollTop)
  await expect.poll(position).toBeGreaterThan(300)
  release()
  await expect(pane.locator('.loading')).toHaveCount(0)
  expect(await position()).toBeGreaterThan(300)
})

test('重新打开课件按账号续读，指定页码优先，回到第一页也会保存', async ({ page }) => {
  const state = await stubSite(page)
  await page.route('**/study-documents/' + pdf.id, route => route.fulfill({ json: { ...pdf, pageCount: 2 } }))
  await page.route('**/preview-pdf', route => route.fulfill({ body: samplePDF(true), contentType: 'application/pdf' }))
  const picker = page.getByLabel('跳转到页码')
  const sheet = page.locator('.sheet canvas')
  async function reopen(expected) {
    await page.goto('/materials')
    await page.getByRole('link', { name: '开始阅读源文件' }).click()
    await expect(sheet).toBeVisible()
    await expect(picker).toHaveValue(String(expected))
  }
  await reopen(1)
  const first = new URL(page.url())
  first.searchParams.set('page', '1')
  await page.getByRole('button', { name: '下一页' }).click()
  await expect(picker).toHaveValue('2')
  await expect(sheet).toBeVisible()
  await reopen(2)
  await page.reload()
  await expect(picker).toHaveValue('2')
  state.user = 'bob'
  await reopen(1)
  state.user = 'alice'
  await reopen(2)
  await page.goto(first.href)
  await expect(sheet).toBeVisible()
  await expect(picker).toHaveValue('1')
  await reopen(1)
})

for (const format of ['PDF', 'PPT', 'PPTX']) {
  test(format + ' 滚轮在页内滚动，到边缘后上下翻页', async ({ page }) => {
    await stubSite(page)
    await page.route('**/study-documents/' + pdf.id, route => route.fulfill({ json: { ...pdf, format, pageCount: 2 } }))
    await page.route('**/preview-pdf', route => route.fulfill({ body: samplePDF(true), contentType: 'application/pdf' }))
    await page.goto('/materials')
    await page.getByRole('link', { name: '开始阅读源文件' }).click()
    const box = page.locator('.page-scroll')
    const picker = page.getByLabel('跳转到页码')
    const atBottom = () => box.evaluate(el => el.scrollHeight - el.clientHeight - el.scrollTop <= 1)
    await expect(box).toBeVisible()
    await page.getByLabel('缩放模式').selectOption('width')
    await box.hover()
    await page.mouse.wheel(0, 120)
    await expect.poll(() => box.evaluate(el => el.scrollTop)).toBeGreaterThan(0)
    await expect(picker).toHaveValue('1')
    await page.mouse.wheel(0, 2000)
    await expect.poll(atBottom).toBe(true)
    await expect(picker).toHaveValue('1')
    await box.dispatchEvent('wheel', { deltaY: 120, ctrlKey: true })
    await page.locator('.margin').dispatchEvent('wheel', { deltaY: 120 })
    await expect(picker).toHaveValue('1')
    await page.mouse.wheel(0, 120)
    await expect(picker).toHaveValue('2')
    await expect(box).toBeVisible()
    await expect.poll(() => box.evaluate(el => el.scrollTop)).toBe(0)
    await box.hover()
    await page.mouse.wheel(0, -120)
    await expect(picker).toHaveValue('1')
    await expect.poll(atBottom).toBe(true)
    await page.getByLabel('缩放模式').selectOption('page')
    await box.hover()
    await page.mouse.wheel(0, 120)
    await expect(picker).toHaveValue('2')
  })
}

test('竖版铺满宽度、横版整页，缩放重绘并恢复滚动位置', async ({ page }) => {
  await stubSite(page)
  await page.route('**/study-documents/' + pdf.id, route => route.fulfill({ json: { ...pdf, pageCount: 2 } }))
  await page.route('**/preview-pdf', route => route.fulfill({ body: samplePDF(true), contentType: 'application/pdf' }))
  await page.goto('/materials')
  await page.getByRole('link', { name: '开始阅读源文件' }).click()
  const box = page.locator('.page-scroll')
  const sheet = page.locator('.sheet canvas')
  const mode = page.getByLabel('缩放模式')
  const button = name => page.getByRole('button', { name, exact: true })
  const width = () => sheet.evaluate(el => el.clientWidth)
  const scrollRatio = () => box.evaluate(el => el.scrollTop / (el.scrollHeight - el.clientHeight))
  await expect(sheet).toBeVisible()
  const full = await width()
  expect(full).toBe(await box.evaluate(el => el.clientWidth))
  expect(await box.evaluate(el => el.scrollHeight > el.clientHeight)).toBe(true)
  await button('收起批注').click()
  await expect(page.locator('.margin')).toBeHidden()
  expect(await width()).toBeGreaterThan(full)
  await button('展开批注').click()
  await mode.selectOption('page')
  expect(await width()).toBeLessThan(full)
  await mode.selectOption('width')
  await button('放大').click()
  await expect(mode).toHaveValue('125')
  const initialPixels = await sheet.evaluate(el => el.width)
  await mode.selectOption('200')
  expect(await width()).toBeGreaterThan(initialPixels)
  await expect.poll(() => sheet.evaluate(el => el.width >= el.clientWidth)).toBe(true)
  await box.evaluate(el => { el.scrollTop = (el.scrollHeight - el.clientHeight) * 0.6 })
  await expect.poll(scrollRatio).toBeCloseTo(0.6, 2)
  await page.getByRole('link', { name: '← 返回', exact: true }).click()
  await page.getByRole('link', { name: '开始阅读源文件' }).click()
  await expect(mode).toHaveValue('200')
  await expect.poll(scrollRatio).toBeCloseTo(0.6, 2)
  await button('收起批注').click()
  await expect.poll(scrollRatio).toBeCloseTo(0.6, 2)
  await button('展开批注').click()
  await button('缩小').click()
  await expect(mode).toHaveValue('175')
  await mode.selectOption('auto')
  await button('下一页').click()
  await expect(page.getByLabel('跳转到页码')).toHaveValue('2')
  await expect(sheet).toBeVisible()
  expect(await box.evaluate(el => el.scrollHeight - el.clientHeight)).toBeLessThanOrEqual(1)
  await button('收起批注').click()
  await button('整页问 AI').click()
  await expect(page.locator('#document-question')).toBeVisible()
})

test('原页两侧翻页、页码跳转与多层批注编辑', async ({ page }) => {
  await stubSite(page)
  await page.route('**/study-documents/' + pdf.id, route => route.fulfill({ json: { ...pdf, pageCount: 2 } }))
  await page.route('**/preview-pdf', route => route.fulfill({ body: samplePDF(true), contentType: 'application/pdf' }))
  const note = { blockKey: 'p-1-v-0-0-500-500', quote: '说明', question: '问题', answer: '说明' }
  await page.route('**/annotations?**', route => route.fulfill({ json: [
    { ...note, id: 1 }, { ...note, id: 2, parentId: 1 }, { ...note, id: 3, parentId: 2 }
  ] }))
  await page.goto('/materials')
  await page.getByRole('link', { name: '开始阅读源文件' }).click()
  const prev = page.getByRole('button', { name: '上一页' })
  const next = page.getByRole('button', { name: '下一页' })
  const picker = page.getByLabel('跳转到页码')
  const sheet = page.locator('.sheet canvas')
  async function checkLayout() {
    await expect(sheet).toBeVisible()
    const [left, right, top, paper] = await Promise.all([prev, next, picker, sheet].map(el => el.boundingBox()))
    expect(left.x + left.width).toBeLessThanOrEqual(paper.x)
    expect(right.x).toBeGreaterThanOrEqual(paper.x + paper.width)
    expect(top.y + top.height).toBeLessThanOrEqual(paper.y)
    expect(Math.abs(top.x + top.width / 2 - paper.x - paper.width / 2)).toBeLessThan(1)
    const visible = await page.locator('.page-scroll').boundingBox()
    for (const arrow of [left, right]) {
      expect(Math.abs(arrow.y + arrow.height / 2 - visible.y - visible.height / 2)).toBeLessThan(1)
    }
  }
  await checkLayout()
  await expect(prev).toBeDisabled()
  await next.click()
  await expect(next).toBeDisabled()
  await checkLayout()
  await prev.click()
  await expect(picker).toHaveValue('1')
  await picker.selectOption('2')
  await expect(next).toBeDisabled()
  await picker.selectOption('1')
  await page.setViewportSize({ width: 390, height: 844 })
  await checkLayout()
  const root = page.locator('[data-annotation-id="1"]')
  await root.getByText('编辑', { exact: true }).click()
  const editor = root.locator('textarea')
  const initial = await editor.boundingBox()
  expect(initial.height).toBeGreaterThan(180)
  await editor.fill('说明\n'.repeat(60))
  expect((await editor.boundingBox()).height).toBeGreaterThan(initial.height)
  await root.getByText('取消').click()
  await root.getByText(/展开/).click()
  await page.getByText(/展开 1 条追问/).click()
  const grandchild = page.locator('[data-annotation-id="3"]')
  await expect(grandchild).toBeVisible()
  expect(await grandchild.evaluate(el => getComputedStyle(el, '::before').borderLeftStyle)).toBe('solid')
  await root.getByText('收起追问').click()
  await expect(grandchild).toHaveCount(0)
})

test('课件预览服务返回 503 时提示检查转换器', async ({ page }) => {
  await stubSite(page)
  await page.route('**/study-documents/' + pdf.id, route => route.fulfill({ json: { ...pdf, format: 'PPTX' } }))
  let release
  const waiting = new Promise(resolve => { release = resolve })
  await page.route('**/preview-pdf', async route => {
    await waiting
    await route.fulfill({ status: 503 })
  })
  await page.goto('/materials')
  await page.getByRole('link', { name: '开始阅读源文件' }).click()
  await expect(page.getByRole('progressbar', { name: '正在准备页面预览' })).toBeVisible()
  await expect(page.getByText(/已等待 [1-9]\d* 秒/)).toBeVisible()
  release()
  await expect(page.getByRole('alert')).toContainText('LibreOffice Impress')
  await expect(page.getByRole('progressbar')).toHaveCount(0)
})

test('逐字拆分的中文保留引用偏移、原文空格和换行', async ({ page }) => {
  await stubSite(page)
  await page.goto('/materials')
  const result = await page.evaluate(async () => {
    const { createPdfPageReader } = await import('/src/utils/pdfPreview.js')
    const items = ['降', '维', '算', '法', '主', ' ', '成', '分'].map((str, i) => ({
      str, hasEOL: i === 3, transform: [10, 0, 0, 10, i * 10, 30], width: 10
    }))
    const pdf = { getPage: async () => ({
      getViewport: () => ({ transform: [1, 0, 0, 1, 0, 0], width: 100, height: 100 }),
      getTextContent: async () => ({ items, styles: {} })
    }) }
    const { text, boxes } = await createPdfPageReader(pdf, new AbortController().signal).textLayer(1)
    return { text, offsets: boxes.map(box => box.start) }
  })
  expect(result).toEqual({ text: '降维算法\n主 成分', offsets: [0, 1, 2, 3, 5, 7, 8] })
})

test('中文标题的选区覆盖笔画底部，缩放后仍可从底部划词', async ({ page }) => {
  await page.setContent(`<style>@page {size:800px 450px;margin:0}
    body {margin:60px;color:teal;font:bold 88px sans-serif}</style>降维算法`)
  const data = await page.pdf({ preferCSSPageSize: true })
  await stubSite(page)
  await page.route('**/preview-pdf', route => route.fulfill({ body: data, contentType: 'application/pdf' }))
  await page.goto('/materials')
  await page.getByRole('link', { name: '开始阅读源文件' }).click()
  await expect(page.getByLabel('可选中的页面文字')).toContainText('降维算法')
  const canvas = page.locator('.sheet canvas')
  // 从渲染像素独立测量标题，避免用文字层自己的坐标来验证自己。
  const ink = await canvas.evaluate(c => {
    const { width, height } = c
    const { data } = c.getContext('2d').getImageData(0, 0, width, height)
    let left = width, top = height, right = 0, bottom = 0
    for (let y = 0; y < height; y++) {
      for (let x = 0; x < width; x++) {
        if (data[(y * width + x) * 4] > 100) continue
        left = Math.min(left, x)
        right = Math.max(right, x)
        top = Math.min(top, y)
        bottom = Math.max(bottom, y)
      }
    }
    return { left: left / width, right: right / width, top: top / height, bottom: bottom / height }
  })
  for (const width of [1280, 860]) {
    await page.setViewportSize({ width, height: 800 })
    const rect = await canvas.boundingBox()
    const y = rect.y + rect.height * (ink.bottom - (ink.bottom - ink.top) * 0.05)
    await page.mouse.move(rect.x + rect.width * ink.left + 4, y)
    await page.mouse.down()
    await page.mouse.move(rect.x + rect.width * ink.right - 4, y, { steps: 8 })
    await page.mouse.up()
    const highlight = page.locator('.slide-text-highlight').first()
    await expect(highlight).toBeVisible()
    const box = await highlight.boundingBox()
    const tolerance = rect.height * (ink.bottom - ink.top) * 0.13 + 1
    expect(Math.abs(box.y - rect.y - ink.top * rect.height)).toBeLessThan(tolerance)
    expect(Math.abs(box.y + box.height - rect.y - ink.bottom * rect.height)).toBeLessThan(tolerance)
    await page.locator('.slide-ask-trigger').click()
    await expect(page.locator('.inline-composer .citation')).toHaveText('降维算法')
    await page.locator('.inline-composer').getByText('取消').click()
  }
})

test('右栏仅在选定整页或完成框选后显示提问表单', async ({ page }) => {
  await stubSite(page)
  await page.goto('/materials')
  await page.getByRole('link', { name: '开始阅读源文件' }).click()
  const sheet = page.locator('.sheet canvas')
  await expect(sheet).toBeVisible()
  const form = page.locator('.margin .composer')
  await expect(form).toHaveCount(0)
  await page.getByRole('button', { name: '整页问 AI' }).click()
  await expect(form).toContainText('整页图像')
  await form.getByText('清除引用').click()
  await expect(form).toHaveCount(0)
  await page.getByRole('button', { name: '框选问 AI' }).click()
  await expect(form).toHaveCount(0)
  const { x, y } = await sheet.boundingBox()
  await page.mouse.move(x + 30, y + 30)
  await page.mouse.down()
  await page.mouse.move(x + 160, y + 120)
  await page.mouse.up()
  await expect(form).toContainText('框选图像')
  await form.getByRole('textbox').fill('解释这个区域')
  await expect(form.getByText('发送')).toBeEnabled()
})

test('原页划词请求带上同页文字和准确偏移', async ({ page }) => {
  await stubSite(page)
  await page.route('**/annotations/ask', route => route.fulfill({ json: {
    ...route.request().postDataJSON(), id: 1, answer: '说明'
  } }))
  await page.goto('/materials')
  await page.getByRole('link', { name: '开始阅读源文件' }).click()
  const text = page.getByLabel('可选中的页面文字')
  await expect(text).toContainText('Study materials')
  await text.evaluate(el => {
    const node = Array.from(el.childNodes).find(n => n.textContent.includes('Study materials'))
    window.getSelection().setBaseAndExtent(node, 6, node, 15)
    el.dispatchEvent(new Event('pointerup'))
  })
  await page.getByText('引用所选文字 →').click()
  await page.locator('#document-question').fill('什么意思？')
  const request = page.waitForRequest('**/annotations/ask')
  await page.locator('#document-question').press('Enter')
  expect((await request).postDataJSON()).toMatchObject({
    blockKey: 'p-1-t-6', quote: 'materials', pageContext: { start: 0, text: expect.stringContaining('Study materials') }
  })
})

for (const delayDownload of [false, true]) {
  test('PDF 缓存时序：' + (delayDownload ? '页面先显示' : '小文件先下载'), async ({ page }) => {
    const state = await stubSite(page)
    const logs = []
    page.on('console', msg => logs.push(msg.text()))
    await page.addInitScript(delay => {
      window.cacheReads = []
      window.Worker = class extends Worker {
        constructor(...args) {
          super(...args)
          this.addEventListener('message', event => {
            if (event.data?.action !== 'DataLoaded' || !delay) return
            event.stopImmediatePropagation()
            window.releaseDownload = () => {
              delay = false
              this.dispatchEvent(new MessageEvent('message', { data: event.data }))
            }
          })
        }
        postMessage(message, ...args) {
          if (message?.action === 'GetData') window.cacheReads.push(!!document.querySelector('.sheet canvas'))
          return super.postMessage(message, ...args)
        }
      }
    }, delayDownload)
    await page.goto('/materials')
    await page.getByRole('link', { name: '开始阅读源文件' }).click()
    await expect(page.locator('.sheet canvas')).toBeVisible()
    if (delayDownload) {
      await page.waitForFunction(() => !!window.releaseDownload)
      expect(await page.evaluate(() => window.cacheReads)).toEqual([])
      await page.evaluate(() => window.releaseDownload())
    }
    await expect.poll(() => page.evaluate(() => window.cacheReads)).toEqual([true])
    for (const stage of ['文档就绪', '完整下载', '获取页面', '绘制完成', '页面显示']) {
      expect(logs.some(line => line.startsWith('[PDF] ' + stage))).toBeTruthy()
    }
    await page.getByRole('link', { name: '← 返回', exact: true }).click()
    await page.locator('details.cache > summary').click()
    await expect(page.locator('details.cache')).toContainText(filename)
    await page.getByRole('link', { name: '开始阅读源文件' }).click()
    await expect(page.locator('.sheet canvas')).toBeVisible()
    expect(state.downloads).toBe(1)
  })
}

test('阅读 PDF 后显示每个文件的缓存空间，切换账号和删除服务器原件均不清理缓存', async ({ page }) => {
  const state = await stubSite(page)
  await page.goto('/materials')
  await page.getByRole('link', { name: '开始阅读源文件' }).click()
  await expect(page.locator('canvas')).toBeVisible()
  await expect(page.getByLabel('可选中的页面文字')).toContainText('Study materials')
  await page.getByRole('link', { name: '← 返回', exact: true }).click()
  const cache = page.locator('details.cache')
  await cache.locator(':scope > summary').click()
  await expect(cache).toContainText(filename)
  await expect(cache).toContainText('1 份')

  await page.getByRole('link', { name: '开始阅读源文件' }).click()
  await expect(page.locator('canvas')).toBeVisible()
  expect(state.downloads).toBe(1)
  await page.getByRole('link', { name: '← 返回', exact: true }).click()
  state.user = 'bob'
  await page.reload()
  await expect(cache).toContainText('0 份')
  state.user = 'alice'
  await page.reload()
  await expect(cache).toContainText('1 份')

  await page.getByRole('button', { name: filename + ' 更多操作' }).click()
  await page.getByRole('button', { name: '删除文件', exact: true }).click()
  await page.getByRole('button', { name: '永久删除' }).click()
  await expect(page.getByRole('link', { name: '开始阅读源文件' })).toHaveCount(0)
  await cache.locator(':scope > summary').click()
  await expect(cache).toContainText(filename)
  await cache.getByRole('button', { name: '删除缓存' }).click()
  await page.getByRole('button', { name: '取消', exact: true }).click()
  await expect(cache).toContainText('1 份')
  await cache.getByRole('button', { name: '删除缓存' }).click()
  await page.getByRole('button', { name: '确认删除缓存' }).click()
  await expect(cache).toContainText('0 份')
})

test('上传 Markdown 后渲染公式，设置页显示 Key 教程、免责声明和 UV/PV', async ({ page }) => {
  const state = await stubSite(page)
  await page.goto('/')
  await page.getByRole('link', { name: '友链' }).click()
  await expect(page.getByRole('link', { name: /Notes 学习笔记站/ })).toHaveAttribute('href', friendURL)

  await page.goto('/materials')
  const picker = page.waitForEvent('filechooser')
  await page.getByRole('button', { name: '导入文件到未分类' }).click()
  await (await picker).setFiles({
    name: '公式复习.md', mimeType: 'text/markdown', buffer: Buffer.from(markdown)
  })
  await page.getByRole('button', { name: '开始阅读源文件' }).click()
  await expect(page.locator('.doc-body .katex')).toHaveCount(4)
  await expect(page.locator('.doc-body .katex-display')).toHaveCount(2)
  await expect(page.locator('.doc-body .katex-display').first()).toBeVisible()
  await expect(page.locator('.doc-body code')).toHaveText('$literal$')
  expect(state.uploaded.sourceFilename).toBe('公式复习.md')

  await page.goto('/settings')
  await expect(page.getByRole('heading', { name: '站点活跃统计' })).toBeVisible()
  await expect(page.getByText('独立访客 UV')).toBeVisible()
  await expect(page.getByText('页面访问 PV')).toBeVisible()
  await page.getByRole('link', { name: 'API Key 管理' }).click()
  await expect(page.getByRole('link', { name: /图文申请教程/ })).toHaveAttribute('href', 'https://note.sichenai.cc/faq/get-api-key')
  await expect(page.locator('#deepseek-key-disclaimer')).toBeHidden()
  await page.getByText('使用说明与免责声明').click()
  await expect(page.locator('#deepseek-key-disclaimer')).toBeVisible()
  expect(state.visits).toBeGreaterThanOrEqual(4)
})

test('章节资料删除须二次确认，并关闭其他标签页里同一份资料的阅读页', async ({ page }) => {
  const state = await stubSite(page)
  state.uploaded = { title: '公式复习', content: markdown }
  const reader = await page.context().newPage()
  const readerState = await stubSite(reader)
  readerState.uploaded = state.uploaded
  await reader.goto('/materials/' + sectionID)
  await expect(reader.locator('.doc-body .katex')).toHaveCount(4)

  await page.goto('/materials')
  const remove = page.getByRole('button', { name: '删除 公式复习', exact: true })
  await remove.click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('「公式复习」的 1 个章节')
  await expect(dialog).toContainText('作答记录')
  await dialog.getByRole('button', { name: '取消', exact: true }).click()
  expect(state.chapterDeletes).toBe(0)
  await expect(remove).toBeVisible()
  await remove.click()
  await dialog.getByRole('button', { name: '永久删除' }).click()
  await expect(page.getByRole('status').filter({ hasText: '已删除「公式复习」' })).toBeVisible()
  await expect(remove).toHaveCount(0)
  expect(state.chapterDeletes).toBe(1)
  await expect(reader).toHaveURL(/\/materials$/)
})

test('公开友链、密码显隐、登录首页和退出确认', async ({ page }) => {
  const state = await stubSite(page)
  state.user = null
  await page.setViewportSize({ width: 390, height: 760 })
  await page.goto('/')
  await expect(page).toHaveURL(/\/login$/)
  await page.getByRole('link', { name: /浏览友链/ }).click()
  await expect(page.getByRole('heading', { name: '友链' })).toBeVisible()
  await page.getByText('← 返回').click()
  await page.getByText('去注册').click()
  await page.getByRole('button', { name: '显示确认密码' }).click()
  await expect(page.getByPlaceholder('再输入一次密码')).toHaveAttribute('type', 'text')
  await expect(page.getByPlaceholder('请输入密码')).toHaveAttribute('type', 'password')
  await page.getByText('← 返回').click()
  await page.getByPlaceholder('请输入用户名').fill('alice')
  const password = page.getByPlaceholder('请输入密码')
  await password.fill('mock-value')
  await page.getByRole('button', { name: '显示密码' }).click()
  await expect(password).toHaveAttribute('type', 'text')
  await expect(password).toHaveValue('mock-value')
  await page.getByRole('button', { name: '隐藏密码' }).click()
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page).toHaveURL(/\/guide$/)
  await expect(page.getByText('导数的几何意义是什么？')).toBeVisible()
  const menu = page.getByRole('button', { name: '展开导航栏' })
  await menu.click()
  await page.getByRole('link', { name: '友链' }).click()
  await expect(page.getByRole('heading', { name: '友链' })).toBeVisible()
  await expect(menu).toHaveCount(0)
  await page.getByText('← 返回').click()
  await menu.click()
  await page.getByRole('button', { name: '退出登录' }).click()
  await page.getByRole('dialog').getByRole('button', { name: '取消', exact: true }).click()
  expect(state.user).toBe('alice')
  await page.getByRole('button', { name: '退出登录' }).click()
  await page.getByText('确认退出').click()
  await expect(page).toHaveURL(/\/login$/)
  expect(state.user).toBeNull()
})

test('同名缓存按资料库分组，阅读后返回原文件夹', async ({ page }) => {
  const state = await stubSite(page)
  state.folders = [{ id: 'a', name: '数学' }, { id: 'b', name: '英语' }]
  state.documents = [{ ...pdf, folderId: 'a' }, { ...pdf, id: 'other', folderId: 'b' }]
  await page.goto('/materials')
  await page.locator('.branch .folder-name').filter({ hasText: '数学' }).click()
  await page.getByRole('link', { name: '开始阅读源文件' }).click()
  await expect(page.locator('canvas')).toBeVisible()
  await page.getByText('← 返回').click()
  await expect(page).toHaveURL(/materials\?folder=a$/)
  await page.evaluate(async doc => {
    const { saveCachedDocument } = await import('/src/utils/documentCache.js')
    await saveCachedDocument('alice', doc, new Blob(['sample']), () => true)
  }, state.documents[1])
  await page.locator('.cache > summary').click()
  const groups = page.locator('.cache .group')
  await expect(groups).toHaveCount(2)
  await groups.filter({ hasText: '英语' }).getByText('删除缓存').click()
  await expect(page.getByRole('dialog')).toContainText('英语 / ' + filename)
  await page.getByRole('dialog').getByRole('button', { name: '取消', exact: true }).click()
  await page.getByText('← 返回').click()
  await expect(page).toHaveURL(/\/materials$/)
})

test('登录前查看友链后仍能恢复指定资料夹', async ({ page }) => {
  const state = await stubSite(page)
  state.user = null
  state.folders = [{ id: 'math', name: '数学' }]
  await page.goto('/materials?folder=math')
  await page.getByRole('link', { name: /浏览友链/ }).click()
  await page.getByText('← 返回').click()
  await page.getByPlaceholder('请输入用户名').fill('alice')
  await page.getByPlaceholder('请输入密码').fill('example')
  await page.getByRole('button', { name: '登录', exact: true }).click()
  await expect(page.locator('.branch[open] > summary').filter({ hasText: '数学' })).toBeVisible()
  await page.getByText('← 返回').click()
  await expect(page).toHaveURL(/\/materials$/)
  await page.getByText('← 返回').click()
  await expect(page).toHaveURL(/\/guide$/)
})

test('自动填充没有触发输入事件时仍可登录，设置、友链、主题、退出登录在侧栏底部横排', async ({ page }) => {
  const state = await stubSite(page)
  state.user = null
  await page.goto('/login')
  const submit = page.getByRole('button', { name: '登录', exact: true })
  await submit.click()
  expect(state.user).toBeNull()
  await page.locator('form').evaluate(form => {
    form.elements.username.value = 'alice'
    form.elements.password.value = 'example'
  })
  await expect(submit).toBeEnabled()
  const request = page.waitForRequest('**/api/auth/login')
  await submit.click()
  expect((await request).postDataJSON()).toEqual({ username: 'alice', password: 'example' })
  await expect(page).toHaveURL(/\/guide$/)
  const friends = page.locator('.rail').getByRole('link', { name: '友链', exact: true })
  await expect(friends).toBeVisible()
  const link = await friends.boundingBox()
  const logout = await page.getByRole('button', { name: '退出登录' }).boundingBox()
  const theme = await page.getByRole('button', { name: /切换到.*模式/ }).boundingBox()
  const settings = await page.getByRole('link', { name: '设置', exact: true }).boundingBox()
  expect(settings.x + settings.width).toBeLessThanOrEqual(link.x)
  expect(link.x + link.width).toBeLessThanOrEqual(theme.x)
  expect(theme.x + theme.width).toBeLessThanOrEqual(logout.x)
  expect(new Set([settings.y, link.y, theme.y, logout.y]).size).toBe(1)
  expect(settings.y).toBeGreaterThan(page.viewportSize().height - 70)
})

test('生成笔记后手动收藏，刷新后可改名和移除，原对话仍在', async ({ page }) => {
  await stubSite(page)
  const message = { messageId: 42, role: 'ASSISTANT', type: 'NOTE', content: '# 统计学\n\n样本均值', noteSaved: false }
  const metadata = { folderId: 1, title: '统计学' }
  let writes = 0
  await page.route('/api/conversations/demo/messages', route => route.fulfill({ json: { messages: [] } }))
  await page.route('/api/ai/chat/stream', route => {
    expect(route.request().postDataJSON().asNote).toBe(true)
    return route.fulfill({
      contentType: 'text/event-stream',
      body: 'event: delta\ndata: ' + JSON.stringify({ text: message.content }) +
        '\n\nevent: note\ndata: {"noteId":42}\n\nevent: done\ndata: {"messageId":42}\n\n'
    })
  })
  await page.route('/api/notes/folders', route => route.fulfill({ json: [{ id: 1, name: '数学' }] }))
  await page.route('/api/notes/42', route => {
    writes++
    message.noteSaved = route.request().method() !== 'DELETE'
    if (message.noteSaved) Object.assign(metadata, route.request().postDataJSON())
    return route.fulfill({ json: message })
  })
  await page.route('/api/notes?*', route => route.fulfill({ json: message.noteSaved ? [{ ...message, ...metadata }] : [] }))
  await page.goto('/guide/demo')
  await page.getByRole('button', { name: '生成笔记', exact: true }).click()
  await page.locator('.chat-room textarea').fill('整理成复习笔记')
  await page.getByRole('button', { name: '发送', exact: true }).click()
  await expect(page.getByText('样本均值')).toBeVisible()
  expect(writes).toBe(0)
  const save = page.getByRole('button', { name: '保存到笔记库' })
  await save.click()
  const dialog = page.getByRole('dialog')
  await dialog.locator('select').selectOption({ label: '数学' })
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  await expect(page.getByText('✓ 已保存')).toBeVisible()
  expect(writes).toBe(1)
  expect(metadata.folderId).toBe(1)
  await page.route('/api/conversations/demo/messages', route => route.fulfill({ json: { messages: [message] } }))
  await page.reload()
  await expect(page.getByText('✓ 已保存')).toBeVisible()
  await page.goto('/notes')
  await page.getByRole('button', { name: '统计学 更多操作' }).click()
  await page.getByRole('button', { name: '重命名' }).click()
  await dialog.locator('input').fill('统计学基础')
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  await page.getByRole('button', { name: '统计学基础 更多操作' }).click()
  await page.getByRole('button', { name: '删除笔记' }).click()
  expect(writes).toBe(2)
  await dialog.getByRole('button', { name: '确认删除' }).click()
  await expect(page.getByText('还没有笔记')).toBeVisible()
  await page.goto('/guide/demo')
  await expect(save).toBeVisible()
  await expect(page.getByText('样本均值')).toBeVisible()
})

test('系统深色偏好、手动切换与反馈入口', async ({ page }) => {
  await stubSite(page)
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto('/guide')
  await page.getByRole('button', { name: '切换到浅色模式' }).click()
  await page.reload()
  await expect(page.getByRole('button', { name: '切换到深色模式' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'GitHub' })).toHaveAttribute('href', 'https://github.com/LCZcoding/StudyHarness-go')
  await page.getByRole('button', { name: '意见反馈' }).click()
  await expect(page.getByRole('dialog').getByRole('link')).toHaveAttribute('href', 'mailto:3602875868@qq.com')
})

test('文件夹操作按重命名、生成、导入排列，窄屏导入独占一行', async ({ page }) => {
  const state = await stubSite(page)
  state.folders = [{ id: 'ml', name: '机器学习' }]
  state.documents = [{ ...pdf, folderId: 'ml' }]
  await page.goto('/materials')
  const actions = page.locator('[data-folder="ml"] .folder-actions')
  await expect(actions.locator('button')).toHaveText(['重命名', /根据文件生成.*消耗token/, '导入文件'])
  const generate = actions.locator('.make')
  const upload = actions.getByRole('button', { name: '导入文件到机器学习' })
  const box = await generate.boundingBox()
  expect((await upload.boundingBox()).x).toBeGreaterThan(box.x + box.width)
  await page.setViewportSize({ width: 375, height: 812 })
  const narrow = await generate.boundingBox()
  const button = await upload.boundingBox()
  expect(button.y).toBeGreaterThan(narrow.y + narrow.height)
  expect(button.x + button.width).toBeLessThanOrEqual(375)
})

test('批量上传复用一张进度卡片，慢请求、失败和重试后不残留遮罩', async ({ page }) => {
  const state = await stubSite(page)
  state.documents = []
  const pending = []
  await page.route('/api/study-documents', route => {
    if (route.request().method() !== 'POST') return route.fallback()
    pending.push(route)
  })
  await page.clock.install()
  await page.goto('/materials')
  const input = page.locator('input[type=file]')
  const files = ['第一章.pptx', '第二章.pptx'].map(name => ({
    name, mimeType: 'application/octet-stream', buffer: Buffer.from('slides')
  }))
  await expect(page.locator('.import-file')).toBeEnabled()
  await input.setInputFiles(files)
  const card = page.locator('.import-card')
  await expect(card).toContainText('（1/2）正在上传并解析课件…第一章.pptx')
  await expect(page.locator('.import-overlay, .mask')).toHaveCount(1)
  const first = await card.elementHandle()
  await page.clock.fastForward(8100)
  await expect(card).toContainText('文件仍在处理中')
  await expect.poll(() => pending.length).toBe(1)
  await pending.shift().fulfill({ json: { ...pdf, format: 'PPTX', filename: files[0].name } })
  await expect(card).toContainText('（2/2）正在上传并解析课件…第二章.pptx')
  expect(await first.evaluate(el => el.isConnected)).toBe(true)
  await expect(card).not.toContainText('文件仍在处理中')
  await expect(page.locator('.busy-card')).toHaveCount(0)
  await expect.poll(() => pending.length).toBe(1)
  await pending.shift().fulfill({ status: 400, json: { message: '解析失败' } })
  await expect(page.getByRole('alert')).toContainText('第二章.pptx：解析失败')
  await expect(page.locator('.import-overlay, .mask')).toHaveCount(0)
  await input.setInputFiles(files[1])
  await expect(card).toHaveCount(1)
  await expect.poll(() => pending.length).toBe(1)
  await pending.shift().fulfill({ status: 400, json: { message: '格式错误' } })
  await expect(page.getByRole('alert')).toContainText('格式错误')
  await expect(page.locator('.import-overlay, .mask')).toHaveCount(0)
})

test('资料按上传先后展示，拖拽后混合导入追加到底部，刷新保持顺序', async ({ page }) => {
  const state = await stubSite(page)
  const slides = n => ({
    ...pdf, id: 'slide-' + n, filename: '第' + n + '章.pptx', format: 'PPTX',
    createdAt: `2026-12-20T01:00:0${n}Z`
  })
  // 两个列表接口均按创建时间倒序返回。
  state.documents = [slides(2), slides(1)]
  const chapters = []
  await page.route('/api/study-documents', route => {
    if (route.request().method() !== 'POST') return route.fallback()
    const doc = slides(state.documents.length === 2 ? 3 : 5)
    state.documents.unshift(doc)
    return route.fulfill({ json: doc })
  })
  await page.route('/api/knowledge-items', route => {
    if (route.request().method() === 'GET') return route.fulfill({ json: chapters })
    const doc = {
      documentId: sectionID, docTitle: route.request().postDataJSON().title,
      createdAt: '2026-12-20T09:00:04+08:00', sectionCount: 1, passedCount: 0,
      sections: [{ knowledgeItemId: sectionID, title: '正文', sectionNo: 1, chars: 20 }]
    }
    chapters.unshift(doc)
    return route.fulfill({ json: doc })
  })
  await page.goto('/materials')
  const titles = page.locator('.imported-row .section-title, .doc-title')
  await expect(titles).toHaveText(['第1章.pptx', '第2章.pptx'])
  const rows = page.locator('.imported-row')
  await rows.last().dragTo(rows.first(), { targetPosition: { x: 20, y: 5 } })
  await expect(titles).toHaveText(['第2章.pptx', '第1章.pptx'])
  await page.locator('input[type=file]').setInputFiles(['第3章.pptx', '附录.md', '第5章.pptx'].map(name => ({
    name, mimeType: 'application/octet-stream', buffer: Buffer.from('课堂讲义')
  })))
  await expect(page.getByText('导入完成，成功 3 份，失败 0 份')).toBeVisible()
  const expected = ['第2章.pptx', '第1章.pptx', '第3章.pptx', '附录', '第5章.pptx']
  await expect(titles).toHaveText(expected)
  await page.reload()
  await expect(titles).toHaveText(expected)
})

test('批量混合导入保留目标文件夹，部分失败后继续并汇总', async ({ page }) => {
  const state = await stubSite(page)
  state.folders = [{ id: 'ml', name: '机器学习' }]
  state.documents = []
  const uploads = []
  await page.route('/api/study-documents', route => {
    if (route.request().method() !== 'POST') return route.fallback()
    uploads.push(route.request().postDataBuffer().toString())
    if (uploads.length === 2) return route.fulfill({ status: 400, json: { message: '课件解析失败' } })
    return route.fulfill({ json: { ...pdf, folderId: 'ml' } })
  })
  await page.goto('/materials')
  const picker = page.waitForEvent('filechooser')
  await page.getByRole('button', { name: '导入文件到机器学习' }).click()
  await (await picker).setFiles([
    { name: filename, mimeType: 'application/pdf', buffer: samplePDF() },
    { name: '案例.PPTX', mimeType: 'application/octet-stream', buffer: Buffer.from('bad') },
    { name: '错误.csv', mimeType: 'text/csv', buffer: Buffer.from('a,b') },
    { name: '公式复习.MD', mimeType: 'text/markdown', buffer: Buffer.from(markdown) }
  ])
  await expect(page.getByText('导入完成，成功 2 份，失败 2 份')).toBeVisible()
  await expect(page.locator('.import-overlay, .mask')).toHaveCount(0)
  await expect(page.getByRole('alert')).toContainText('案例.PPTX：课件解析失败')
  await expect(page.getByRole('alert')).toContainText('错误.csv：请选择')
  expect(uploads).toHaveLength(2)
  for (const body of uploads) expect(body).toContain('name="folderId"\r\n\r\nml')
  expect(state.uploaded).toMatchObject({ folderId: 'ml', content: markdown })
  await expect(page.locator('[data-folder="ml"]').getByText(filename)).toBeVisible()
  await expect(page).toHaveURL(/\/materials$/)
})

test('从文件夹直接导入，取消后可换文件夹并进入阅读器', async ({ page }) => {
  const state = await stubSite(page)
  state.folders = [{ id: 'math', name: '数学' }, { id: 'ml', name: '机器学习' }]
  const uploads = []
  await page.route('/api/study-documents', route => {
    if (route.request().method() !== 'POST') return route.fallback()
    uploads.push(route.request().postDataBuffer().toString())
    return route.fulfill({ json: { ...pdf, folderId: 'ml' } })
  })
  await page.goto('/materials?folder=math')
  async function choose(folder) {
    const picker = page.waitForEvent('filechooser')
    await page.getByRole('button', { name: '导入文件到' + folder }).click()
    return picker
  }
  await (await choose('数学')).setFiles([])
  expect(uploads).toHaveLength(0)
  await (await choose('机器学习')).setFiles({
    name: filename, mimeType: 'application/pdf', buffer: samplePDF()
  })
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(page.locator('canvas')).toBeVisible()
  expect(uploads).toHaveLength(1)
  expect(uploads[0]).toContain('name="folderId"\r\n\r\nml')
  await expect(page).toHaveURL(/folder=ml$/)
})

test('重命名不切换展开状态，文件空白区和标题可进入阅读器，移动和删除各自独立', async ({ page }) => {
  const state = await stubSite(page)
  state.folders = [{ id: 'math', name: '数学' }]
  state.documents = [{ ...pdf, folderId: 'math' }]
  await page.goto('/materials?folder=math')
  await expect(page.getByText('设为上传位置')).toHaveCount(0)
  const branch = page.locator('.branch[data-folder="math"]')
  await branch.getByRole('button', { name: /重命名此文件夹/ }).click()
  await expect(page.getByRole('dialog').locator('input')).toHaveValue('数学')
  await page.getByRole('dialog').getByText('取消').click()
  const row = branch.locator('.imported-row')
  for (const label of ['移动到文件夹', '删除文件']) {
    await row.getByRole('button', { name: filename + ' 更多操作' }).click()
    await row.getByText(label, { exact: true }).click()
    await expect(page.getByRole('dialog')).toBeVisible()
    await page.getByRole('dialog').getByText('取消').click()
    await expect(page).toHaveURL(/materials\?folder=math$/)
  }
  const rect = await row.boundingBox()
  await page.mouse.click(rect.x + rect.width / 2, rect.y + rect.height / 2)
  await expect(page.locator('canvas')).toBeVisible()
  await page.getByText('← 返回').click()
  await row.getByText(filename).click()
  await expect(page.locator('canvas')).toBeVisible()
})

test('课件菜单改名保留扩展名，刷新后显示新名称', async ({ page }) => {
  const state = await stubSite(page)
  const slide = { ...pdf, filename: '降维.pptx', format: 'PPTX' }
  state.documents = [slide]
  await page.route('/api/study-documents/' + pdf.id, route => {
    expect(route.request().method()).toBe('PATCH')
    slide.filename = route.request().postDataJSON().filename
    return route.fulfill({ json: slide })
  })
  await page.goto('/materials')
  await page.getByRole('button', { name: '降维.pptx 更多操作' }).click()
  await page.getByRole('button', { name: '重命名', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.locator('input')).toHaveValue('降维')
  await dialog.locator('input').fill('主成分分析')
  await dialog.getByRole('button', { name: '保存' }).click()
  await expect(page.getByText('主成分分析.pptx')).toBeVisible()
  await page.reload()
  await expect(page.getByText('主成分分析.pptx')).toBeVisible()
  await expect(page).toHaveURL(/materials$/)
})

test('全局搜索跳到课件，显示多行公式、持久高亮并支持无连线定位', async ({page})=>{
  await stubSite(page)
  const answer = '均方误差最小化，有\n$$\n(\\hat w,\\hat b)\n=\n\\arg\\min_{(w,b)}\n\\sum_{i=1}^{m}(f(x_i)-y_i)^2\n$$'
  const notes = [{id:7,blockKey:'p-1-t-6',quote:'materials',question:'误差',answer},
    {id:8,blockKey:'p-1-t-0',quote:'Study',question:'定义',answer:'学习'}]
  await page.route('**/annotations?**',r=>r.fulfill({json:notes}))
  await page.route('**/search/index',r=>r.fulfill({json:{done:true}}))
  await page.route('**/search?**',r=>r.fulfill({json:[{kind:'document',page:1,item:'7',target:pdfID,title:'误差',body:'测试'}]}))
  await page.goto('/materials')
  await page.getByRole('button',{name:'全局搜索'}).click()
  await page.getByLabel('关键词').fill('误差')
  await page.locator('dialog .result mark').click()
  await expect(page.locator('.linked-card')).toHaveAttribute('data-annotation-id','7')
  await expect(page.locator('.document-answer .math-block math')).toHaveCount(1)
  await expect(page.locator('.page-text mark')).toHaveCount(2)
  await expect(page.locator('.slide-text-highlight.linked-source').first()).toBeVisible()
  await expect(page.locator('svg.annotation-links')).toHaveCount(0)
  await page.locator('.page-text mark').first().click()
  await expect(page.locator('.linked-card')).toHaveAttribute('data-annotation-id','8')
  await page.locator('.slide-text-hit.annotated').last().click()
  await expect(page.locator('.linked-card')).toHaveAttribute('data-annotation-id','7')
})

test('旧批注仅缺结束符时显示平方，缺失指数时保留原文并提示', async ({ page }) => {
  await stubSite(page)
  const note = { blockKey: 'p-1-t-0', quote: 'Study', question: '平方以后呢？' }
  const tail = '平方以后：\n\n$$\n(wx_i+b-y_i)^'
  await page.route('**/annotations?**', route => route.fulfill({ json: [
    { ...note, id: 1, answer: tail + '2' },
    { ...note, id: 2, answer: tail },
    { ...note, id: 3, answer: tail + '2\n$$\n后面的说明' }
  ] }))
  await page.goto('/materials/documents/' + pdfID)
  const answers = page.locator('.document-answer')
  await expect(answers.nth(0).locator('math msup')).toContainText('2')
  await expect(answers.nth(1).locator('.math-incomplete code')).toHaveText('(wx_i+b-y_i)^')
  await expect(answers.nth(1)).toContainText('公式不完整')
  await expect(answers.nth(1).locator('math')).toHaveCount(0)
  await expect(answers.nth(2).locator('math msup')).toContainText('2')
  await expect(answers.nth(2)).toContainText('后面的说明')
})

test('账户设置提交、邮箱注册及重置密码',async({page})=>{
  await stubSite(page)
  await page.route('**/auth/options',r=>r.fulfill({json:{emailEnabled:true}}))
  await page.route('**/auth/account',r=>r.fulfill({json:{emailEnabled:true,email:'a@example.com'}}))
  await page.goto('/settings')
  await expect(page.getByLabel('新用户名')).toHaveCount(0)
  await page.getByRole('button',{name:'修改用户名'}).click()
  await page.getByLabel('新用户名').fill('reader')
  await page.locator('input[name=password]').fill('testing123')
  const change=page.waitForRequest(r=>r.method()==='PUT' && r.url().endsWith('/auth/account'))
  await page.getByRole('button',{name:'保存更改'}).click()
  expect((await change).postDataJSON()).toMatchObject({username:'reader',purpose:'username'})
  await page.route('**/auth/session',r=>r.fulfill({status:401}))
  await page.goto('/login')
  await page.getByText('去注册',{exact:true}).click()
  await expect(page.locator('input[name=email]')).toBeVisible()
  await page.getByText('去登录',{exact:true}).click()
  await page.getByText('忘记密码？').click()
  await page.locator('input[name=email]').fill('reader@example.com')
  await page.locator('input[name=code]').fill('123456')
  await page.locator('input[name=password]').fill('testing456')
  await page.locator('input[name=confirm]').fill('testing456')
  await page.route('**/auth/reset',r=>r.fulfill({status:204}))
  await page.getByText('重置密码',{exact:true}).click()
  await expect(page.getByText('密码已重置，请重新登录')).toBeVisible()
})

test('设置标签独立显示，滚动右栏时导航固定，聊天可直达 Key 管理', async ({page}) => {
  await stubSite(page)
  await page.setViewportSize({width: 1100, height: 560})
  await page.goto('/guide')
  await page.getByRole('link', {name: '配置 Key'}).click()
  await expect(page).toHaveURL(/settings\?tab=key/)
  await expect(page.getByText('DeepSeek API Key', {exact:true})).toBeVisible()
  await expect(page.locator('.account')).toBeHidden()
  const side = page.locator('.rail')
  const before = await side.boundingBox()
  await page.locator('.view').evaluate(el => { el.scrollTop = el.scrollHeight })
  expect(await page.locator('.view').evaluate(el => el.scrollTop)).toBeGreaterThan(0)
  expect(await page.evaluate(() => window.scrollY)).toBe(0)
  expect(await side.boundingBox()).toEqual(before)
  await page.getByRole('link', {name:'账号设置'}).click()
  await expect(page.locator('.account')).toBeVisible()
  await expect(page.locator('#deepseek-key')).toBeHidden()
  await page.setViewportSize({width: 375, height: 667})
  await page.getByRole('button', {name:'修改密码'}).click()
  await expect(page.getByRole('dialog')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toBeHidden()
  for(const tab of ['API Key 管理','账号设置']) {
    await page.getByRole('link',{name:tab}).click()
    expect(await page.locator('.view').evaluate(el=>el.scrollWidth<=el.clientWidth)).toBe(true)
  }
})

test('账号设置里可用已绑定邮箱重置密码，不需要旧密码', async ({page}) => {
  const state = await stubSite(page)
  await page.route('**/auth/account',r=>r.fulfill({json:{emailEnabled:true,email:'a@example.com'}}))
  await page.route('**/auth/email-code',r=>r.fulfill({status:204}))
  await page.route('**/auth/reset',r=>{state.user=null; return r.fulfill({status:204})})
  await page.goto('/settings')
  await page.getByRole('button',{name:'修改密码'}).click()
  await page.getByText('通过邮箱找回密码').click()
  const form = page.getByRole('dialog')
  await expect(form.locator('[name=email]')).toHaveValue('a@example.com')
  await expect(form.locator('[name=password]')).toHaveCount(0)
  const sent = page.waitForRequest('**/auth/email-code')
  await form.getByRole('button',{name:'获取验证码'}).click()
  expect((await sent).postDataJSON()).toEqual({email:'a@example.com',purpose:'reset'})
  await form.locator('[name=code]').fill('123456')
  await form.locator('[name=newPassword]').fill('example-new')
  await form.locator('[name=confirm]').fill('example-new')
  const saved = page.waitForRequest('**/auth/reset')
  await form.getByRole('button',{name:'重置密码'}).click()
  expect((await saved).postDataJSON()).toEqual({email:'a@example.com',purpose:'reset',code:'123456',newPassword:'example-new'})
  await expect(page).toHaveURL(/login$/)
})

test('目录加载期间的滚动优先于旧位置，折叠资料按需渲染', async ({ page }) => {
  const state = await stubSite(page)
  state.folders = [{ id: 'math', name: '数学' }]
  state.documents = Array.from({ length: 30 }, (_, i) => ({
    ...pdf, id: 'doc-' + i, folderId: i < 10 ? 'math' : ''
  }))
  let release
  const pending = new Promise(resolve => { release = resolve })
  await page.route('/api/knowledge-items', async route => {
    await pending
    await route.fulfill({ json: [] })
  })
  await page.goto('/materials')
  const pane = page.locator('main.content')
  const rows = pane.locator('.imported-row')
  await expect(rows).toHaveCount(20)
  await pane.hover()
  await page.mouse.wheel(0, 420)
  const position = () => pane.evaluate(el => el.scrollTop)
  await expect.poll(position).toBeGreaterThan(0)
  release()
  await expect(pane.locator('.loading')).toHaveCount(0)
  await expect.poll(position).toBeGreaterThan(0)
  await pane.locator('[data-folder="math"] > summary .folder-name').click()
  await expect(rows).toHaveCount(30)
  await pane.evaluate(el => { el.scrollTop = 300 })
  await page.locator('.app-topbar .brand').click()
  await expect(page).toHaveURL(/\/guide$/)
  await page.goBack()
  await expect.poll(position).toBe(300)
})

test('固定顶栏在资料库、阅读和聊天页提供唯一的搜索、GitHub 和意见反馈入口', async ({ page }) => {
  const state = await stubSite(page)
  state.folders = [{ id: 'a', name: '机器学习' }]
  state.documents = Array.from({ length: 20 }, (_, i) => ({ ...pdf, id: 'doc-' + i, folderId: 'a' }))
  await page.route('/api/search/index', route => route.fulfill({ json: { done: true } }))
  await page.setViewportSize({ width: 1360, height: 720 })
  const launch = page.getByRole('button', { name: '全局搜索' })
  for (const path of ['/materials?folder=a', '/materials/documents/' + pdfID + '?folder=a', '/guide']) {
    await page.goto(path)
    await expect(launch).toBeVisible()
    await expect(page.locator('.app-topbar .brand')).toHaveText('StudyHarness')
    if (path.startsWith('/materials?')) {
      await page.locator('.imported-row').last().scrollIntoViewIfNeeded()
      expect(await page.locator('.content').evaluate(el => el.scrollTop)).toBeGreaterThan(0)
      expect((await page.locator('.app-topbar').boundingBox()).y).toBe(0)
    }
    if (path.includes('/documents/')) {
      await expect(page.locator('.app-topbar .folder')).toHaveText('机器学习')
    }
    const box = await launch.boundingBox()
    const github = page.getByRole('link', { name: 'GitHub' })
    const feedback = page.getByRole('button', { name: '意见反馈' })
    await expect(github).toBeVisible()
    await expect(feedback).toBeVisible()
    const link = await github.boundingBox()
    const button = await feedback.boundingBox()
    const avatar = await page.locator('.app-topbar .avatar').boundingBox()
    expect(link.x).toBeGreaterThan(box.x + box.width)
    expect(button.x).toBeGreaterThan(link.x + link.width)
    expect(button.x + button.width).toBeLessThan(avatar.x)
    expect(button.y + button.height / 2).toBeCloseTo(box.y + box.height / 2, 0)
    // 搜索移到话题右侧，给对话标题和课件目录留出阅读空间。
    const title = await page.locator('.app-topbar .identity').boundingBox()
    expect(box.width).toBeGreaterThan(350)
    expect(box.x).toBeGreaterThanOrEqual(title.x + title.width - 1)
    expect(box.x + box.width / 2).toBeGreaterThan(680)
    await launch.click()
    await expect(page.getByRole('searchbox')).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('dialog', { name: '全局搜索' })).toBeHidden()
  }
  await page.setViewportSize({ width: 375, height: 720 })
  const mobile = await launch.boundingBox()
  const top = page.locator('.app-topbar')
  expect(mobile.x + mobile.width).toBeLessThanOrEqual((await top.getByText('GitHub').boundingBox()).x)
  const feedback = top.getByRole('button', { name: '意见反馈' })
  for (const width of [375, 320]) {
    await page.setViewportSize({ width, height: 720 })
    await expect(feedback.getByText('意见反馈')).toBeVisible()
    const button = await feedback.boundingBox()
    expect(button.x + button.width).toBeLessThanOrEqual(width)
  }
  await feedback.click()
  await expect(page.getByRole('dialog', { name: '意见反馈' })).toBeVisible()
  await page.getByRole('button', { name: '关闭' }).click()
  await launch.click()
  await expect(page.getByRole('searchbox')).toBeFocused()
})

for (const format of ['PDF', 'PPT', 'PPTX']) {
  test(format + ' 方向键翻页并恢复本页图片高亮', async ({ page }) => {
    await stubSite(page)
    await page.route('**/study-documents/' + pdf.id, route => route.fulfill({ json: { ...pdf, format, pageCount: 2 } }))
    await page.route('**/preview-pdf', route => route.fulfill({ body: samplePDF(true), contentType: 'application/pdf' }))
    await page.route('**/annotations?**', route => route.fulfill({ json: [
      { id: 1, blockKey: 'p-1-v-100-100-200-300', quote: '框选图像', question: '第一张', answer: '图一' },
      { id: 2, blockKey: 'p-1-v-500-100-200-300', quote: '框选图像', question: '第二张', answer: '图二' }
    ] }))
    await page.goto('/materials')
    await page.getByRole('link', { name: '开始阅读源文件' }).click()
    const picker = page.getByLabel('跳转到页码')
    const regions = page.locator('.saved-region')
    await expect(regions).toHaveCount(2)
    for (const [key, target] of [['Up', 1], ['Right', 2], ['Down', 2], ['Left', 1], ['Down', 2], ['Up', 1]]) {
      await page.keyboard.press('Arrow' + key)
      await expect(picker).toHaveValue(String(target))
      await expect(regions).toHaveCount(target === 1 ? 2 : 0)
    }
    await page.getByRole('button', { name: '整页问 AI' }).click()
    await page.locator('#document-question').press('ArrowRight')
    await expect(picker).toHaveValue('1')
  })
}

test('资料拖拽排序后刷新并移动到折叠文件夹', async ({ page }) => {
  const state = await stubSite(page)
  state.folders = [{ id: 'math', name: '数学' }]
  state.documents = [pdf, { ...pdf, id: 'other', filename: 'B.pdf' }]
  await page.route('/api/study-documents/other/folder', route => {
    state.documents[1].folderId = route.request().postDataJSON().folderId
    return route.fulfill({ status: 204 })
  })
  await page.goto('/materials')
  const rows = page.locator('.imported-row')
  await rows.last().dragTo(rows.first(), { targetPosition: { x: 20, y: 5 } })
  await expect(rows.first()).toContainText('B.pdf')
  await page.reload()
  await expect(rows.first()).toContainText('B.pdf')
  const folder = page.locator('[data-folder="math"]')
  await rows.first().dragTo(folder.locator('summary'))
  await expect(folder.locator('.imported-row')).toContainText('B.pdf')
  expect(state.documents[1].folderId).toBe('math')
})

test('笔记拖拽排序与移动到文件夹', async ({ page }) => {
  await stubSite(page)
  const notes = [1, 2].map(messageId => ({ messageId, title: '笔记' + messageId, content: '正文', annotationCount: 0 }))
  await page.route('/api/notes/folders', route => route.fulfill({ json: [{ id: 9, name: '数学' }] }))
  await page.route('/api/notes?*', route => route.fulfill({ json: notes }))
  await page.route('/api/notes/2', route => {
    Object.assign(notes[1], route.request().postDataJSON())
    return route.fulfill({ status: 204 })
  })
  await page.goto('/notes')
  const rows = page.locator('.list .row')
  await rows.last().dragTo(rows.first(), { targetPosition: { x: 20, y: 5 } })
  await expect(rows.first()).toContainText('笔记2')
  await page.reload()
  await expect(rows.first()).toContainText('笔记2')
  const folder = page.locator('.group').filter({ hasText: '数学' })
  await rows.first().dragTo(folder)
  await expect(folder.locator('small')).toHaveText('1')
  await folder.locator('.choose').click()
  await expect(rows).toHaveCount(1)
  expect(notes[1].folderId).toBe(9)
})

for (const library of ['materials', 'notes']) {
  test(library + ' 文件夹拖动不叠加卡片并保存顺序', async ({ page }) => {
    const state = await stubSite(page)
    const materials = library === 'materials'
    const folders = ['机器学习', '马原', '英语'].map((name, i) => ({ name, id: materials ? String(i + 1) : i + 1 }))
    state.folders = folders
    await page.route('/api/notes/folders', route => route.fulfill({ json: folders }))
    await page.route('/api/notes?*', route => route.fulfill({ json: [] }))
    await page.goto('/' + library)
    const rows = page.locator(materials ? '.branch > summary[draggable="true"]' : '.group[draggable="true"]')
    await expect(rows).toHaveCount(3)
    const first = rows.first()
    const last = rows.last()
    const name = '英语'
    const target = await first.boundingBox()
    await last.locator('.library-grip').hover()
    await page.mouse.down()
    await page.mouse.move(target.x + 36, target.y + 5, { steps: 12 })
    await expect(first).toHaveAttribute('data-drop', 'before')
    await expect(page.locator('.library-drag-card')).toHaveCount(0)
    await page.mouse.up()
    await expect(first).toContainText(name)
    await page.reload()
    await expect(first).toContainText(name)
    await expect(page.locator(materials ? '.branch[open][data-folder="3"]' : '.group.selected').filter({ hasText: '英语' })).toHaveCount(0)
  })
}

test('导航提示卡片支持悬停、键盘聚焦和关闭', async ({ page }) => {
  await stubSite(page)
  await page.goto('/materials')
  const todo = page.locator('.rail [aria-label="待办"]')
  const tip = page.getByRole('tooltip')
  await todo.hover()
  await expect(tip).toContainText('待复习')
  await expect(todo).not.toHaveAttribute('title')
  const box = await tip.boundingBox()
  expect(box.x).toBeGreaterThan((await todo.boundingBox()).x + 40)
  await page.keyboard.press('Escape')
  await expect(tip).toHaveCount(0)
  await page.mouse.move(300, 300)
  await page.locator('.rail [aria-label="笔记"]').focus()
  await page.keyboard.press('Tab')
  await expect(tip).toContainText('待办')
  await page.keyboard.press('Tab')
  await expect(tip).toContainText('作答记录')
})

const comparison = [
  '### 一个对照记法', '', '| |信号量（低级通信）|高级通信|', '|---|---|---|',
  '|传什么|少量控制信息|大量数据|', '|谁管细节|用户自己设计同步与数据传递|操作系统（通信命令）|',
  '|对用户|不透明|透明|', '|编程复杂度|高|大大降低|', '',
  '> **透明** 表示系统封装细节。', '', '- 发送', '- 接收', '', '```', 'x'.repeat(120), '```'
].join('\n')

async function checkComparison(root, { annotation = false } = {}) {
  const table = root.locator('table')
  await expect(table).toBeVisible()
  await expect(table.locator('th')).toHaveText(['', '信号量（低级通信）', '高级通信'])
  await expect(table.locator('tbody tr')).toHaveCount(4)
  await expect(table.locator('tbody tr').nth(2).locator('td')).toHaveText(['对用户', '不透明', '透明'])
  const cell = table.locator('td').first()
  if (annotation) {
    await expect(cell).toHaveCSS('border-left-style', 'none')
    await expect(cell).toHaveCSS('border-bottom-style', 'solid')
    await expect(cell).toHaveCSS('padding-left', '2px')
  } else {
    await expect(cell).toHaveCSS('border-left-style', 'solid')
    await expect(cell).toHaveCSS('padding-left', '10px')
  }
  await expect(root.locator('blockquote strong')).toHaveText('透明')
  await expect(root.locator('ul li')).toHaveText(['发送', '接收'])
  await expect(root.locator('pre')).toHaveCSS('overflow-x', 'auto')
  expect(await root.evaluate(el => el.scrollWidth <= el.clientWidth + 1)).toBe(true)
}

test('Markdown 端到端：聊天分段响应', async ({ page }) => {
  await stubSite(page)
  await page.route('/api/conversations/demo/messages', r => r.fulfill({ json: { messages: [] } }))
  await page.route('/api/ai/chat/stream', r => r.fulfill({
    contentType: 'text/event-stream',
    body: comparison.match(/[\s\S]{1,13}/g).map(text => 'event: delta\ndata: '+JSON.stringify({ text })+'\n\n').join('') +
      'event: done\ndata: {"messageId":42}\n\n'
  }))
  await page.goto('/guide/demo')
  await page.locator('.chat-room textarea').fill('对比两种通信')
  await page.getByRole('button', { name: '发送', exact: true }).click()
  await checkComparison(page.locator('.chat-room .text-seg.md'))
})

test('Markdown 端到端：导入后阅读正文', async ({ page }) => {
  await stubSite(page)
  await page.goto('/materials')
  const picker = page.waitForEvent('filechooser')
  await page.getByRole('button', { name: '导入文件到未分类' }).click()
  await (await picker).setFiles({
    name: '公式复习.md', mimeType: 'text/markdown', buffer: Buffer.from(comparison)
  })
  await page.getByRole('button', { name: '开始阅读源文件' }).click()
  await checkComparison(page.locator('.doc-body'))
})

test('Markdown 端到端：PDF 侧栏批注', async ({ page }) => {
  await stubSite(page)
  await page.route('**/annotations?**', r => r.fulfill({ json: [
    { id: 1, blockKey: 'p-1-v', quote: '整页图像', question: '怎么记？', answer: comparison }
  ] }))
  await page.goto('/materials')
  await page.getByRole('link', { name: '开始阅读源文件' }).click()
  await checkComparison(page.locator('[data-annotation-id="1"] .document-answer'), { annotation: true })
})

test('Markdown 端到端：测验提交判分与求助', async ({ page }) => {
  await stubSite(page)
  await page.route('/api/quiz/conversations/demo', r => r.fulfill({ json: {
    conversationId: 'demo', questions: [{ questionId: 1, kind: 'EXPLAIN', target: '通信', text: '比较通信方式' }]
  } }))
  await page.route('/api/quiz/1/attempt', r => r.fulfill({ json: {
    verdict: 'PASS', attemptNo: 1, feedback: comparison
  } }))
  await page.route('/api/quiz/1/help', r => r.fulfill({
    json: r.request().method() === 'GET' ? [] : { answer: comparison }
  }))
  await page.goto('/quiz/demo')
  await page.locator('.q textarea').fill('高级通信对用户透明')
  await page.getByRole('button', { name: '提交作答' }).click()
  await checkComparison(page.locator('.feedback'))
  await page.getByRole('button', { name: '求助' }).click()
  await page.locator('.drawer input').fill('具体怎么区分？')
  await page.getByRole('button', { name: '提问' }).click()
  await checkComparison(page.locator('.drawer .ai .md'))
})

test('旧版讲义自然排序、筛选、恢复位置和导图双向定位', async ({page})=>{
  await stubSite(page)
  const files=['第10章.pdf','第2章.pdf'].map((name,i)=>({name,id:i?'second':'last',pages:50,missing:[]}))
  const points=Array.from({length:16},(_,id)=>({
    file:id===0?0:1,source:17-id,topic:id===0?'调度':'进程',
    title:id===0?'高响应比优先':'知识点 '+id,tag:id===0?'重点':'普通',detail:'讲解'
  }))
  const calls=[]
  await page.route('/api/study-guides/*',r=>{
    calls.push(r.request().method())
    return r.fulfill({json:{id:pdfID,title:'操作系统',complete:true,body:{files,points,links:[],view:'notes'}}})
  })
  await page.goto('/materials/guides/'+pdfID)
  const chapters=page.locator('article > details > summary')
  await expect(chapters.first()).toContainText('第2章')
  await expect(page.locator('article [open]')).toHaveCount(0)
  await chapters.first().click()
  await page.locator('article details details summary').click()
  await expect(page.locator('article h3').first()).toHaveText('知识点 15')
  const paper=page.locator('.paper')
  await paper.evaluate(el=>el.scrollTop=330)
  await page.reload()
  await expect.poll(()=>paper.evaluate(el=>el.scrollTop)).toBe(330)
  const search=page.getByRole('searchbox')
  await search.fill('响应比')
  await expect(page.locator('article h3')).toHaveText('高响应比优先')
  await search.clear()
  await page.getByLabel('筛选重点').selectOption('重点')
  await expect(chapters).toHaveCount(1)
  await page.getByLabel('筛选重点').selectOption('全部')
  await page.getByText('在导图中查看').first().click()
  const leaf=page.locator('.leaf.located')
  await expect(leaf).toBeInViewport()
  await expect(leaf).toContainText('知识点 15')
  const pos=await paper.boundingBox(), before=await leaf.boundingBox()
  await page.mouse.move(pos.x+10,pos.y+10)
  await page.mouse.down()
  await page.mouse.move(pos.x+130,pos.y+50,{steps:5})
  await page.mouse.up()
  await expect.poll(async()=>Math.round((await leaf.boundingBox()).x-before.x)).toBe(120)
  await page.mouse.wheel(0,-100)
  await expect.poll(async()=>(await leaf.boundingBox()).width).toBeGreaterThan(before.width)
  await page.getByText('全屏',{exact:true}).click()
  await page.keyboard.press('Escape')
  await page.getByText('回到中心').click()
  await page.getByText('适应屏幕').click()
  await leaf.click()
  await page.getByText('在讲义中查看').click()
  await expect(page.locator('article .located h3')).toHaveText('知识点 15')
  await expect(page.locator('article .located')).toBeInViewport()
  await page.getByText('思维导图',{exact:true}).click()
  await page.getByText('全部展开',{exact:true}).click()
  await page.getByText('全部收起',{exact:true}).click()
  const chapter=page.locator('.tree .branch').first()
  const rect=await chapter.boundingBox()
  await chapter.click()
  await expect.poll(async()=>Math.abs((await chapter.boundingBox()).y-rect.y)).toBeLessThan(2)
  await page.setViewportSize({width:390,height:844})
  await page.getByText('适应屏幕').click()
  const touch=await page.context().newCDPSession(page)
  await touch.send('Emulation.setTouchEmulationEnabled',{enabled:true})
  const mobile=await paper.boundingBox()
  const gesture=(type,xs)=>touch.send('Input.dispatchTouchEvent',{
    type,touchPoints:xs.map((x,id)=>({x:mobile.x+x,y:mobile.y+30,id}))
  })
  const initial=await chapter.boundingBox()
  await gesture('touchStart',[30,110])
  await gesture('touchMove',[20,180])
  await gesture('touchEnd',[])
  await expect.poll(async()=>(await chapter.boundingBox()).width).toBeGreaterThan(initial.width)
  const start=await chapter.boundingBox()
  await gesture('touchStart',[30])
  await gesture('touchMove',[120])
  await gesture('touchEnd',[])
  await expect.poll(async()=>(await chapter.boundingBox()).x-start.x).toBeGreaterThan(60)
  expect(calls).toEqual(['GET','GET'])
})

test('批注版本隔离、审查、原图追问及采纳', async ({ page }) => {
  await stubSite(page)
  const root = { id: 1, blockKey: 'p-1-v-0-0-500-500', quote: '框选图像', question: '解答', answer: '旧答案', selectedVersion: 1, versionCount: 1 }
  const notes = [root, { ...root, id: 2, parentId: 1, parentVersion: 1, question: '旧追问', quote: '旧答案' }]
  const versions = [{ version: 1, answer: root.answer, kind: 'initial', reviews: [] }]
  await page.route('**/annotations?**', r => r.fulfill({ json: notes }))
  await page.route('**/annotations/1/versions', r => r.fulfill({ json: { selected: root.selectedVersion, versions } }))
  await page.route('**/annotations/1/regenerate', r => {
    expect(r.request().postDataBuffer().includes('image/jpeg')).toBeTruthy()
    versions.push({ version: 2, answer: '新答案', kind: 'regenerate', reviews: [] })
    root.versionCount++
    return r.fulfill({ json: { version: 2 } })
  })
  await page.route('**/annotations/1/reviews', r => {
    expect(r.request().postDataBuffer().includes('"version":2')).toBeTruthy()
    versions[1].reviews.push({ id: 5, verdict: '发现错误', report: '核对时长' })
    root.reviewed = true
    return r.fulfill({ json: { reviewId: 5 } })
  })
  await page.route('**/annotations/1/selected-version', r => {
    root.selectedVersion = r.request().postDataJSON().version
    root.answer = versions[root.selectedVersion - 1].answer
    return r.fulfill({ json: root })
  })
  await page.route('**/annotations/ask', r => {
    const body = r.request().postDataBuffer()
    expect(body.includes('image/jpeg') && body.includes('"parentVersion":2')).toBeTruthy()
    notes.push({ ...root, id: 3, parentId: 1, parentVersion: 2, question: '新追问', answer: '已核对' })
    return r.fulfill({ json: notes.at(-1) })
  })
  await page.goto('/materials')
  await page.getByRole('link', { name: '开始阅读源文件' }).click()
  await expect(page.locator('.sheet canvas')).toBeVisible()
  const card = page.locator('[data-annotation-id="1"]')
  const click = name => card.getByRole('button', { name, exact: true }).click()
  await click('重新生成')
  await expect(card).toContainText('新答案')
  await expect(card.locator('.fold-toggle')).toHaveCount(0)
  await click('审查')
  await expect(card).toContainText('核对时长')
  await click('追问')
  await page.locator('#document-follow-up').fill('新追问')
  await page.locator('.follow-up-ask .send').click()
  await expect(page.locator('[data-annotation-id="3"]')).toBeVisible()
  await click('上一版')
  await expect(page.locator('[data-annotation-id="2"]')).toBeVisible()
  await expect(card).not.toContainText('核对时长')
  await click('对比')
  await page.getByRole('dialog').getByText('采纳此版').click()
  await expect(card).toContainText('已采纳')
  await page.reload()
  await expect(card).toContainText('新答案')
})

test('对话和导航共用侧栏，进入课件自动收起，临时展开后返回资料库恢复导航', async ({ page }) => {
  const state = await stubSite(page)
  state.documents = [{ ...pdf, format: 'PPTX', filename: '导数.pptx' }]
  await page.route('/api/study-documents/' + pdf.id, r => r.fulfill({ json: state.documents[0] }))
  await page.route('/api/conversations', r => r.fulfill({ json: { conversations: [
    { conversationId: 'a', title: '导数', updatedAt: new Date().toISOString() },
    { conversationId: 'b', title: '极限', updatedAt: '2024-01-01T08:00:00Z' }
  ] } }))
  await page.route('**/conversations/*/messages', r => r.fulfill({ json: { messages: [] } }))
  await page.goto('/guide')
  const menu = page.locator('.rail')
  const toggle = page.locator('.app-topbar .toggle')
  const title = page.locator('.app-topbar .topic')
  await expect(title).toHaveText('导数')
  await expect(menu.getByText('今天')).toBeVisible()
  await menu.getByRole('button', { name: '极限' }).click()
  await expect(title).toHaveText('极限')
  await menu.getByRole('button', { name: '新对话' }).click()
  await expect(title).toHaveText('新对话')
  await menu.getByRole('link', { name: '资料库' }).click()
  await expect(page.locator('.history')).toHaveCount(0)
  await expect(menu).toBeVisible()
  const read = page.getByRole('link', { name: '开始阅读源文件' })
  await read.click()
  await expect(toggle).toHaveAttribute('aria-expanded', 'false')
  await expect(menu).toBeHidden()
  const sheet = page.locator('.sheet')
  await expect(sheet).toBeVisible()
  await page.locator('.reader-body').evaluate(el => Promise.all(el.getAnimations().map(a => a.finished)))
  const original = await sheet.boundingBox()
  await toggle.click()
  await expect(menu.getByRole('button', { name: '收起导航栏' })).toBeFocused()
  expect(await sheet.boundingBox()).toEqual(original)
  await page.keyboard.press('Escape')
  await expect(toggle).toBeFocused()
  await page.getByText('← 返回').click()
  await expect(menu).toBeVisible()
  await toggle.click()
  await expect(menu).toBeHidden()
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await read.click()
  await expect(page.locator('.reader-body')).toHaveCSS('animation-name', 'none')
  await page.getByText('← 返回').click()
  await expect(read).toBeVisible()
  await expect(menu).toBeHidden()
  await toggle.click()
  await expect(menu).toBeVisible()
})

test('窄屏对话可以从抽屉切换，正文和输入框不超出屏幕', async ({ page }) => {
  await stubSite(page)
  await page.route('/api/conversations/demo/messages', route => route.fulfill({ json: { messages: [
    { messageId: 1, role: 'ASSISTANT', type: 'ANSWER', content: '中文回答和公式 $x^2$' }
  ] } }))
  await page.setViewportSize({ width: 375, height: 740 })
  await page.goto('/guide/demo')
  await expect(page.locator('.rail')).toBeHidden()
  const avatar = await page.locator('.msg-row .avatar').boundingBox()
  const body = await page.locator('.bubble.ai').boundingBox()
  expect(body.y).toBeGreaterThanOrEqual(avatar.y + avatar.height)
  for (const width of [320, 375, 768]) {
    await page.setViewportSize({ width, height: 667 })
    for (const css of ['.app-topbar', '.view', '.messages', '.composer-box']) {
      expect(await page.locator(css).evaluate(el => el.scrollWidth <= el.clientWidth + 1)).toBe(true)
    }
  }
  await page.getByRole('button', { name: '展开导航栏' }).click()
  await page.getByRole('button', { name: '新对话' }).click()
  await expect(page.locator('.rail')).toBeHidden()
  await expect(page.locator('.empty')).toBeVisible()
})

test('新对话不预载公式解析器，提问后仍能显示公式与操作栏', async ({ page }) => {
  await stubSite(page)
  await page.route('/api/conversations', r => r.fulfill({ json: r.request().method() === 'POST'
    ? { conversationId: 'demo' } : { conversations: [] } }))
  await page.route('/api/ai/chat/stream', r => r.fulfill({
    contentType: 'text/event-stream',
    body: 'event: delta\ndata: {"text":"函数 $x^2$"}\n\nevent: done\ndata: {"messageId":42}\n\n'
  }))
  const modules = []
  page.on('request', req => {
    if (req.url().includes('/utils/chatSegments.js')) modules.push(req.url())
  })
  await page.goto('/guide')
  await expect(page.locator('.empty')).toBeVisible()
  expect(modules).toHaveLength(0)
  await page.locator('.chat-room textarea').fill('举例')
  await page.getByRole('button', { name: '发送', exact: true }).click()
  await expect(page.locator('.bubble .katex')).toBeVisible()
  await expect(page.locator('.answer-actions').getByRole('button', { name: '把这轮做成题' })).toBeVisible()
  expect(modules).toHaveLength(1)
})
