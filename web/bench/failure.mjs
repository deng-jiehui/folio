// 使用真实问答进程。只调整模型等待时间和开关，不拦截、不伪造接口响应。
import assert from 'node:assert/strict'
import { chromium, expect } from '@playwright/test'
import { mkdirSync, existsSync } from 'node:fs'
import { setTimeout as wait } from 'node:timers/promises'
import { startServer, startPreview, web, corpus, dataDir, decode } from '../../scripts/tech-community/eval-common.mjs'
import { save } from '../../scripts/tech-community/client.mjs'
import { checkReturn } from './return.mjs'

const label=process.argv[2]||'failure'
assert.match(label,/^[a-zA-Z0-9_-]+$/)
const dir=dataDir+'/'+label
assert(!existsSync(dir),'请另选批次名')
mkdirSync(dir,{recursive:true})
const browser=await chromium.launch({headless:true,channel:process.env.XNS_BROWSER||'chrome'})
const q=corpus.cases[0]
const output=[]
let preview
try{
  preview=await startPreview()
  for(const mode of ['hybrid','off']){
    const timeout=mode==='off'?2200:30
    const close=await startServer(mode,timeout)
    const page=await browser.newPage({viewport:{width:1440,height:974},locale:'zh-CN'})
    try{
      let count=0
      page.on('request',req=>{if(req.url().endsWith('/search/answer'))count++})
      await page.addInitScript(()=>{
        const original=window.fetch
        window.fetch=async function(...args){
          const response=await original.apply(window,args)
          if(response.url.endsWith('/search/answer'))window.collected=response.clone().text()
          return response
        }
      })
      await page.goto(web+'/')
      const posts=page.getByTestId('post-card')
      await expect(posts).toHaveCount(20)
      await page.getByRole('button',{name:'加载更多'}).click()
      await expect(posts).toHaveCount(40)
      await page.getByRole('button',{name:'筛选标签 Linux',exact:true}).first().click()
      await expect(page).toHaveURL(/tag=Linux/)
      await expect(posts.first()).toContainText('Linux')
      assert.equal(count,0)
      const box=page.getByRole('searchbox').first()
      await box.fill(q.question)
      await box.press('Enter')
      const part=page.getByTestId('initial-result')
      await expect(part).toHaveAttribute('data-code',mode==='off'?'disabled':'ok')
      await expect(posts.first()).toBeVisible()
      const stream=decode(await page.evaluate(()=>window.collected))
      const row={mode,timeout,q:q.id,code:stream.code,answerMode:stream.mode,timings:stream.timings,requests:count,visiblePosts:await posts.count()}
      output.push(row)
      save(dir+'/checks.json',output)
      assert.equal(count,1)
      if(mode==='off'){
        await expect(part).toContainText('社区解答已关闭')
        assert.equal(stream.timings.model_calls,0)
        assert.equal(stream.timings.searches,0)
      }else{
        assert.equal(stream.timings.fallback,'model_timeout')
        assert.equal(stream.timings.model_calls,1)
        await expect(part).toContainText('已核验原文')
        await expect(part.getByTestId('paragraph')).toContainText(q.claims[0].answer)
        await expect(part.getByRole('link',{name:'[1]',exact:true})).toBeVisible()
        await expect(part).toHaveAttribute('data-mode','extract')
      }
      await page.screenshot({path:dir+'/'+mode+'.png',animations:'disabled'})
      row.afterReturn=await checkReturn(page)
      assert.equal(count,1)
      if(mode==='off'){
        await page.getByRole('link',{name:'退出搜索'}).click()
        await page.getByRole('searchbox').first().fill('Git Go Docker Linux PostgreSQL')
        await page.getByRole('searchbox').first().press('Enter')
        await expect(posts).toHaveCount(20)
        const old=await posts.evaluateAll(list=>list.map(el=>el.dataset.id))
        const more=page.waitForResponse(r=>new URL(r.url()).searchParams.has('cursor')&&r.url().includes('/search?'))
        await page.getByRole('button',{name:'加载更多'}).click()
        assert.equal((await more).status(),200)
        await expect(posts).toHaveCount(40)
        const all=await posts.evaluateAll(list=>list.map(el=>el.dataset.id))
        assert.deepEqual(old,all.slice(0,20))
        assert.equal(new Set(all).size,40)
        assert.equal(count,2)
        row.pagination={first:20,second:40,requestsForSecondPage:0}
      }
      console.log(mode,stream.code,stream.mode,stream.timings.fallback||'无回退',row.visiblePosts,'篇帖子')
      save(dir+'/checks.json',output)
    }finally{
      await page.close()
      await close()
      await wait(200)
    }
  }
}finally{
  if(preview)await preview()
  await browser.close()
}
