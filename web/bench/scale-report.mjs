// 在仓库根目录运行，离线复算图表中的每一档 P95，检查浅色、深色与窄屏布局。
import assert from 'node:assert/strict'
import {chromium} from '@playwright/test'
import {readFileSync, mkdirSync} from 'node:fs'
import {pathToFileURL} from 'node:url'
import {resolve} from 'node:path'

const file=resolve('docs/tech-community/SCALE-REPORT.html')
const url=pathToFileURL(file).href
const folder=resolve(process.argv[2]||'tmp/scale-01/reports-'+Date.now())
mkdirSync(folder,{recursive:true})
let checked=0
const browser=await chromium.launch({channel:process.env.XNS_BROWSER||'chrome',headless:true})
try{
  for(const width of [1440,768,390,320]){
    const dark=width===768||width===320
    const page=await browser.newPage({viewport:{width,height:width>=768?1100:844},colorScheme:dark?'dark':'light',locale:'zh-CN'})
    const errors=[]
    page.on('pageerror',e=>errors.push(e.message))
    page.on('request',r=>{if(r.url()!==url)errors.push(r.url().split(':')[0])})
    await page.route('https://**/*',route=>route.abort())
    await page.route('http://**/*',route=>route.abort())
    await page.goto(url,{waitUntil:'load'})
    assert.deepEqual(errors,[])
    await page.screenshot({path:folder+'/report-'+width+'.png',fullPage:true})
    for(const mode of ['keyword','unique','filter','suggest']){
      const d=JSON.parse(readFileSync('docs/tech-community/evidence/scale/full-'+mode+'.json','utf8'))
      await page.locator('[data-mode="'+mode+'"]').click()
      for(const c of [1,5,20]){
        await page.locator('#conc').selectOption(String(c))
        assert.equal(await page.locator('#chart .row').count(),6)
        const r=d.runs.find(r=>r.concurrency===c).summary
        assert.equal((await page.locator('#stat .big').innerText()).trim(),r.p95_ms.toFixed(1))
        const stages=['10k','100k','300k-bounded','1m','15m','full']
        const results=stages.map(stage=>{
          const file='docs/tech-community/evidence/scale/'+stage+'-'+mode+'.json'
          const row=JSON.parse(readFileSync(file,'utf8')).runs.find(item=>item.concurrency===c)
          const ms=row.samples.map(item=>item.ms).sort((a,b)=>a-b)
          return ms[Math.ceil(ms.length*0.95)-1].toFixed(1)
        })
        assert.deepEqual(await page.locator('#chart .row .value').allTextContents(),results)
        assert((await page.locator('#stat').innerText()).includes(r.qps.toFixed(1)))
        assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1))
        checked++
      }
    }
    // 按稳定的面板序号展开，展开之后 :not([open]) 的元素序号会改变。
    for(const panel of await page.locator('details').all()){
      if(await panel.getAttribute('open')===null)await panel.locator('summary').click()
    }
    assert.equal(await page.locator('details:not([open])').count(),0)
    assert.equal(await page.locator('#language tr').count(),6)
    assert.equal(await page.locator('#probes tr').count(),9)
    assert.equal(await page.locator('#ui tr').count(),4)
    assert.equal(await page.locator('#write tr').count(),3)
    const long=JSON.parse(readFileSync('docs/tech-community/evidence/scale/endurance-unique.json','utf8')).runs[0]
    assert.equal(await page.locator('#quarters td').count(),5)
    const times=long.samples.map(r=>r.ms)
    for (let i=0;i<4;i++){
      assert.equal(await page.locator('#quarters td').nth(i+1).innerText(),times.slice(i*5000,(i+1)*5000).sort((a,b)=>a-b)[4749].toFixed(1))
    }
    assert.equal(await page.locator('#extended b').first().innerText(),long.summary.p95_ms.toFixed(1)+' 毫秒')
    assert(!(await page.locator('main').innerText()).match(/NaN|undefined|null\b/))
    assert.equal(await page.locator('#compare tr').count(),3)
    assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1))
    assert.deepEqual(errors,[])
    await page.close()
  }
}finally{await browser.close()}
console.log('图表复验通过，4 种宽度，交互组合',checked,'无外部请求、横向溢出或脚本错误')
