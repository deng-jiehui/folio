// 从普通列表打开一篇文章再返回。真实关闭或模型回退的提示也应可恢复。
import assert from 'node:assert/strict'
import {expect} from '@playwright/test'

export async function checkReturn(page){
  const part=page.getByTestId('initial-result')
  const card=page.getByTestId('post-card').first()
  const code=await part.getAttribute('data-code')
  const message=await part.locator('.answer-status').innerText()
  const paragraphs=await part.getByTestId('paragraph').allTextContents()
  const count=paragraphs.length
  assert(message&&['disabled','ok'].includes(code))
  let repeated=0
  const countAnswer=r=>{if(r.url().endsWith('/search/answer'))repeated++}
  page.on('request',countAnswer)
  try{
    await card.locator('.card-content').click()
    await expect(page.locator('.article h1')).toBeVisible()
    await page.goBack()
    await expect(card).toBeVisible()
    await expect(part).toHaveAttribute('data-code',code)
    await expect(part.locator('.answer-status')).toHaveText(message,{timeout:3500})
    await expect(part.getByTestId('paragraph')).toHaveCount(count)
    assert.deepEqual(await part.getByTestId('paragraph').allTextContents(),paragraphs)
    assert.equal(repeated,0)
    return {code,count,repeated,prompt:message}
  }finally{
    page.off('request',countAnswer)
  }
}
