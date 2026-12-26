// 用普通访客在同一页面讨论配置变更，验证第八轮仍能沿用主题与最近变更。
import assert from 'node:assert/strict'
import { mkdirSync, writeFileSync } from 'node:fs'
import { chromium, expect } from '@playwright/test'

const root = process.env.XNS_WEB || 'http://127.0.0.1:5173'
assert.match(root, /^http:\/\/127\.0\.0\.1:\d{2,5}$/)
const dir = process.env.XNS_CHAT_SHOTS || 'tmp/chat-long-' + Date.now()
mkdirSync(dir)
const browser = await chromium.launch({ channel: process.env.XNS_BROWSER || 'chrome' })
const steps = [
  ['设计一个日志采集工具，工具名为青禾。请用一句话说明这个工具的用途。', /日志/],
  ['约定默认读取端口是 7412。只回答这个端口号。', /7412/],
  ['约定默认输出格式为 JSON。用一句话说说这种格式的用途。', /JSON|结构化|键值/i],
  ['如果日志要逐行读取，每行一个对象，适合用什么格式？简短回答。', /JSON|NDJSON|逐行/i],
  ['把读取端口改成 8623，端口已经和之前不同。只回答新的值。', /8623/],
  ['改为每 15 秒刷新一次。用一句话概括这个改动。', /15|十五/],
  ['刚才修改后的读取端口是多少？只回答数字。', /8623/],
  ['用一句话说出最初的工具名、现在的读取端口和刷新间隔。', /青禾/],
]
const report = { time: new Date().toISOString(), browser: browser.version(), calls: [], turns: [], problems: [] }
const save = () => writeFileSync(dir + '/memory.json', JSON.stringify(report, null, 2) + '\n')
try {
  const page = await browser.newPage({ viewport: { width: 1366, height: 900 }, locale: 'zh-CN' })
  const card = page.getByTestId('answer')
  const parts = card.locator('.part')
  page.on('pageerror', e => report.problems.push(e.name))
  page.on('request', request => {
    if (request.url().startsWith('http') && new URL(request.url()).origin !== root) report.problems.push('站外请求')
    if (!request.url().endsWith('/api/v1/search/answer')) return
    const { question, follow_up, continuation } = request.postDataJSON()
    report.calls.push({ prompt: follow_up || question, carried: !!continuation })
  })
  await page.goto(root)
  for (const [i, [question, wanted]] of steps.entries()) {
    const input = i ? page.getByLabel('追问内容') : page.locator('.hero input[type=search]')
    if (i && !await input.isVisible()) await page.getByRole('button', { name: '继续追问', exact: true }).click()
    await input.fill(question)
    await input.press('Enter')
    const part = parts.nth(i)
    await expect(part).toHaveAttribute('data-code', /.+/, { timeout: 34000 })
    await expect(parts).toHaveCount(i + 1)
    const code = await part.getAttribute('data-code')
    const reply = await part.getByTestId('prose').count() ? await part.getByTestId('prose').innerText() : ''
    report.turns.push({ question, reply, code })
    save()
    console.log(i + 1, code, reply.slice(0, 90))
    assert.equal(code, 'ok')
    assert.equal(await part.getAttribute('data-mode'), 'chat')
    assert.deepEqual(report.calls[i], { prompt: question, carried: i > 0 })
    assert.match(reply, wanted)
  }
  const last = report.turns.at(-1).reply
  assert.match(last, /8623/)
  assert.match(last, /15|十五/)
  assert.doesNotMatch(last, /7412/)
  assert.equal(report.calls.length, steps.length)
  assert.deepEqual(report.problems, [])
  // 对话高度超过首屏时拉高取景范围，让固定导航栏留在卡片上方。
  const height = await card.evaluate(node => Math.ceil(node.getBoundingClientRect().height))
  await page.setViewportSize({ width: 1366, height: height + 420 })
  await page.evaluate(() => window.scrollTo({ top: 0, behavior: 'instant' }))
  await card.screenshot({ path: dir + '/memory.png', animations: 'disabled' })
} finally {
  save()
  await browser.close()
}
