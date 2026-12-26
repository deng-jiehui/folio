import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { randomUUID } from 'node:crypto'
import { account, base, call, demo, evidencePath, publish, save, waitForHits } from './client.mjs'

const project=process.env.XNS_PROJECT||''
const dir=evidencePath('demo',project)
const local='tmp/'+(project?project+'/':'')+'demo-'+new URL(base).port+'.json'
let posts = existsSync(local) ? JSON.parse(readFileSync(local)) : []
const authors = ['沉舟', '木川']
for (const [i, post] of demo.posts.entries()) {
  if (posts.some(p=>p.key===post.key)) continue
  const {token} = await account('demo-'+randomUUID().slice(0,12),authors[i])
  posts.push(await publish(token,post))
  save(local, posts)
}
const ready = await waitForHits(demo.question, posts.map(p=>p.id))
async function run(tag,follow_up) {
  const request_id=randomUUID()
  const q=demo.question
  const [page,stream]=await Promise.all([
    call('/search?'+new URLSearchParams({q,tag}),{headers:{'X-Search-Request':request_id}}),
    call('/search/answer',{raw:true,method:'POST',data:{request_id,question:q,tag,follow_up}}),
  ])
  const events=(await stream.text()).trim().split('\n\n').map(block=>{
    const [event,line]=block.split('\n')
    const data=JSON.parse(line.slice(6))
    // 复验只保存可见内容与计时，不把短期对话凭据写入文件。
    delete data.continuation
    return {event:event.slice(7),...data}
  })
  const sources=events.flatMap(e=>e.sources||[])
  for (const s of sources) {
    const {blocks}=await call('/posts/'+s.post_id+'/passages?revision='+s.revision)
    const block=blocks.find(b=>b.anchor===s.anchor)
    assert(block?.text.includes(s.quote))
    assert.equal(s.url,'/post/'+s.post_id+'?revision='+s.revision+'#'+s.anchor)
  }
  return {tag,follow_up,results:page.items.map(p=>p.id),events}
}
const result=await run('','')
const empty=await run('数据库','')
const follow=await run('Linux','具体验证步骤是什么？')
const info={at:new Date().toISOString(),question:demo.question,ready,posts,result,empty,follow}
save(dir+'/demo.json', info)
for (const i of [result,empty,follow]) {
  const e=i.events.at(-1)
  console.log(i.tag||'全站',e.code,e.mode,e.timings,i.events.filter(x=>x.event==='paragraph').map(x=>x.text))
}
const emitted=result.events.filter(e=>e.event==='paragraph')
assert.equal(emitted.length,2)
assert.match(emitted[0].text,/\.gitignore.*node_modules\//)
assert.match(emitted[1].text,/fd --no-ignore/)
assert.deepEqual(emitted.map(e=>e.citations),[[1],[2]])
assert.deepEqual(result.events.flatMap(e=>e.sources||[]).map(s=>s.post_id),posts.map(p=>p.id))
assert.equal(empty.events.at(-1).code,'insufficient')
assert.equal(follow.events.at(-1).code,'ok')
