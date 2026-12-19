import request from '../api/request.js'
import { getBrowserKeyExpiry, recognizeFile } from '../api/browserKey.js'
import { studyPdfUrl } from '../api/studyDocuments.js'
import { currentUserId } from '../stores/auth.js'

export const requestedStarts = new Set()
const timeout = 295000
export const tags = ['普通','资料强调','重点','易错','例题']
export const listGuides = () => request.get('/study-guides')
export const fetchGuide = id => request.get('/study-guides/'+encodeURIComponent(id))

export async function saveGuide(guide) {
  guide.revision = await request.put('/study-guides/'+guide.id,guide)
}

export function newGuide(group, view) {
  const instruction = '详细整理各章知识，突出资料强调、易混概念、重复例题和同类题型，保留公式、参数与解题步骤。'
  return {
    id:crypto.randomUUID(), folder:group.folder?.id || '', title:group.name+' · 复习资料',
    revision:0, complete:false,
    body:{view,instruction,recognition:"auto",points:[],links:[],files:group.items.map(doc=>({
      id:doc.id || doc.documentId, name:doc.filename || doc.docTitle,
      pages:doc.pageCount || 0, sections:doc.sections?.map(s=>s.knowledgeItemId) || [],
      done:0, missing:[], vision:{}, analyzed:0
    }))}
  }
}

export async function analyze(mode,text,instruction,signal,image='') {
  return request.post('/study-guides/analyze',{mode,text,instruction,image},{signal,timeout:190000})
}

class InvalidModelArray extends Error {}

function array(text) {
  const raw=text.trim().replace(/^```(?:json)?\s*/i,'').replace(/\s*```$/,'')
  try {
    const value=JSON.parse(raw)
    if (Array.isArray(value)) return value
  } catch { /* keep completed batches */ }
  throw new InvalidModelArray('模型返回的结构不完整，可继续重试当前批次')
}

const clean = text => text.replace(/\[header\]|\[footer\]/gi,'').split('\n')
  .filter((s,i,lines)=>!i || s.trim()!==lines[i-1].trim()).join('\n').trim()

function useful(text) {
  return text.replace(/\[(image|text|title|header|footer)\]|HENAN UNIVERSITY|第\s*\d+\s*[页章]|[\s\d\p{P}]/giu,'').length
}

async function readPages(file,mode,signal,progress) {
  const path='/study-documents/'+file.id+'/extraction'
  const cached=mode==='vision' ? [] : await request.get(path,{signal})
  const { openPdf,renderPdfPage }=await import('./pdfPreview.js')
  let pdf
  const open=async()=>pdf ||= await openPdf(studyPdfUrl(file.id),signal)
  async function read() {
    if (mode==='vision') return Array(file.pages).fill('')
    if (cached.length) return cached
    if (mode!=='ocr') {
      const source=await open(), pages=[]
      let needsOCR=false
      for (let i=1;i<=source.numPages;i++) {
        signal.throwIfAborted()
        const page=await source.getPage(i)
        const content=await page.getTextContent()
        const text=clean(content.items.map(item=>(item.str||'')+(item.hasEOL?'\n':' ')).join(''))
        if (useful(text)<24 || /�{2,}/.test(text)) needsOCR=true
        pages.push(text)
        page.cleanup()
      }
      // Avoid a full OCR charge for a short cover slide. Inspect sparse pages visually instead.
      if (!needsOCR || pages.filter(t=>useful(t)<24 || /�{2,}/.test(t)).length<=pages.length*.15) return pages
    }
    progress('正在识别整份课件 · '+file.name)
    let result
    if (getBrowserKeyExpiry()) {
      const res=await fetch(studyPdfUrl(file.id),{signal})
      if (!res.ok) throw Error('未能读取课件')
      result=await recognizeFile(await res.blob(),signal)
    }
    return request.post(path,{result},{signal,timeout})
  }
  return {
    read, async picture(n) {
      const canvas=await renderPdfPage(await open(),n,signal)
      const url=canvas.toDataURL('image/jpeg',.89)
      canvas.width=canvas.height=0
      return url
    },
    close:()=>pdf?.destroy()
  }
}

export function chunks(pages) {
  const batches=[]
  let batch=[],size=0
  pages.forEach((page,index)=>{
    const chars=Array.from(page)
    for (let i=0;i<chars.length;i+=8500) {
      const text=chars.slice(i,i+8500).join('')
      if (batch.length && (size+text.length>10500 || batch.length>=14)) {
        batches.push(batch);batch=[];size=0
      }
      batch.push({source:index+1,text})
      size+=text.length
    }
  })
  if (batch.length) batches.push(batch)
  return batches
}

