// 离线复核页仅包含合成评测数据和计时，不依赖运行中的数据库或模型。
import assert from 'node:assert/strict'
import {createHash} from 'node:crypto'
import {readFileSync,writeFileSync} from 'node:fs'
import {resolve} from 'node:path'
import {fileURLToPath} from 'node:url'
import {corpusFile} from './corpus.mjs'
import {judge} from './judge.mjs'
import {verifyCoverage} from './statistics.mjs'

const root='docs/tech-community/'
const read=file=>readFileSync(file,'utf8')

export function serializeReview(value){
  return JSON.stringify(value).replaceAll('<','\\u003c')
}

export function reviewBatch(folder,batch,corpus,name,readData=read){
  const base=root+'evidence/'+folder+'/'
  const raw=readFileSync(corpusFile(corpus))
  const {posts,cases}=JSON.parse(raw)
  const report=JSON.parse(readData(base+batch+'-report.json'))
  const bind=JSON.parse(readData(base+'bindings.json'))
  const digest=createHash('sha256').update(raw).digest('hex')
  assert.equal(report.digest,digest)
  assert.equal(bind.sha256,digest)
  assert.equal(report.label,batch)
  assert.equal(report.batches.length,16)
  // 这些补充说明只进入离线复核页，和评分、服务端检索相互隔离。
  const reading=corpus==='v5'?JSON.parse(read(root+'evidence/checks/fresh-reading.json')):null
  if(reading){
    assert.equal(reading.digest,digest,'复核提示与题集不符')
    assert.deepEqual(Object.keys(reading.notes).sort(),cases.map(c=>c.id).sort())
  }
  const pub=new Map(bind.posts.map(p=>[p.key,p]))
  const names=new Map(bind.posts.map(p=>[p.id,p.key]))
  const original=new Map(posts.map(p=>[p.key,p]))
  const catalogue=Object.fromEntries(bind.posts.map(({key,id,title,revision})=>{
    const post=original.get(key)
    assert.equal(post.title,title)
    return [key,{id,title,revision,body:post.body}]
  }))
  assert.equal(Object.keys(catalogue).length,posts.length)
  const groups=[],seen=new Set()
  const rows=cases.map(c=>({
    id:c.id,topic:c.topic,kind:c.kind,question:c.question,reason:c.reason,
    want:c.claims.map(p=>{
      const item=pub.get(p.post)
      const post=original.get(p.post)
      assert.equal(post.body.split('\n')[Number(p.anchor.slice(1))-1],p.answer)
      return {title:item.title,id:item.id,key:p.post,revision:item.revision,anchor:p.anchor,
        answer:p.answer,must:p.must,ref:post.reference}
    }),
    check:reading?.notes[c.id],good:0,runs:[],
  }))
  for(const group of report.batches){
    const {method,phase,concurrency,id}=group
    assert.equal(id,[batch,method,concurrency,phase].join('-'))
    assert.ok(!seen.has(id))
    seen.add(id)
    const parsed=readData(base+id+'.jsonl').trim().split(/\r?\n/).map(line=>JSON.parse(line))
    verifyCoverage(cases,parsed)
    const entries=new Map(parsed.map(row=>[row.id,row]))
    groups.push({id,method,concurrency,phase,stats:group.stats,metrics:group.metrics})
    for(const [index,c] of cases.entries()){
      const r=entries.get(c.id)
      const grade=judge(c,r,bind.posts)
      assert.deepEqual(grade,r.grade)
      const complete=method==='off'?null:grade.correct||grade.refused
      if(complete)rows[index].good++
      const paragraphs=r.paragraphs.map(p=>{
        const s=r.sources.find(s=>s.number===p.citations[0])
        return {text:p.text,num:p.citations[0],key:names.get(s?.post_id),revision:s?.revision,anchor:s?.anchor}
      })
      const t=r.timings||{}
      rows[index].runs.push({
        durations:{retrieve:t.retrieval_ms,rerank:t.rerank_ms,total:t.total_ms,
          verify:t.verification_ms,inference:t.model_ms,
          transport:r.transportMS,calls:t.model_calls,searches:t.searches,shared:t.shared_candidates,
          fallback:t.fallback,ranking:t.ranking_fallback},
        code:r.code,complete,hit:grade.hit5,paragraphs,reasons:grade.reasons,
        top:r.top.slice(0,5).map(id=>names.get(id)||'?'),status:r.status,
        list:r.listMS,first:r.firstMS??null,end:r.completeMS,mode:r.mode,
        error:r.error||r.listError,
      })
    }
  }
  return {name,batch,groups,rows,digest,folder,posts:catalogue,scores:report.scores}
}

function generate(){
  const target=process.argv[2]||root+'REVIEW.html'
  const [folder,batch,corpus]=process.argv.slice(3)
  assert.ok([folder,batch].every(x=>typeof x==='string'&&/^[A-Za-z0-9_-]+$/.test(x)), '请指定输出、证据子目录、批次和合成题版本')
  const data=[reviewBatch(folder,batch,corpus,batch)]
  const page=read(new URL('review.html',import.meta.url))
  const markup=page.replace('<!--DATA-->',()=>serializeReview(data))
  writeFileSync(target,markup,{flag:'wx'})
  console.log(target,data.map(r=>r.batch).join(' '),data.length*1600,'条实测记录')
}

if(process.argv[1]&&resolve(process.argv[1])===fileURLToPath(import.meta.url))generate()
