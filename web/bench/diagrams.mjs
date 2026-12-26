// 根据当前 Go 服务的调用顺序绘制时序图。箭头端点绑定泳道，标签宽度由浏览器实测。
import {chromium} from 'playwright'
import {mkdirSync} from 'node:fs'

const diagrams = {
  publish: {
    lanes: ['作者', 'Go API', 'MinIO', 'MySQL', '消息与消费', 'ES v3'],
    steps: [
      [0, 1, '创建草稿并申请上传'],
      [1, 0, '返回短期上传凭证', true],
      [0, 2, '直传临时文件'],
      [0, 1, '带编辑版本保存'],
      [1, 2, '读临时文件，写独立正式副本'],
      [1, 3, '锁行核对编辑版本，挂接新对象'],
      [0, 1, '按最新编辑版本发布'],
      [1, 3, '同一事务提交发布版本与 outbox'],
      [1, 0, '确认发布', true],
      [3, 4, '转发至 Kafka'],
      [4, 3, '回查当前状态与版本'],
      [4, 2, '公开时读正文，按段落和代码块切分'],
      [4, 3, '向量化前复核权限'],
      [4, 5, '写入正文或撤回标记'],
    ],
  },
  answer: {
    lanes: ['读者', 'Go API', 'ES 与 BGE', 'MySQL', 'MinIO', 'Qwen3'],
    steps: [
      [0, 1, '同时提交列表和问答'],
      [1, 0, '流式发送查找状态', true],
      [1, 2, '共享关键词，另查向量'],
      [1, 3, '批量确认公开状态与版本'],
      [1, 0, '帖子单独返回', true],
      [1, 2, '批取段落，选取证据'],
      [1, 4, '比对当前正文、标题层级与锚点'],
      [1, 3, '模型调用前再核验全部来源'],
      [1, 5, '仅提交脱敏问题与候选原句'],
      [5, 1, '返回选择的证据编号', true],
      [1, 3, '回包后及每个来源和段落发出前复核'],
      [1, 0, '逐条发来源和带引原句', true],
      [1, 0, '复核后结束', true],
      [0, 1, '点引用读指定版本'],
    ],
  },
}
const dir = process.env.XNS_FIGURES || 'docs/tech-community/evidence/figures'
mkdirSync(dir, {recursive: true})
const width = 1230
const height = 1042
const browser = await chromium.launch({channel: process.env.XNS_BROWSER || 'chrome'})
try {
  const page = await browser.newPage({viewport: {width, height}, deviceScaleFactor: 2})
  for (const [name, diagram] of Object.entries(diagrams)) {
    await page.setContent('<!doctype html><meta charset="utf-8"><style>body{margin:0}svg{display:block;font:25px "Microsoft YaHei UI",sans-serif}</style>')
    await page.evaluate(async ({lanes, steps, width, height}) => {
      const root = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
      document.body.appendChild(root)
      root.setAttribute('viewBox', [0,0,width,height].join(' '))
      const draw = (tag, properties, content) => {
        const e = document.createElementNS(root.namespaceURI, tag)
        for (const [key, value] of Object.entries(properties)) e.setAttribute(key, value)
        if (content) e.textContent = content
        root.appendChild(e)
        return e
      }
      const x = i => 118 + i * 199
      const ink = '#1e3a54'
      const jade = '#24665e'
      const label = (cx, y, text, color, bold) => draw('text', {
        x:cx, y, 'text-anchor':'middle', fill:color, 'font-weight':bold?'700':'500',
      }, text)
      lanes.forEach((title, i) => {
        draw('rect', {x:x(i)-91, y:9, width:182, height:60, rx:10, fill:i===1?ink:'#e5edf2'})
        label(x(i), 48, title, i===1?'white':ink, true)
        draw('line', {x1:x(i), x2:x(i), y1:70, y2:height-4, stroke:'#a2b3bd', 'stroke-width':2, 'stroke-dasharray':'6 7'})
      })
      await document.fonts.ready
      steps.forEach(([a, b, text, reply], i) => {
        const y = 130 + i * 68
        const color = reply ? jade : ink
        const dx = Math.sign(b-a)
        draw('line', {x1:x(a), x2:x(b)-dx*6, y1:y, y2:y, stroke:color, 'stroke-width':3, 'stroke-dasharray':reply?'10 6':'none'})
        draw('path', {d:'M'+x(b)+' '+y+'l'+(-dx*15)+' -8v16z', fill:color})
        draw('circle', {cx:x(a), cy:y, r:5, fill:color})
        const t = label((x(a)+x(b))/2, y-14, text, color, false)
        const box = t.getBBox()
        if (box.x<8 || box.x+box.width>width-8 || box.height>45) throw Error(text)
        const bg = draw('rect', {x:box.x-7, y:box.y, width:box.width+14, height:box.height, fill:'white'})
        t.before(bg)
      })
    }, {...diagram, width, height})
    await page.screenshot({path:dir+'/'+name+'.png'})
    if (process.env.XNS_FIGURE_PREVIEW) {
      await page.screenshot({scale:'css', path:'tmp/'+name+'-preview.png'})
    }
  }
} finally {
  await browser.close()
}
