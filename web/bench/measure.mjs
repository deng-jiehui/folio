// 在发行构建上真实提交问题。手工标注来自固定题集，浏览器只提供可见时间和接口回包。
import assert from 'node:assert/strict'
import {setTimeout as wait} from 'node:timers/promises'
import {chromium} from 'playwright'
import {createHash} from 'node:crypto'
import {readFileSync} from 'node:fs'
import {web,runDir,corpus,readers,methods,fileFor,prepare,saveResult,finish,startServer,startPreview,decode,empty} from '../../scripts/tech-community/eval-common.mjs'

const dims={width:1440,height:1000}
const label=process.argv[2]
prepare()
const selected=process.argv[3]?.split(',')||methods
const widths=process.argv[4]?.split(',').map(Number)||[1,5]
const limit=Number(process.argv[5]||100)
assert(selected.every(m=>methods.includes(m))&&widths.every(n=>[1,5].includes(n)))
assert(Number.isInteger(limit)&&limit>=1&&limit<=100)
const cases=corpus.cases.slice(0,limit)
const sha=file=>createHash('sha256').update(readFileSync(file)).digest('hex')
const app={webIndex:sha('web/dist/index.html'),api:sha(runDir+'/measure-api.exe')}
const channel=process.env.XNS_BROWSER||'chrome'
const browser=await chromium.launch({channel,headless:true,args:[
  '--disable-background-timer-throttling','--disable-renderer-backgrounding','--disable-backgrounding-occluded-windows',
]})
const started=new Date().toISOString()

async function open(auth){
  const ctx=await browser.newContext({viewport:dims,locale:'zh-CN'})
  try{
    await ctx.addInitScript(({origin,auth})=>{
      if(location.origin!==origin)return
      sessionStorage.setItem('xns.session.v1',JSON.stringify(auth))
      // Chrome 不保证保留已消费的 SSE 正文。只读取问答流的副本，不改写传给应用的响应。
      const actual=window.fetch
      window.fetch=async function(...args){
        const response=await actual.apply(window,args)
        if(new URL(response.url).pathname==='/api/v1/search/answer')window.readAnswer=response.clone().text()
        return response
      }
    },{origin:web,auth})
    const page=await ctx.newPage()
    page.setDefaultTimeout(16000)
    await page.goto(web+'/',{waitUntil:'load'})
    await page.getByRole('button',{name:'个人菜单'}).waitFor()
    await page.getByTestId('post-card').first().waitFor()
    await page.evaluate(async ()=>{
      await document.fonts.ready
      await new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(()=>done())))
    })
    return page
  }catch(e){await ctx.close();throw e}
}