async function processFile(guide,file,index,signal,progress,checkpoint) {
  const body=guide.body
  const reader=file.pages ? await readPages(file,body.recognition,signal,progress) : null
  const pages=[]
  try {
    if (reader) {
      const raw=await reader.read()
      if (raw.length!==file.pages) throw Error('页数与原件不一致')
      for (let i=0;i<raw.length;i++) {
        let text=clean(raw[i])
        const n=i+1
        if (useful(text)<24 || /�{2,}|\[(table|formula|figure)\]|甘特图|流程图|示意图|状态转换图/i.test(text)) {
          if (!file.vision[n]) {
            progress(file.name+' · 看图分析第 '+n+' 页')
            file.vision[n]=await analyze('vision','第 '+n+' 页',body.instruction,signal,await reader.picture(n))
            await checkpoint()
          }
          text+='\n图像解读：'+file.vision[n]
        }
        pages.push(text)
      }
    } else {
      for (const id of file.sections) {
        const section=await request.get('/knowledge-items/'+id,{signal})
        if (section.documentId!==file.id) throw Error('章节归属发生变化')
        pages.push(section.content)
      }
    }
  } finally { await reader?.close() }
  const batches=chunks(pages)
  if (!batches.length) throw Error('没有可分析的内容')
  file.total=batches.length
  while (file.done<batches.length) {
    const batch=batches[file.done]
    progress(file.name+' · 提取知识点 '+(file.done+1)+' / '+batches.length)
    const text=await analyze('points',JSON.stringify(batch),body.instruction,signal)
    const points=array(text).map(p=>{
      const source=Number(p.source)
      const entry=batch.find(item=>item.source===source)
      if (!entry || typeof p.title!=='string' || !p.title.trim() || typeof p.detail!=='string' || !p.detail.trim()) {
        throw Error('知识点缺少有效的原文定位，请重试该批次')
      }
      const evidence=typeof p.evidence==='string' && p.evidence && entry.text.includes(p.evidence) ? p.evidence : ''
      const tag=tags.includes(p.tag) ? p.tag : '普通'
      return {file:index,source,topic:String(p.topic||'本章要点'),title:p.title,detail:p.detail,
        tag:tag==='资料强调'&&!evidence?'重点':tag,evidence,exercise:String(p.exercise||'')}
    })
    if (!points.length) file.missing.push([batch[0].source,batch.at(-1).source].join('–'))
    body.points.push(...points)
    file.done++
    file.analyzed=batch.at(-1).source
    await checkpoint()
  }
}

// Compare compact titles and exercise signatures across files, not entire source PDFs.
async function compare(body,signal,progress,checkpoint) {
  const topics=body.points.map((p,id)=>({id,title:p.title.slice(0,90),question:(p.exercise || "").slice(0,150)}))
  topics.sort((a,b)=>Number(!!b.question)-Number(!!a.question)||a.title.localeCompare(b.title,'zh-CN'))
  body.compared ||= 0
  let size=100
  while (topics.length-body.compared>=2) {
    const remaining=topics.length-body.compared
    const count=remaining===size+1 ? size-1 : Math.min(size,remaining)
    const batch=topics.slice(body.compared,body.compared+count)
    let links
    // Retry the same range twice, then reduce the window without advancing the cursor.
    for (let attempt=0; ; attempt++) {
      signal.throwIfAborted()
      progress('比对知识点与重复题型 · 本批 '+count+' 个'+(attempt?' · 重试 '+attempt+'/2':''))
      try {
        links=array(await analyze('compare',JSON.stringify(batch),body.instruction,signal))
        break
      } catch (error) {
        signal.throwIfAborted()
        if (!(error instanceof InvalidModelArray)) throw error
        if (attempt<2) continue
        if (count<=25) throw error
        size=Math.max(25,Math.ceil(count/2))
        break
      }
    }
    if (!links) continue
    signal.throwIfAborted()
    const start=body.links.length
    for (const link of links) {
      if (!['同题复现','同类题型','知识关联'].includes(link?.kind) || !Array.isArray(link.ids)) continue
      const ids=[...new Set(link.ids.filter(id=>batch.some(t=>t.id===id)))]
      if (ids.length>=2) body.links.push({kind:link.kind,reason:String(link.reason||''),ids})
    }
    body.compared+=batch.length
    try { await checkpoint() } catch (error) {
      body.links.length=start
      body.compared-=batch.length
      throw error
    }
  }
}

export function generate(guide,signal,progress) {
  if (!navigator.locks) return runBatches(guide,signal,progress)
  return navigator.locks.request('study-guide-'+currentUserId.value,{ifAvailable:true},lock=>{
    if (!lock) throw Error('其他页面正在生成，请先暂停那个任务')
    return runBatches(guide,signal,progress)
  })
}

async function runBatches(guide,signal,progress) {
  const account=currentUserId.value
  async function checkpoint(){
    if (currentUserId.value!==account) throw Error('账号已切换，请重新打开')
    await saveGuide(guide)
  }
  const latest=await fetchGuide(guide.id)
  if (latest.revision!==guide.revision) throw Error('其他页面已保存，请刷新后查看')
  signal.throwIfAborted()
  const {body}=guide
  for (const [i,file] of body.files.entries()) {
    if (file.total && file.done===file.total) continue
    signal.throwIfAborted()
    progress('读取 '+(i+1)+' / '+body.files.length+' · '+file.name)
    await processFile(guide,file,i,signal,progress,checkpoint)
  }
  if (!body.points.length) throw Error('未提取到有效知识点，请检查源文件')
  signal.throwIfAborted()
  // Publish both reading views independently of optional cross-file comparisons.
  if (!guide.complete) {
    guide.complete=true
    body.comparisonPending=body.points.length-(body.compared||0)>1
    try { await checkpoint() } catch (error) {
      guide.complete=false
      delete body.comparisonPending
      throw error
    }
  }
  if (!body.comparisonPending) return
  await compare(body,signal,progress,checkpoint)
  signal.throwIfAborted()
  body.comparisonPending=false
  try { await checkpoint() } catch (error) {
    body.comparisonPending=true
    throw error
  }
}
