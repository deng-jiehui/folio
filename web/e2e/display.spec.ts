import {test, expect, type Page} from '@playwright/test'
import {shot, signUp, submit} from './helpers'

async function fits(page:Page){
  await expect.poll(()=>page.evaluate(()=>Math.max(document.documentElement.scrollWidth,document.body.scrollWidth)-innerWidth)).toBeLessThanOrEqual(0)
}

test.beforeEach(async({page,baseURL})=>{
  if(!/^http:\/\/127\.0\.0\.1:\d+$/.test(baseURL||''))throw Error('仅在回环测试库中运行')
  await page.goto('/')
  await expect(page.getByTestId('post-card').first()).toBeVisible()
})
test('桌面完整展示常用筛选，标签浏览和视图切换不触发回答',async({page})=>{
  let answers=0
  page.on('request',r=>{if(r.url().endsWith('/search/answer'))answers++})
  await page.getByRole('button',{name:'列表视图'}).click()
  await expect(page.locator('.post-grid.list')).toBeVisible()
  await page.getByRole('button',{name:'卡片视图'}).click()
  await page.getByRole('button',{name:'筛选标签 Linux',exact:true}).click()
  await expect(page.getByTestId('post-card').first()).toBeVisible()
  await expect(page).toHaveURL(/tag=Linux/)
  expect(answers).toBe(0)
  await submit(page)
  await expect(page.getByTestId('paragraph').first()).toBeVisible()
  await expect(page).toHaveURL(/tag=Linux/)
  await expect(page.locator('.tag-strip .active')).toHaveText('Linux')
  const strip=page.locator('.filtering .tag-strip')
  expect(await strip.evaluate(el=>el.scrollWidth-el.clientWidth)).toBe(0)
  await page.getByRole('button',{name:'收起解答'}).click()
  await expect(page.getByTestId('paragraph').first()).not.toBeVisible()
  await page.getByRole('button',{name:'展开解答'}).click()
  await expect(page.getByTestId('paragraph').first()).toBeVisible()
  expect(answers).toBe(1)
})
test('手机和平板没有整页横向滚动，模板和预览在窄屏可切换',async({page})=>{
  for(const width of [768,390,320]){
    await page.setViewportSize({width,height:740})
    await fits(page)
    await expect(page.locator('.hero .search-go')).toBeInViewport()
  }
  await submit(page)
  await expect(page.getByTestId('paragraph')).toHaveCount(2)
  await fits(page)
  await shot(page,'14-narrow')
  await page.getByRole('link',{name:'小年书首页'}).click()
  await signUp(page,'夏至')
  await page.getByRole('link',{name:'发帖'}).click()
  await page.getByRole('button',{name:'教程',exact:true}).click()
  await expect(page.getByLabel('Markdown 正文')).toHaveValue(/版本/)
  await fits(page)
  await page.getByRole('button',{name:'预览',exact:true}).click()
  await expect(page.locator('.reading .prose')).toBeVisible()
  await fits(page)
  await shot(page,'15-narrow-editor')
  await page.getByRole('button',{name:'编辑',exact:true}).click()
  await expect(page.getByLabel('Markdown 正文')).toHaveValue(/版本/)
})
