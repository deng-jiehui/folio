// 在真实浏览器中提交原问题，保留用户可见内容、耗时和证据，不保存对话凭据。
import assert from 'node:assert/strict'
import {existsSync,mkdirSync,writeFileSync} from 'node:fs'
import {chromium,expect} from '@playwright/test'

const root=process.env.XNS_WEB||'http://127.0.0.1:5173'
assert.match(root,/^http:\/\/127\.0\.0\.1:\d{2,5}$/)
const dir=process.env.XNS_CHAT_SHOTS||'tmp/chat-'+Date.now()
assert(!existsSync(dir),'必须使用新的记录目录')
mkdirSync(dir,{recursive:true})
const browser=await chromium.launch({channel:process.env.XNS_BROWSER||'chrome'})
const report={at:new Date().toISOString(),browser:browser.version(),cases:[]}
const question='go语言有什么特点'
const prompts=[question,'针对你刚才说的并发，给一个最小可运行的 Go 例子，代码里用 channel。','把上面的例子改成带超时的版本，解释改了哪里。']
const save=()=>writeFileSync(dir+'/conversation.json',JSON.stringify(report,null,2)+'\n')
try{
  for(const width of [1440,390]){
    const page=await browser.newPage({viewport:{width,height:width>600?1000:844},isMobile:width<600,hasTouch:width<600,locale:'zh-CN'})
    const problems=[],questions=[]
    page.on('pageerror',e=>problems.push(e.name))
    page.on('request',r=>{
      if(r.url().startsWith('http')&&new URL(r.url()).origin!==root)problems.push('站外请求')
      if(r.url().endsWith('/api/v1/search/answer')){
        const {question,follow_up,continuation,tag}=r.postDataJSON()
        questions.push({question,follow_up,tag,prior:Boolean(continuation)})
      }
    })
    // 原页面在读到结束事件后取消 reader，Chrome 的调试接口可能已无法返回响应体。
    // 旁读同一响应的只读副本，不重发请求，也不改变页面收到的流。
    await page.addInitScript(()=>{
      const original=window.fetch.bind(window)
      window.chatMetrics=[]
      window.fetch=async(...args)=>{
        const res=await original(...args)
        if(new URL(res.url).pathname==='/api/v1/search/answer'){
          window.chatMetrics.push(res.clone().text().then(body=>{
            const rows=body.split(/\r?\n/).filter(x=>x.startsWith('data: ')).map(x=>JSON.parse(x.slice(6)))
            const last=rows.at(-1)
            return {n:rows.length,code:last?.code,mode:last?.mode,timings:last?.timings,continued:!!last?.continuation}
          }))
        }
        return res
      }
    })
    const run={width,questions,problems,turns:[]}
    report.cases.push(run)
    await page.goto(root)
    const box=page.locator('.hero input[type=search]')
    const card=page.getByTestId('answer')
    const parts=card.locator('.part')
    for(const [i,prompt] of prompts.entries()){
      const ask=i?page.getByLabel('追问内容'):box
      if(i&&!await ask.isVisible())await page.getByRole('button',{name:'继续追问',exact:true}).click()
      await ask.fill(prompt)
      // 在页面的动画帧中记录可见内容和终态，避免 Playwright 自动重试间隔扩大计时。
      await page.evaluate(index=>{
        window.reading=new Promise(resolve=>{
          const t=performance.now()
          let visibleMS=0
          function frame(){
            const now=Math.round(performance.now()-t)
            const part=document.querySelectorAll('[data-testid=answer] .part')[index]
            const content=part?.querySelector('[data-testid=prose],[data-testid=paragraph]')
            const rect=content?.getBoundingClientRect()
            if(!visibleMS&&rect&&rect.width>0&&rect.height>0&&rect.top<innerHeight&&rect.bottom>0&&content.textContent.trim())visibleMS=now
            if(part?.dataset.code||now>36000)return resolve({visibleMS,elapsedMS:now})
            requestAnimationFrame(frame)
          }
          requestAnimationFrame(frame)
        })
      },i)
      await ask.press('Enter')
      const part=parts.nth(i)
      await expect(part).toBeVisible()
      const {visibleMS,elapsedMS:ms}=await page.evaluate(()=>window.reading)
      await expect(part).toHaveAttribute('data-code',/.+/,{timeout:3000})
      const record={prompt,visibleMS,elapsedMS:ms,response:await page.evaluate(index=>window.chatMetrics[index],i),text:await part.innerText(),links:await part.locator('a.citation').evaluateAll(as=>as.map(a=>a.getAttribute('href')))}
      run.turns.push(record)
      save()
      console.log(width,i,record.response?.mode,record.response?.code,ms,record.text.slice(0,68))
      assert.equal(await parts.count(),i+1)
      assert.equal(questions.length,i+1)
      assert.equal(questions[i].question,question)
      assert.equal(questions[i].prior,i>0)
      assert.equal(questions[i].follow_up,i?prompt:'')
      assert.equal(record.response.code,'ok')
      assert.equal(record.response.mode,'chat')
      assert.equal(record.response.timings.model_calls,1)
      assert(record.response.continued)
      assert(record.response.n>3)
      assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false)
      assert.equal(await part.locator('[data-testid=prose] a,[data-testid=prose] img').count(),0)
      if(i===0){
        assert(record.visibleMS>0)
        const summaries=page.getByTestId('post-card').locator('.excerpt')
        await expect(summaries.first()).toBeVisible()
        assert.doesNotMatch((await summaries.allInnerTexts()).join('\n'),/\]\(https?:\/\//)
        await page.screenshot({path:dir+'/search-'+width+'.png',animations:'disabled'})
        await card.screenshot({path:dir+'/overview-'+width+'.png',animations:'disabled'})
        assert(record.text.length>125)
        assert.match(record.text,/并发|协程|goroutine/i)
        assert.match(record.text,/类型|编译/)
        assert.doesNotMatch(record.text,/\]\(https?:|AI 补充|<think>|追问一次/)
        assert(await part.locator('li,strong').count()>=3)
      }else{
        await part.screenshot({path:dir+'/turn-'+i+'-'+width+'.png',animations:'disabled'})
        await expect(part.locator('pre code').first()).toContainText(/chan\b/)
        if(i===2)await expect(part.locator('pre code').first()).toContainText(/time\.|WithTimeout|WithDeadline/)
        record.code=await part.locator('pre code').allTextContents()
        save()
        const program=record.code[0]
        assert.match(program,/package\s+main/)
        assert.match(program,/\bgo\s+(?:func|\w+)\s*\(/,'示例没有启动并发任务')
        assert.match(program,/<-/)
        if(i===1)assert.doesNotMatch(program,/time\.After|WithTimeout|WithDeadline/,'最小例子预先加入了用户没要求的超时')
        if(i===2){
          assert.match(program,/\bselect\s*\{/)
          const resultName=program.match(/(\w+)\s*:=\s*make\(chan /)?.[1]
          if(resultName)assert(!program.includes('close('+resultName+')'),'此单次接收示例不应提前关闭仍可能发送的结果通道')
          assert.match(program,/make\(chan\s+[\w.]+\s*,\s*\d+\)|\.Done\(\)|<-\s*(?:cancel|quit|done)/,'超时后发送者可能永久阻塞')
        }
      }
    }
    const link=card.locator('a.citation').first()
    if(await link.count()){
      const title=await link.getAttribute('title')
      const target=await link.getAttribute('href')
      assert.match(target,/^\/post\/[\w-]+\?revision=\d+#L\d+$/)
      await link.click()
      await expect(page.locator('.passage.current')).toBeVisible()
      run.source={title,anchor:new URL(page.url()).hash,passage:await page.locator('.passage.current').innerText()}
      await page.goBack()
      await expect(parts).toHaveCount(3)
      await expect(parts.last()).toHaveAttribute('data-code','ok')
      assert.equal(questions.length,3)
      for(const [index,item] of run.turns.entries())assert.equal(await parts.nth(index).innerText(),item.text)
    }
    assert.deepEqual(problems,[])
    save()
    await page.close()
  }
}finally{save();await browser.close()}
