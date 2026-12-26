// 复核页在文件协议下也应可查询、切组、查看原始证据，无需联网。
import {chromium,expect} from '@playwright/test'
import {mkdirSync} from 'node:fs'
import {pathToFileURL} from 'node:url'
import assert from 'node:assert/strict'

const file=pathToFileURL(process.argv[2]||'docs/tech-community/REVIEW.html').href
const out=process.env.XNS_REVIEW_SHOTS||'tmp/review-shots'
mkdirSync(out,{recursive:true})
const browser=await chromium.launch({headless:true,channel:process.env.XNS_BROWSER||'chrome'})
try{
  const context=await browser.newContext({viewport:{width:1440,height:1000},locale:'zh-CN',offline:true})
  const page=await context.newPage()
  const errors=[]
  page.on('pageerror',e=>errors.push(e.name))
  page.on('request',r=>{if(!r.url().startsWith('file:'))errors.push('非文件请求')})
  await page.goto(file)
  const batches=page.locator('#batch')
  const options=await batches.locator('option').allTextContents()
  for(let i=0;i<options.length;i++){
    await batches.selectOption(String(i))
    await expect(page.locator('.case')).toHaveCount(100)
    await expect(page.locator('.group')).toHaveCount(16)
    await page.locator('#scope').selectOption('refuse')
    await expect(page.locator('.case')).toHaveCount(20)
    await page.locator('#scope').selectOption('multi')
    await expect(page.locator('.case')).toHaveCount(10)
    await expect(page.locator('.bubble.mark')).toHaveCount(2)
    await page.getByRole('button',{name:'下一题'}).click()
    await page.getByRole('button',{name:'上一题'}).click()
    console.log(options[i],'核对 100 题、16 组、20 拒答、10 多帖')
  }
  if(options.some(t=>t.endsWith('b03'))){
    await page.goto(file+'#b03/C20/14')
    await expect(page.locator('#groups [aria-pressed=true]')).toHaveAttribute('aria-label','重排 并发 5 冷 拒答')
    const stages=page.locator('#stages')
    await stages.locator('summary').click()
    for(const expected of ['重排 67.892 ms','服务端总计 197.237 ms','重排超时','模型调用 0 次']){
      await expect(stages).toContainText(expected)
    }
    for(const w of [1440,320]){
      await page.setViewportSize({width:w,height:900})
      assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false)
      await stages.screenshot({path:out+'/timeout-'+w+'.png'})
    }
    await page.setViewportSize({width:1440,height:1000})
    console.log('核对 C20 的重排超时、计时和拒答')
  }
  if(options.some(t=>t.endsWith('x01'))){
    await page.goto(file+'#x01/RT16/8')
    await expect(page.locator('#reading')).toContainText('Header.Set')
    await expect(page.locator('.actual .why')).toBeVisible()
    await expect(page.locator('#reading')).toContainText('不参与判分')
    for(const w of [1440,320]){
      await page.setViewportSize({width:w,height:900})
      assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false)
      await page.locator('#reading').screenshot({path:out+'/reading-'+w+'.png'})
    }
    await page.setViewportSize({width:1440,height:1000})
    if(options.some(t=>t.endsWith('x02'))){
      await page.getByRole('link',{name:'同题对照 x02'}).click()
      await expect(page.locator('#reading')).toContainText('Header.Set')
      await expect(page.locator('#groups [aria-pressed=true]')).toHaveAttribute('aria-label',/混合 并发 1 冷/)
    }
    await page.goto(file+'#x01/UX17/4')
    await expect(page.locator('#reading')).toContainText('昨晚')
    console.log('第五套证据审阅提示、失分与拒答显示正常')
  }
  if(options.some(t=>t.endsWith('a01'))&&options.some(t=>t.endsWith('a02'))){
    await page.goto(file+'#a01/LX05/4')
    await expect(page.locator('#detail .tags strong')).toHaveText('LX05',{timeout:1800})
    await expect(page.locator('.why')).toContainText('缺少')
    await page.getByRole('link',{name:'同题对照 a02'}).click()
    await expect(page.locator('#detail .tags strong')).toHaveText('LX05')
    await expect(page.locator('.bubble.actual')).toContainText('tail -n +3')
    await expect(page.locator('.group[aria-pressed="true"]')).toHaveAccessibleName('关键词 并发 1 冷 完整')
    await expect(page).toHaveURL(/#a02\/LX05\/4$/)
    await page.reload()
    await expect(page.locator('#detail .tags strong')).toHaveText('LX05')
    await page.goBack()
    await expect(page.locator('.why')).toContainText('缺少')
    await page.goto(file+'#unknown/bogus/-1')
    await expect(page.locator('.case[aria-pressed=true]')).toHaveCount(1)
    console.log('同题对照、分组链接、刷新和返回已核对')
  }
  await batches.selectOption(String(options.findIndex(t=>t.endsWith('h01'))))
  await page.getByRole('button',{name:'方案对比'}).click()
  const comparison=page.locator('#comparison')
  await expect(comparison).toBeVisible()
  await expect(page.locator('#detail')).toBeHidden()
  await expect(comparison.locator('.timing')).toHaveCount(3)
  await expect(comparison.locator('.score-row')).toHaveCount(4)
  await expect(comparison.locator('.rank-row')).toHaveCount(3)
  await page.getByLabel('并发与冷热').selectOption('1-cold')
  await expect(comparison.locator('.score-row').nth(1)).toContainText('89/97')
  await expect(comparison.locator('.score-row').nth(1)).toContainText('未达标')
  await expect(comparison.locator('.timing').first()).toContainText('P95')
  await page.getByRole('button',{name:'P50',exact:true}).click()
  await expect(comparison.locator('.timing').first()).toContainText('P50')
  await expect(page).toHaveURL(/#h01\/compare\/1-cold\/p50$/)
  await page.reload()
  await expect(comparison).toBeVisible()
  await expect(page.getByLabel('并发与冷热')).toHaveValue('1-cold')
  await expect(page.getByRole('button',{name:'P50',exact:true})).toHaveAttribute('aria-pressed','true')
  await page.getByRole('button',{name:'P95',exact:true}).click()
  for(const w of [1440,768,390,320]){
    await page.setViewportSize({width:w,height:w>390?1000:844})
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false)
    await page.screenshot({path:out+'/compare-'+w+'.png',fullPage:true})
  }
  await page.setViewportSize({width:1440,height:1000})
  await comparison.locator('.score-row').nth(1).getByRole('button').click()
  await expect(page.locator('.why')).toBeVisible()
  await expect(page.locator('.group[aria-pressed=true]')).toHaveAccessibleName('关键词 并发 1 冷 失分')
  await expect(comparison).toBeHidden()
  await page.goBack()
  await expect(comparison).toBeVisible()
  await expect(page).toHaveURL(/#h01\/compare\/1-cold\/p95$/)
  await page.goForward()
  await expect(page.locator('.why')).toBeVisible()
  await page.locator('#scope').selectOption('')
  console.log('实测对比、分位数切换、定位错题及四个宽度已核对')
  await page.locator('#topic').selectOption('Git')
  await page.locator('#scope').selectOption('bad')
  await page.locator('#query').fill('G09')
  await expect(page.locator('.case')).toHaveCount(1)
  await expect(page.locator('.why')).toContainText('额外')
  await expect(page.locator('.bubble.mark')).toContainText('worktree list')
  await page.locator('#detail .actual details summary').last().click()
  await expect(page.locator('#detail .actual details[open] .selected')).toHaveCount(1)
  await expect(page.locator('#detail .actual details[open] .selected')).toContainText('branch')
  await page.locator('#stages summary').click()
  await expect(page.locator('#stages')).toContainText('模型调用 1 次')
  await page.locator('#query').fill('')
  await page.locator('#topic').selectOption('')
  await page.locator('#groups button').nth(1).click()
  await expect(page.locator('.actual')).toContainText(/关闭|停用/)
  await page.locator('#groups button').nth(4).click()
  await expect(page.locator('.why')).toContainText('额外')
  await page.locator('#detail .actual details summary').first().click()
  await expect(page.locator('#detail .actual .selected').first()).toContainText('worktree')
  for(const w of [1440,768,390,320]){
    await page.setViewportSize({width:w,height:w>390?1000:844})
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false)
    await page.screenshot({path:out+'/'+w+'.png',fullPage:true})
  }
  await page.locator('#query').fill('nothing-to-display-123')
  await expect(page.locator('.empty')).toBeVisible()
  assert.deepEqual(errors,[])
  console.log(browser.version(),'无程序错误及站外请求，4 个宽度无横向溢出')
}finally{await browser.close()}
