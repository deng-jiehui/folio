// 在独立浏览器上下文验证连续追问、撤销、重试与来源说明。仅请求本机演示站。
import assert from 'node:assert/strict'
import {mkdirSync,readFileSync,writeFileSync} from 'node:fs'
import {chromium,expect} from '@playwright/test'

const root=process.env.XNS_WEB||'http://127.0.0.1:5173'
assert.match(root,/^http:\/\/127\.0\.0\.1:\d{2,5}$/)
const dir=process.env.XNS_CHAT_SHOTS||'tmp/dialog-'+Date.now()
mkdirSync(dir,{recursive:true})
const browser=await chromium.launch({channel:process.env.XNS_BROWSER||'chrome'})
const {question:files}=JSON.parse(readFileSync(new URL('../../scripts/tech-community/demo.json',import.meta.url),'utf8'))
const report={time:new Date().toISOString(),browser:browser.version(),checks:[],requests:[],questions:[]}
const save=()=>writeFileSync(dir+'/actions.json',JSON.stringify(report,null,2)+'\n')
const check=label=>{report.checks.push(label);save();console.log(label)}
try {
  const page=await browser.newPage({viewport:{width:1280,height:940},locale:'zh-CN'})
  const card=page.getByTestId('answer')
  const parts=card.locator('.part')
  const button=name=>page.getByRole('button',{name,exact:true}).first()
  const errors=[]
  page.on('pageerror',e=>errors.push(e.name))
  page.on('request',req=>{
    if(req.url().startsWith('http')&&new URL(req.url()).origin!==root)errors.push('站外请求')
    if(!req.url().endsWith('/api/v1/search/answer'))return
    const {question,follow_up,continuation}=req.postDataJSON()
    report.requests.push({question,follow_up,previous:Boolean(continuation)})
  })
  const finish=async(index)=>{
    const part=parts.nth(index)
    await expect(part).toHaveAttribute('data-code','ok',{timeout:34000})
    await expect(part).toHaveAttribute('data-mode','chat')
    await expect(part.getByTestId('prose')).toBeVisible()
    await expect(parts).toHaveCount(index+1)
    const text=await part.getByTestId('prose').innerText()
    report.questions.push({index,reply:text})
    save()
    return text
  }
  const ask=async(prompt,index)=>{
    const input=page.getByLabel('追问内容')
    if(!index){
      const field=page.locator('input[type=search]:visible').first()
      await field.fill(prompt)
      await field.press('Enter')
    }else{
      if(!await input.isVisible())await button('继续追问').click()
      await input.fill(prompt)
      await button('发送追问').click()
    }
    return finish(index)
  }
  await page.goto(root)
  const query='请用在有序数组里寻找 37 为例，解释二分查找。'
  const original=await ask(query,0)
  assert.match(original,/二分|一半|中间/)
  assert.equal(await parts.first().getByTestId('paragraph').count(),0)
  check('没有对应社区原文也能回答一般知识问题')
  const follow='我上面要找的数字是多少？只回答数字。'
  const second=await ask(follow,1)
  assert.match(second,/\b37\b/)
  const detail='请用一句话说明为什么需要按顺序排列。'
  await ask(detail,2)
  const firstTwo=await parts.evaluateAll(nodes=>nodes.slice(0,2).map(n=>n.innerText))
  check('第二问能指代首问中的数字，第三问继续解释同一算法')
  const posted=page.waitForRequest(req=>req.url().endsWith('/api/v1/search/answer'))
  await button('重新回答最后一问').click()
  await posted
  await button('停止本轮生成').click()
  await expect(parts.last()).toHaveAttribute('data-code','stopped')
  assert.deepEqual(await parts.evaluateAll(nodes=>nodes.slice(0,2).map(n=>n.innerText)),firstTwo)
  check('停止本轮不影响前两轮')
  await button('重新回答最后一问').click()
  await finish(2)
  assert.deepEqual(await parts.evaluateAll(nodes=>nodes.slice(0,2).map(n=>n.innerText)),firstTwo)
  assert.deepEqual(report.requests.map(x=>x.follow_up),['',follow,detail,detail,detail])
  assert.deepEqual(report.requests.map(x=>x.previous),[false,true,true,true,true])
  check('重试只替换最后一轮，保持追问上下文')
  const stale=await page.evaluate(()=>[sessionStorage,localStorage].some(store=>Object.keys(store).length>0)||JSON.stringify(history.state).includes('continuation'))
  assert.equal(stale,false)
  check('新访客对话未写入本地存储、会话存储或地址历史的对话字段')
  await page.evaluate(()=>window.scrollTo({top:0,behavior:'instant'}))
  await page.screenshot({path:dir+'/retry.png',animations:'disabled'})
  await ask(files,0)
  assert.equal(report.requests.at(-1).previous,false)
  await expect(parts.first().getByTestId('paragraph')).toHaveCount(2)
  const answer=await ask('原帖的引用 [1] 中，哪个文件规定了忽略哪些目录？请只给文件名。',1)
  assert.match(answer,/\.gitignore/)
  check('换词清空旧对话，能继续询问新结果中第一条引用')
  await page.evaluate(()=>window.scrollTo({top:0,behavior:'instant'}))
  await card.screenshot({path:dir+'/reference.png',animations:'disabled'})
  await page.setViewportSize({width:320,height:760})
  await button('收起解答').click()
  await expect(parts.last()).not.toBeVisible()
  await button('展开解答').click()
  await expect(parts.last()).toBeVisible()
  assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false)
  assert.equal(report.requests.length,7)
  assert.deepEqual(errors,[])
  check('320 像素窄屏可收起和展开，不触发额外问答，没有站外请求或脚本错误')
}finally{
  save()
  await browser.close()
}
