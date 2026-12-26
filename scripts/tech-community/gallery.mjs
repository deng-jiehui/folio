// 只给本机演示库添加自建的技术帖、图片和示例讨论，不接触验收集。
import {randomUUID} from 'node:crypto'
import {readFileSync,existsSync} from 'node:fs'
import assert from 'node:assert/strict'
import {call,publish,save,account,base,waitForHits,evidencePath} from './client.mjs'

const project=process.env.XNS_PROJECT||'xnsfinal'
assert(/^xns(?:demo|final)[a-z0-9-]*$/.test(project))
assert.equal(base,'http://127.0.0.1:18080')
const state='tmp/'+project+'/gallery.json'
const output=evidencePath('demo',project)
const entries=JSON.parse(readFileSync(new URL('gallery.json', import.meta.url)))
const rows=existsSync(state)?JSON.parse(readFileSync(state)):[]
for(const row of rows){
  const current=await call('/posts/'+row.id)
  assert(current.id===row.id&&current.title===row.title,'该批次和当前演示库不一致')
}
for(const entry of entries)if(entry.cover)assert(existsSync(entry.cover),'请先执行 node web/bench/covers.mjs')
const authors=new Map()
async function person(nick){
  if(!authors.has(nick)){
    const user=await account('sample-'+randomUUID().slice(0,16),nick)
    authors.set(nick,user.token)
  }
  return authors.get(nick)
}
const readers=['森森','桥北','顾林','知夏']
for(const [i,e] of [...entries].reverse().entries()){
  if(rows.some(row=>row.key===e.key))continue
  const actor=await person(e.author)
  const created=await publish(actor,e)
  rows.push(created)
  save(state,rows)
  const path='/posts/'+created.id
  const reply=await person(readers[i%readers.length])
  const first=await call(path+'/comments',{method:'POST',token:reply,data:{body:e.comment}})
  if(e.key==='cancel')await call(path+'/comments',{method:'POST',token:actor,data:{body:'是的，在示例里把接收者和缓冲区都拿掉，就是为了让发送分支一直不能就绪。',parent_id:first.id}})
  for(let n=0;n<1+i%4;n++){
    const token=await person(readers[(i+n)%readers.length])
    await call(path+'/like',{token,method:'PUT'})
    if(n%2===0)await call(path+'/fav',{token,method:'PUT'})
  }
  console.log(created.key,'公开版本',created.revision)
}
for(const r of rows){
  await waitForHits(r.title,[r.id])
  const comments=await call('/posts/'+r.id+'/comments')
  assert(comments.items?.length,'缺少演示讨论')
}
save(output+'/gallery.json',{kind:'本机自建演示数据，不参与验收',posts:rows})
console.log(rows.length,'篇演示帖已可检索')
