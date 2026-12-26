import { test, expect } from '@playwright/test'
import { randomBytes } from 'node:crypto'
import {shot,signUp,submit} from './helpers'

test.beforeEach(async ({page,baseURL})=>{
  if(!/^http:\/\/127\.0\.0\.1:\d+$/.test(baseURL||'')) throw Error('仅对本机隔离演示实例运行')
  await page.goto('/')
  await expect(page.getByTestId('post-card').first()).toBeVisible()
})
test('联想不生成，原文、追问、返回、换标签与窄屏可用',async ({page})=>{
  const answers:string[]=[]
  page.on('request', req=>{if(req.url().endsWith('/search/answer')) answers.push(req.postDataJSON().question)})
  await shot(page,'01-home')
  const suggestions=page.waitForResponse(r=>r.url().includes('/search/suggest?'))
  await page.locator('input[type=search]:visible').first().fill('项目')
  await suggestions
  expect(answers).toHaveLength(0)
  await submit(page)
  const paragraphs=page.getByTestId('paragraph')
  await expect(paragraphs).toHaveCount(2)
  await expect(paragraphs.first()).toContainText('node_modules/')
  await expect(paragraphs.last()).toContainText('fd --no-ignore')
  await expect(page.getByTestId('post-card').first()).toBeVisible()
  // 生成正文晚于引用到达。等待最后一帧后再验证导航返回和多轮凭据。
  await expect(page.getByTestId('initial-result')).toHaveAttribute('data-code','ok',{timeout:33000})
  await shot(page,'02-answer')
  await page.getByRole('button',{name:'展开来源'}).click()
  await expect(page.getByTestId('source')).toHaveCount(2)
  await shot(page,'03-sources')
  await page.evaluate(()=>window.scrollTo(0,160))
  const y=await page.evaluate(()=>window.scrollY)
  await paragraphs.first().getByRole('link',{name:'[1]',exact:true}).click()
  await expect(page).toHaveURL(/revision=\d+#L3$/)
  await expect(page.locator('#L3')).toContainText('.gitignore')
  await expect(page.locator('#L3')).toBeInViewport()
  await shot(page,'04-citation')
  await page.goBack()
  await expect(paragraphs.first()).toBeVisible()
  await expect.poll(()=>page.evaluate(()=>window.scrollY)).toBeCloseTo(y,0)
  expect(answers).toHaveLength(1)
  await page.getByRole('button',{name:'继续追问'}).click()
  await page.getByLabel('追问内容').fill('对照步骤怎么验证？')
  await page.getByLabel('追问内容').press('Enter')
  await expect(page.getByTestId('follow-result').getByTestId('paragraph').first()).toContainText('--no-ignore')
  await shot(page,'05-follow')
  expect(answers).toHaveLength(2)
  await page.getByRole('button',{name:'筛选标签 数据库',exact:true}).first().click()
  await expect(page.getByText(/社区暂未找到可靠答案/)).toBeVisible()
  await expect(paragraphs).toHaveCount(0)
  await shot(page,'06-empty')
  await page.goto('/')
  await page.setViewportSize({width:390,height:844})
  await expect(page.getByTestId('post-card').first()).toBeVisible()
  await shot(page,'07-mobile')
  await submit(page)
  await expect(paragraphs).toHaveCount(2)
  await expect(page.getByTestId('post-card').first()).toBeVisible()
  expect(await page.evaluate(()=>document.body.scrollWidth<=window.innerWidth)).toBe(true)
  await shot(page,'08-mobile-search')
})

test('切换搜索取消旧流，停止与重试不阻塞帖子',async({page})=>{
  const first=page.waitForRequest(r=>r.url().endsWith('search/answer'))
  await submit(page,'Git')
  await first
  await submit(page)
  await expect(page.getByTestId('paragraph')).toHaveCount(2)
  await expect(page.getByTestId('paragraph').first()).toContainText('node_modules/')
  await page.route('**/search/answer',async route=>{
    // 仅模拟链路变慢，实际返回仍来自真实服务。与评测分开。
    await new Promise(resolve=>setTimeout(resolve,650))
    await route.continue().catch(()=>{})
  })
  await page.getByRole('button',{name:'重试',exact:true}).first().click()
  await page.getByRole('button',{name:'停止',exact:true}).click()
  await expect(page.getByText(/已停止/).first()).toBeVisible()
  await expect(page.getByTestId('post-card').first()).toBeVisible()
  await page.getByRole('button',{name:'重试',exact:true}).first().click()
  await expect(page.getByTestId('paragraph')).toHaveCount(2)
})

test('注册、模板、Markdown 高亮、保存、发帖、搜索、互动与回复', async ({page})=>{
  await signUp(page,'石桥')
  await page.getByRole('link',{name:'发帖',exact:true}).first().click()
  await page.getByRole('button',{name:'排错',exact:true}).click()
  await expect(page.getByLabel('Markdown 正文')).toHaveValue(/复现/)
  const marker='Orbit'+randomBytes(5).toString('hex')
  const title=marker+' 日志轮转后如何只读检查'
  await page.getByLabel('帖子标题').fill(title)
  const body='# 现象\n\n'+marker+' 日志检测先核对目录与轮转时刻，再用只读方式查看大小。\n\n```bash\nls -lh ./logs\n```\n\n<img onerror="alert(1)"> [不安全](javascript:alert(1))'
  await page.getByLabel('Markdown 正文').fill(body)
  await page.getByLabel('添加标签').fill('Linux')
  await page.getByLabel('添加标签').press('Enter')
  await page.getByRole('button',{name:'保存草稿'}).click()
  await expect(page.getByText('草稿已保存').first()).toBeVisible()
  await shot(page,'09-editor')
  await page.getByRole('button',{name:'发布帖子',exact:true}).click()
  await expect(page.getByRole('heading',{name:title})).toBeVisible()
  await expect(page.locator('pre code')).toContainText('ls -lh')
  await expect(page.locator('.prose img[onerror],.prose a[href^=javascript]')).toHaveCount(0)
  await page.getByRole('button',{name:'复制代码'}).click()
  await page.getByRole('button',{name:'点赞',exact:true}).first().click()
  await expect(page.getByRole('button',{name:'取消点赞',exact:true})).toBeVisible()
  await page.getByRole('button',{name:'收藏帖子',exact:true}).first().click()
  await page.getByLabel('评论内容').fill('验证过了，感谢记录。')
  await page.getByRole('button',{name:'发表评论'}).click()
  await page.getByRole('button',{name:'回复',exact:true}).first().click()
  await page.getByLabel('评论内容').fill('刚更新了日志格式。')
  await page.getByRole('button',{name:'发表回复'}).click()
  await expect(page.getByText('刚更新了日志格式。')).toBeVisible()
  await shot(page,'10-discussion')
  await expect.poll(async()=> {
    const response=await page.request.get('/api/v1/search?q='+marker)
    return (await response.json()).items.length
  },{timeout:25000}).toBeGreaterThan(0)
  await submit(page,marker+' 日志检测')
  await expect(page.getByTestId('post-card').first()).toContainText(title)
  await expect(page.getByTestId('paragraph').first()).toContainText(marker)
})

test('返回时原文请求断网应清空旧结论并保留帖子，恢复后可以重试',async({page})=>{
  let answers=0
  page.on('request',r=>{if(r.url().endsWith('/search/answer'))answers++})
  await submit(page)
  const initial=page.getByTestId('initial-result')
  await expect(initial).toHaveAttribute('data-code','ok')
  await initial.getByRole('link',{name:'[1]',exact:true}).click()
  await expect(page.locator('#L3')).toBeInViewport()
  // 仅让授权复核请求断网，不改写任何正文或问答内容。
  await page.route('**/passages?*',r=>r.abort('internetdisconnected'))
  await page.goBack()
  await expect(initial).toHaveAttribute('data-code','unavailable',{timeout:3500})
  await expect(initial).toContainText('核验')
  await expect(page.getByTestId('post-card').first()).toBeVisible()
  await expect(page.getByTestId('paragraph')).toHaveCount(0)
  await expect(page.locator('.citation')).toHaveCount(0)
  expect(answers).toBe(1)
  await page.unroute('**/passages?*')
  await page.getByTestId('answer').getByRole('button',{name:'重试'}).click()
  await expect(initial.getByTestId('paragraph')).toHaveCount(2)
  expect(answers).toBe(2)
})

test('追问复核超时后停止等待，隐藏未核验的旧回答且不重新生成',async({page})=>{
  let answers=0
  page.on('request',r=>{if(r.url().endsWith('/search/answer'))answers++})
  await submit(page)
  const initial=page.getByTestId('initial-result')
  await expect(initial).toHaveAttribute('data-code','ok')
  let release!:()=>void
  const delayed=new Promise<void>(resolve=>{release=resolve})
  await page.route('**/passages?*',async r=>{
    await delayed
    await r.continue().catch(()=>{})
  })
  try{
    await page.getByRole('button',{name:'继续追问'}).click()
    const field=page.getByLabel('追问内容')
    await field.fill('对照步骤是什么？')
    const started=page.waitForRequest(r=>r.url().includes('/passages?'))
    await field.press('Enter')
    await started
    await expect(initial).toHaveAttribute('data-code','timeout',{timeout:15000})
    await expect(initial).toContainText('超时')
    await expect(page.getByTestId('post-card').first()).toBeVisible()
    await expect(page.getByTestId('paragraph')).toHaveCount(0)
    await expect(page.getByTestId('answer')).not.toContainText('正在查找')
    await expect(page.getByTestId('answer').getByRole('button',{name:'重试'})).toBeVisible()
    expect(answers).toBe(1)
  }finally{
    release()
  }
})
