// 只通过 HTTP 发布验收集。每个发布 ID、修订号和行号均在真实服务上反查，严禁把标签交给回答路径。
import { randomUUID,createHash } from 'node:crypto'
import { readFileSync,existsSync } from 'node:fs'
import { setTimeout as wait } from 'node:timers/promises'
import assert from 'node:assert/strict'
import { account, base, call, publish, save, evidencePath } from './client.mjs'

import {corpusFile} from './corpus.mjs'
const bytes=readFileSync(corpusFile())
const digest=createHash('sha256').update(bytes).digest('hex')
const {cases,posts}=JSON.parse(bytes)
assert.equal(cases.length,100)
assert.equal(cases.filter(i=>i.expected==='ok').length,80)
assert.equal(cases.filter(i=>i.expected==='insufficient'&&i.reason).length,20)
assert.equal(cases.filter(i=>i.claims.length>1).length,10)
assert.equal(new Set(cases.map(c=>c.question)).size,100)
assert.equal(new Set(posts.map(p=>p.key)).size,90)
assert.equal(base,'http://127.0.0.1:23080','仅允许 xnseval 评测专用接口')
const output=evidencePath('evaluation')
const file=output+'/bindings.json'
const bind=existsSync(file)?JSON.parse(readFileSync(file)):{sha256:digest,posts:[]}
assert.equal(bind.sha256,digest,'题集变化时请使用新的环境和结果目录')
if(!bind.posts.length)assert.equal((await call('/feed/latest')).items.length,0,'必须从空的评测库开始')
const writers=[]
const names=['星野','南柯','林野','阿栩','海盐','知秋','豆沙','竹音','风眠','柚子']
for(let i=0;i<posts.length;i++){
  const post=posts[i]
  const editor=i%names.length
  if(bind.posts.some(r=>r.key===post.key))continue
  if(!writers[editor])writers[editor]=await account('author-'+randomUUID().slice(0,15),names[editor])
  const info=await publish(writers[editor].token,post)
  bind.posts.push(info)
  save(file,bind)
  if((i+1)%10===0)console.log('已发布',i+1)
}
for (const item of cases){
  for (const c of item.claims) {
    const target=bind.posts.find(p=>p.key===c.post)
    assert(target?.revision>0)
    const {blocks}=await call('/posts/'+target.id+'/passages?revision='+target.revision)
    const block=blocks.find(b=>b.anchor===c.anchor)
    assert.equal(block?.text,c.answer,item.id+' 原文锚点不一致')
    assert(c.must.every(s=>block.text.includes(s)))
  }
}
let found=[]
for(let trial=0;trial<75;trial++){
  let cursor=''
  found=[]
  do{
    const page=await call('/feed/latest?cursor='+encodeURIComponent(cursor))
    found.push(...page.items.map(p=>p.id))
    cursor=page.next_cursor
  }while(cursor)
  if(found.length>=posts.length)break
  await wait(1000)
}
assert.deepEqual(found.sort(),bind.posts.map(p=>p.id).sort())
console.log('完成发布和逐条反查',found.length,'篇',cases.length,'题',digest)

// 浏览器正式批次需要等完整索引与向量都就绪，首页可见只证明发布成功。
if(process.env.XNS_REQUIRE_VECTORS==='1'){
  const count=async query=>{
    const response=await fetch('http://127.0.0.1:24200/folio_posts_read/_count',{
      method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({query}),redirect:'error',signal:AbortSignal.timeout(4000),
    })
    if(!response.ok)return 0
    const data=await response.json()
    return data.count
  }
  let indexed=0,embedded=0
  for(let i=0;i<120;i++){
    indexed=await count({match_all:{}})
    embedded=await count({exists:{field:'embedding'}})
    if(indexed===posts.length&&embedded===posts.length)break
    await wait(1000)
  }
  assert.equal(indexed,posts.length)
  assert.equal(embedded,posts.length)
  save(output+'/seed-check.json',{checked:new Date().toISOString(),digest,indexed,embedded,bound:bind.posts.length})
  console.log('ES 可检索',indexed,'向量',embedded)
}
