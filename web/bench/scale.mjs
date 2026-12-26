// 在本机发行站计时，保留真实搜索和点开正文的结果。绝不向第三方站点发出请求。
import assert from 'node:assert/strict'
import {setTimeout as pause} from 'node:timers/promises'
import {existsSync,mkdirSync,readFileSync,writeFileSync} from 'node:fs'
import {chromium,expect} from '@playwright/test'

const site=process.env.XNS_WEB||'http://127.0.0.1:5186'
assert.match(site,/^http:\/\/127\.0\.0\.1:\d{2,5}$/)
const out=process.argv[2]||'tmp/scale-01/browser-'+Date.now()
assert(!existsSync(out),'请使用新的结果目录')
mkdirSync(out,{recursive:true})
const browser=await chromium.launch({channel:process.env.XNS_BROWSER||'chrome',headless:true})
const report={at:new Date().toISOString(),browser:browser.version(),cases:[],issues:[]}
const fromBench=process.argv[3]
const terms=fromBench?[...JSON.parse(readFileSync(fromBench,'utf8')).queries.map(item=>item.q),'go语言有什么特点']:['linux kernel','git merge','mysql index','docker compose','python pandas','permission denied','http request','bash','go语言有什么特点','postgresql']
try{
  for(const width of [1440,390]){
    const page=await browser.newPage({
      viewport:{width,height:width===1440?960:844},
      isMobile:width===390,hasTouch:width===390,locale:'zh-CN',
    })
    await page.route('**/*',async route=>{
      const u=new URL(route.request().url())
      if(u.origin===site||['blob:','data:'].includes(u.protocol))return route.continue()
      report.issues.push('站外请求')
      await route.abort()
    })
    page.on('pageerror',err=>report.issues.push(err.name))
    page.on('response',res=>{
      if(new URL(res.url()).pathname==='/api/v1/search/answer'&&!res.ok())report.issues.push('解答接口 '+res.status())
    })
    page.setDefaultTimeout(15000)
    await page.goto(site+'/',{waitUntil:'load'})
    await page.getByTestId('post-card').first().waitFor()
    const input=page.getByRole('searchbox',{name:'搜索社区'}).first()
    for(const q of terms){
      // 浏览器一次提交也会触发独立的解答接口，遵守访客频率限制，停顿不计入响应时间。
      await pause(650)
      await input.fill(q)
      const resp=page.waitForResponse(r=>{
        const u=new URL(r.url())
        return u.pathname==='/api/v1/search'&&u.searchParams.get('q')===q
      })
      await page.evaluate(()=>{
        performance.clearMarks('xns-submit')
        const prev=document.querySelector('[data-testid=answer]')?.dataset.requestId
        window.scaleResult=new Promise(resolve=>{
          function tick(){
            const mark=performance.getEntriesByName('xns-submit').at(-1)
            const answer=document.querySelector('[data-testid=answer]')
            const card=document.querySelector('[data-testid=post-card]')
            const title=card?.querySelector('h3')?.getBoundingClientRect()
            if(mark&&answer&&answer.dataset.requestId!==prev&&title?.height>0&&title.top<innerHeight&&title.bottom>0){
              resolve({id:card.dataset.id,ms:Math.round(performance.now()-mark.startTime)})
              return
            }
            requestAnimationFrame(tick)
          }
          requestAnimationFrame(tick)
        })
      })
      await input.press('Enter')
      const response=await resp
      assert.equal(response.status(),200)
      const data=await response.json()
      assert(data.items.length>0)
      const visible=await page.evaluate(()=>Promise.race([window.scaleResult,
        new Promise(resolve=>setTimeout(()=>resolve(null),12000))]))
      assert.equal(visible?.id,data.items[0].id)
      const card=page.getByTestId('post-card').first()
      await expect(card.locator('h3')).toContainText(data.items[0].title,{useInnerText:true})
      const overflow=await page.evaluate(()=>document.documentElement.scrollWidth-innerWidth)
      assert(overflow<=1,'搜索页横向溢出')
      // 解答收完再提交下一个查询。计时值已在首帖实际进入视口的动画帧中固定。
      const answer=page.getByTestId('answer')
      await answer.getByRole('button',{name:'重试'}).waitFor({timeout:65000})
      await expect(answer).not.toContainText('请求较多')
      const state=await page.getByTestId('initial-result').evaluate(node=>({
        code:node.dataset.code,mode:node.dataset.mode,
        generated:!!node.querySelector('[data-testid=prose]'),citations:node.querySelectorAll('.citation').length
      }))
      report.cases.push({width,q,count:data.items.length,render_ms:visible.ms,answer:state})
      if(q==='git merge'||q==='go语言有什么特点'){
        const key=q==='git merge'?'search':'go'
        await page.screenshot({path:out+'/'+key+'-'+width+'.png'})
      }
    }
    await page.getByTestId('post-card').first().locator('h3').click()
    await page.waitForURL('**/post/*')
    const article=page.locator('article.article')
    const credit=article.getByRole('link',{name:'原问题',exact:true}).first()
    await credit.waitFor()
    assert.match(await credit.getAttribute('href'),/^https:\/\/[a-z.]+\/q\/\d+$/)
    await expect(article.getByRole('link',{name:/CC BY-SA/}).first()).toBeVisible()
    assert(await page.evaluate(()=>document.documentElement.scrollWidth-innerWidth<=1),'原文页横向溢出')
    await page.screenshot({path:out+'/detail-'+width+'.png'})
    await page.close()
  }
  assert.deepEqual(report.issues,[])
} finally {
  writeFileSync(out+'/browser.json',JSON.stringify(report,null,2)+'\n')
  await browser.close()
}
console.log('浏览器检查通过，结果卡片可见耗时（毫秒）',report.cases.map(c=>c.render_ms))
