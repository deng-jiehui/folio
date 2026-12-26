import { expect, type Page } from '@playwright/test'
import { randomBytes } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

const {question} = JSON.parse(readFileSync(new URL('../../scripts/tech-community/demo.json', import.meta.url), 'utf8'))
const capture = process.env.XNS_SHOTS
export async function shot(page: Page, filename: string) {
  if (!capture) return
  await page.evaluate(() => document.fonts.ready)
  await page.screenshot({path:join(capture,filename+'.png'),animations:'disabled'})
  // 在原始页面直接截取操作区域，正文与验证码等无关信息不进入局部插图。
  const focus:Record<string,string>={
    '11-conflict':'.inline-error',
    '12-withdrawn':'.answer',
    '13-moderation':'.admin-page',
  }
  if(focus[filename]){
    await page.locator(focus[filename]).screenshot({
      path:join(capture,filename+'-detail.png'),animations:'disabled',
    })
  }
}

export async function submit(page:Page, text=question) {
  const box = page.locator('input[type=search]:visible').first()
  await box.fill(text)
  await box.press('Enter')
}

export async function signUp(page:Page, nick:string) {
  const email='ui-'+randomBytes(8).toString('hex')+'@example.test'
  const pass=randomBytes(12).toString('hex')
  await page.getByRole('button',{name:'登录',exact:true}).first().click()
  const dialog=page.getByRole('dialog')
  await dialog.getByRole('button',{name:'注册',exact:true}).click()
  await dialog.getByLabel('邮箱').fill(email)
  await dialog.getByLabel('昵称').fill(nick)
  await dialog.getByLabel('密码',{exact:true}).fill(pass)
  await dialog.getByRole('button',{name:'获取验证码'}).click()
  await expect(dialog.getByLabel('验证码',{exact:true})).toHaveValue(/^\d{6}$/)
  await dialog.getByRole('button',{name:'注册并登录'}).click()
  await expect(dialog).not.toBeVisible()
  return {email, pass}
}


export async function signIn(page:Page, account:{email:string,pass:string}) {
  await page.goto('/')
  await page.getByRole('button',{name:'登录',exact:true}).first().click()
  const dialog=page.getByRole('dialog')
  await dialog.getByLabel('邮箱').fill(account.email)
  await dialog.getByLabel('密码',{exact:true}).fill(account.pass)
  await dialog.getByRole('button',{name:'登录小年书'}).click()
  await expect(page.getByRole('button',{name:'个人菜单'})).toBeVisible()
}
export async function confirm(page:Page,action:string,reason?:string) {
  const dialog=page.getByRole('dialog',{name:action})
  const yes=dialog.getByRole('button',{name:'确认'+action,exact:true})
  if(reason){
    await expect(yes).toBeDisabled()
    await dialog.getByLabel('原因').fill(reason)
  }
  await yes.click()
  await expect(dialog).not.toBeVisible()
}
export async function waitForIndex(page:Page, q:string,id:string,visible=true) {
  await expect.poll(async()=>{
    const data=await page.request.get('/api/v1/search?'+new URLSearchParams({q}))
    if(!data.ok())return 'error'
    return (await data.json()).items.some((item:{id:string})=>item.id===id)
  },{timeout:30000}).toBe(visible)
}