// 只从本次提交的性能标记起算。每帧检查可视区，排除旧 DOM、骨架屏和只有来源的中间态。
function observe(){
  performance.clearMarks('xns-submit')
  performance.clearResourceTimings()
  window.readAnswer=null
  const lastID=document.querySelector('[data-testid="answer"]')?.dataset.requestId
  function visible(el) {
    if(!el||!el.textContent.trim())return false
    const r=el.getBoundingClientRect()
    const css=getComputedStyle(el)
    return r.width>0&&r.height>0&&r.top>=0&&r.top<innerHeight&&r.right>0&&r.left<innerWidth&&css.visibility!=='hidden'&&Number(css.opacity)>0
  }
  const read=selector=>document.querySelector(selector)
  const round=n=>Math.round(n*100)/100
  const began=performance.now()
  const out={}
  window.measuring=new Promise(resolve=>{
    function tick(){
      const now=performance.now()
      if(now-began>15000){resolve({...out,deadline:true});return}
      const mark=performance.getEntriesByName('xns-submit').at(-1)
      const answer=read('[data-testid="answer"]')
      if(!mark||!answer||answer.dataset.requestId===lastID){requestAnimationFrame(tick);return}
      const ms=round(now-mark.startTime)
      const p=read('[data-testid="paragraph"]')
      const link=p?.querySelector('.citation')
      const item=read('[data-testid="post-card"]')
      if(visible(item?.querySelector('h3'))&&out.listMS==null){
        out.listMS=ms
        out.firstID=item.dataset.id
      }
      if(visible(read('.search-page>.empty h3'))&&out.emptyMS==null){
        out.emptyMS=ms
        out.listError=!!read('.search-page>.empty[role=alert]')
      }
      if(visible(p)&&visible(link)&&/^\[1\]$/.test(link.textContent)&&p.textContent.length>link.textContent.length&&out.firstMS==null){
        out.firstMS=ms
        out.firstLink=link.getAttribute('href')
      }
      const result=read('[data-testid="initial-result"]')
      if(result?.dataset.code&&visible(result)&&out.completeMS==null){
        out.completeMS=ms
        out.domCode=result.dataset.code
      }
      if(out.completeMS!=null&&(out.listMS!=null||out.emptyMS!=null)){
        out.domParagraphs=Array.from(document.querySelectorAll('[data-testid="paragraph"]'),node=>node.textContent)
        out.domTop=Array.from(document.querySelectorAll('[data-testid="post-card"]'),node=>node.dataset.id).slice(0,5)
        out.request=answer.dataset.requestId
        resolve(out)
      }else requestAnimationFrame(tick)
    }
    requestAnimationFrame(tick)
  })
}
async function measure(page,c){
  const q=page.getByRole('searchbox',{name:'搜索社区'}).first()
  await q.fill(c.question)
  await page.evaluate(observe)
  const get=page.waitForResponse(r=>new URL(r.url()).pathname==='/api/v1/search'&&new URL(r.url()).searchParams.get('q')===c.question)
  const post=page.waitForResponse(r=>new URL(r.url()).pathname==='/api/v1/search/answer'&&r.request().method()==='POST')
  const [resp,stream]=await Promise.all([get,post,q.locator('..').getByRole('button',{name:'搜索',exact:true}).click()])
  const [ui,list]=await Promise.all([page.evaluate(()=>window.measuring),resp.json()])
  const body=await page.evaluate(()=>window.readAnswer)
  const data=decode(body)
  const top=(list.items||[]).slice(0,5).map(item=>item.id)
  const times=await page.evaluate(()=>{
    const mark=performance.getEntriesByName('xns-submit').at(-1)
    const net=performance.getEntriesByType('resource').filter(r=>r.startTime>=mark.startTime)
    const s=net.find(e=>new URL(e.name).pathname==='/api/v1/search/answer')
    const g=net.find(e=>new URL(e.name).pathname==='/api/v1/search')
    const ms=n=>Number.isFinite(n)?Math.round(n*1000)/1000:null
    return {streamMS:ms(s?.duration),streamEnd:ms(s?.responseEnd-mark.startTime),listHTTP:ms(g?.duration),postStart:ms(s?.startTime-mark.startTime)}
  })
  const {request,domTop,domParagraphs,firstID,firstLink,...rest}=ui
  const row={...data,top,...rest,...times}
  if(times.streamMS!=null&&data.timings)row.transportMS=Number((times.streamMS-data.timings.total_ms).toFixed(3))
  if(row.listMS!=null&&times.listHTTP!=null)row.listRestMS=Number((row.listMS-times.listHTTP).toFixed(3))
  if(!resp.ok()||!Array.isArray(list.items)||top[0]!==firstID||JSON.stringify(top)!==JSON.stringify(domTop))row.listError=true
  const modelled=data.paragraphs.map(p=>p.text+'['+p.citations[0]+']')
  if(!stream.ok()||ui.deadline||ui.domCode!==data.code||request!==stream.request().postDataJSON().request_id||
    request!==resp.request().headers()['x-search-request']||data.code==='ok'&&(ui.firstMS==null||firstLink!==data.sources[0]?.url)||
    JSON.stringify(modelled)!==JSON.stringify(domParagraphs))row.error='页面或请求与回包不一致'
  return row
}

async function group(method,concurrency) {
  const auth=await readers(concurrency)
  const runs=['cold','warm'].map(phase=>({phase,file:fileFor([label,method,concurrency,phase].join('-')),rows:[]}))
  const close=await startServer(method)
  const groupStart=new Date().toISOString()
  try{
    for(let i=0;i<cases.length;i+=concurrency){
      const chunk=cases.slice(i,i+concurrency)
      const pages=[]
      try{
        await Promise.all(chunk.map(async (c,k)=>{pages[k]=await open(auth[k])}))
        for(const run of runs){
          const batch=performance.now()
          await Promise.all(chunk.map(async(c,k)=>{
            let out
            try{out=await measure(pages[k],c)}
            catch(e){
              if(process.env.XNS_DIAG==='1')console.warn(String(e.stack).split('\n').filter((line,i)=>i===0||line.includes('bench/measure.mjs')).map(line=>line.split('?')[0].slice(0,180)).join(' '))
              out={...empty,error:e.name,listError:true}
            }
            const row=saveResult(run.file,c,{method,...out})
            run.rows.push(row)
            if(row.error||row.listError)console.log('浏览器异常',c.id,run.phase,row.error,row.domCode)
          }))
          // 与默认每个读者每秒 2 次的限制保持距离。空闲时间不计入请求耗时。
          await wait(Math.max(0,550-(performance.now()-batch)))
        }
      }finally{
        await Promise.all(pages.filter(Boolean).map(p=>p.context().close()))
      }
      if((i+chunk.length)%20===0)console.log(new Date().toISOString(),method,concurrency,'每组已完成',i+chunk.length)
    }
    for(const run of runs)finish(run.rows,run.file,{...app,protocol:'Chrome 可见帧',started,groupStart,
      browser:browser.version(),viewport:dims,method,concurrency,phase:run.phase,
      definition:'cold 每题新浏览器上下文首提，warm 同页面立即再次提交。服务、依赖和模型常驻。'})
  }finally{await close()}
}
let closePreview
try{
  closePreview=await startPreview()
  for(const method of selected)for(const n of widths)await group(method,n)
}finally{
  if(closePreview)await closePreview()
  await browser.close()
}
