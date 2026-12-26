import test from 'node:test'
import assert from 'node:assert/strict'
import { excerptText, highlightParts, imagePath, safeLink } from '../src/content.ts'
import { readEvents } from '../src/stream.ts'

test('搜索摘要去掉链接地址，纯链接或被截断的链接回退到帖子简介', () => {
  const intro = '如何给等待中的发送者一条退出路径。'
  const ref = '[<em>Go</em> 语言规范](https://<em>go</em>.dev/ref/spec)'
  assert.equal(excerptText(ref, intro), intro)
  assert.equal(excerptText(ref + ' · [context 文档](https://pkg.<em>go</em>.dev', intro), intro)
  assert.equal(excerptText('按 ' + ref + ' 检查语法。', intro), '按 <em>Go</em> 语言规范 检查语法。')
  assert.equal(excerptText('读取 `a[0]`，处理 **全部** 记录。', intro), '读取 a[0]，处理 全部 记录。')
  assert.equal(excerptText(ref, ''), '<em>Go</em> 语言规范')
  assert.equal(excerptText('比较 file.go 和 main.go', intro), '比较 file.go 和 main.go')
})

test('搜索高亮只保留标记边界，其他内容作为纯文本', () => {
  assert.deepEqual(highlightParts('<img onerror=1><em>Git</em>&'), [
    { text: '<img onerror=1>', hit: false }, { text: 'Git', hit: true }, { text: '&', hit: false },
  ])
  assert.equal(safeLink('javascript:alert(1)'), false)
  assert.equal(safeLink('data:text/html,foo'), false)
  assert.equal(safeLink('https://example.org/doc'), true)
  assert.equal(imagePath('https://example.org/pixel.png', 'abcd'), '')
  assert.equal(imagePath('/api/v1/posts/abcd/images/a.png', 'abcd'), '/api/v1/posts/abcd/images/a.png')
  assert.equal(imagePath('/api/v1/posts/abcd/images/../admin', 'abcd'), '')
})

test('SSE 接收分片中文、回车换行和注释，丢弃其他请求', async () => {
  const raw = ': ping\r\nevent: paragraph\r\ndata: {"request_id":"old","text":"错误"}\r\n\r\nevent: paragraph\ndata: {"request_id":"abc","text":"中文"}\n\nevent: done\ndata: {"request_id":"abc"}\n\n'
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      for (const byte of new TextEncoder().encode(raw)) controller.enqueue(Uint8Array.of(byte))
      controller.close()
    },
  })
  const received: string[] = []
  await readEvents(stream, 'abc', (event, data) => received.push(event + (data.text || '')))
  assert.deepEqual(received, ['paragraph中文', 'done'])
})
test('返回搜索时能还原停用、回退和中断提示，不携带模型或帖子原文', async()=>{
  const { restoredStatus }=await import('../src/stream.ts')
  assert.equal(restoredStatus('ok',false),'')
  assert.match(restoredStatus('ok',true),/已核验原文/)
  assert.match(restoredStatus('disabled',false),/社区解答已关闭/)
  assert.match(restoredStatus('insufficient',false),/社区暂未找到可靠答案/)
  assert.match(restoredStatus('timeout',false),/超时/)
  assert.match(restoredStatus('unavailable',false),/核验/)
  assert.match(restoredStatus('withdrawn',false),/权限或版本/)
  assert.match(restoredStatus('',false),/停止/)
  assert.doesNotMatch(restoredStatus('以输入为准',false),/以输入为准/)
})

test('对话流按请求拼接 Markdown，只读取本轮的续问凭据',async()=>{
  const data=[
    ['prose',{request_id:'x',mode:'chat',text:'**第一点**：讲解。\n'}],
    ['done',{request_id:'other',code:'ok',continuation:'other'}],
    ['prose',{request_id:'x',mode:'chat',text:'第二点。'}],
    ['done',{request_id:'x',code:'ok',continuation:'current'}],
  ] as const
  const bytes=new TextEncoder().encode(data.map(([name,row])=>'event: '+name+'\ndata: '+JSON.stringify(row)+'\n\n').join(''))
  const body=new ReadableStream<Uint8Array>({start(c){
    for(let i=0;i<bytes.length;i+=7)c.enqueue(bytes.slice(i,i+7))
    c.close()
  }})
  let text='',receipt=''
  await readEvents(body,'x',(name,data)=>{
    if(name==='prose')text+=data.text
    if(name==='done')receipt=data.continuation||''
  })
  assert.equal(text,'**第一点**：讲解。\n第二点。')
  assert.equal(receipt,'current')
})

test('没有结束事件时不把中断视为已完成',async()=>{
  const body=new ReadableStream<Uint8Array>({start(c){
    c.enqueue(new TextEncoder().encode('event: prose\ndata: {"request_id":"x","text":"一半"}\n\n'))
    c.close()
  }})
  await assert.rejects(readEvents(body,'x',()=>{}),/中断/)
})
