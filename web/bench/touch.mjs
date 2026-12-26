// 单独用触摸事件走访公开演示站，不创建账号、不改写应用请求。此项是浏览器仿真。
import assert from 'node:assert/strict'
import {mkdirSync,writeFileSync} from 'node:fs'
import {chromium,expect} from '@playwright/test'

const root=process.env.XNS_WEB||'http://127.0.0.1:5173'
assert.match(root,/^http:\/\/127\.0\.0\.1:\d{2,5}$/)
const out=process.env.XNS_TOUCH_SHOTS||'tmp/touch-'+Date.now()
mkdirSync(out,{recursive:true})
const browser=await chromium.launch({channel:process.env.XNS_BROWSER||'chrome',headless:true})
const report={browser:browser.version(),started:new Date().toISOString(),touchEmulation:true,runs:[]}
async function run(width,height){
  const viewport={width,height}
  const ctx=await browser.newContext({viewport,locale:'zh-CN',hasTouch:true,isMobile:true})
  const page=await ctx.newPage()
  const errors=[],screens=[],answers=[]
  const button=name=>page.getByRole('button',{name,exact:true}).first()
  page.on('pageerror',e=>errors.push(e.name))
  page.on('request',r=>{
    const u=new URL(r.url())
    if(u.protocol.startsWith('http')&&u.origin!==root)errors.push('非本机请求')
    if(u.pathname.endsWith('/search/answer')){
      const {tag,request_id,follow_up}=r.postDataJSON()
      answers.push({id:request_id,tag:tag||'',follow:!!follow_up})
    }
  })
  async function snap(step){
    await page.evaluate(()=>document.fonts.ready)
    const size=await page.evaluate(()=>({viewport:innerWidth,content:document.documentElement.scrollWidth}))
    assert.equal(size.viewport,width,step+' 视口设置')
    assert.ok(size.content<=width,step+' 内容横向溢出')
    const name=width+'-'+step+'.png'
    const image=await page.screenshot({animations:'disabled'})
    writeFileSync(out+'/'+name,image,{flag:'wx'})
    screens.push({name,...size})
  }
  try{
    await page.goto(root)
    await expect(page.getByTestId('post-card').first()).toBeVisible()
    await button('登录').tap()
    await button('注册').tap()
    await expect(page.getByRole('dialog')).toBeVisible()
    await expect(button('注册并登录')).toBeVisible()
    await snap('account')
    await expect(button('注册并登录')).toBeInViewport({ratio:0.99,timeout:1400})
    const send=await button('获取验证码').boundingBox()
    assert.ok(send&&send.width>=88&&send.height>=40,'触屏验证码按钮过窄')
    await button('关闭').tap()
    await expect(page.getByRole('dialog')).toHaveCount(0)
    await button('筛选标签 Linux').tap()
    await expect(page).toHaveURL(/tag=Linux/)
    assert.equal(answers.length,0)
    await page.goto(root)
    await button('find 和 fd 的区别').tap()
    const part=page.getByTestId('initial-result')
    const lines=part.getByTestId('paragraph')
    await expect(part).toHaveAttribute('data-code','ok')
    await expect(lines).toHaveCount(2)
    await expect(lines.first()).toContainText('.gitignore')
    await button('收起解答').tap()
    await expect(lines.first()).toBeHidden()
    await expect(page.getByTestId('post-card').first()).toBeVisible()
    await button('展开解答').tap()
    await button('展开来源').tap()
    await expect(page.getByTestId('source')).toHaveCount(2)
    await lines.last().getByRole('link',{name:'[2]',exact:true}).tap()
    await expect(page).toHaveURL(/revision=\d+#L3$/)
    await expect(page.locator('#L3.current')).toContainText('fd --no-ignore')
    await expect(page.locator('#L3.current')).toBeInViewport()
    await snap('source')
    await page.goBack()
    await expect(lines).toHaveCount(2)
    await expect(button('收起来源')).toBeVisible()
    assert.equal(answers.length,1)
    await button('收起来源').tap()
    await button('继续追问').tap()
    await page.getByLabel('追问内容').fill('具体验证步骤是什么？')
    await button('发送追问').tap()
    const follow=page.getByTestId('follow-result')
    await expect(follow).toHaveAttribute('data-code','ok')
    await expect(follow.getByTestId('paragraph').first()).toContainText('fd --no-ignore')
    await follow.scrollIntoViewIfNeeded()
    await snap('follow')
    await button('筛选标签 数据库').tap()
    await expect(part).toHaveAttribute('data-code','insufficient')
    await expect(page.getByTestId('paragraph')).toHaveCount(0)
    await expect(page.getByTestId('source')).toHaveCount(0)
    await snap('insufficient')
    assert.equal(answers.length,3)
    assert.deepEqual(answers.map(a=>a.follow),[false,true,false])
    assert.equal(answers[2].tag,'数据库')
    assert.ok(answers.every(a=>a.id)&&new Set(answers.map(a=>a.id)).size===3)
    assert.deepEqual(errors,[])
    report.runs.push({viewport,screens,requests:answers.length,errors})
    console.log(width,height,'注册面板、标签、收放、第二引用、返回、追问、无证据均通过')
  }finally{await ctx.close()}
}
try{
  for(const [w,h] of [[320,568],[390,844],[768,1024]])await run(w,h)
  report.ended=new Date().toISOString()
  writeFileSync(out+'/touch.json',JSON.stringify(report,null,2)+'\n',{flag:'wx'})
}finally{await browser.close()}
