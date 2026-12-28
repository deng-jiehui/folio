// 按公开的合成题与判准构造内存夹具。数值仅用于测试，不参加任何实验汇总。
import {createHash} from 'node:crypto'
import {readFileSync} from 'node:fs'
import {corpusFile} from './corpus.mjs'
import {judge,summary} from './judge.mjs'
import {metrics} from './statistics.mjs'

export function fixture(version='v5'){
  const raw=readFileSync(corpusFile(version))
  const digest=createHash('sha256').update(raw).digest('hex')
  const {posts,cases}=JSON.parse(raw)
  const binding=posts.map(({title,key},i)=>({key,title,id:'doc-'+i,revision:1}))
  const label='unit'
  const batches=[], content=new Map()
  const store=(file,data)=>content.set('docs/tech-community/evidence/mock/'+file,data)
  store('bindings.json',JSON.stringify({sha256:digest,posts:binding}))
  for(const method of ['off','keyword','hybrid','rerank']){
    const enabled=method!=='off'
    for(const concurrency of [1,5])for(const phase of ['cold','warm']){
      const id=[label,method,concurrency,phase].join('-')
      const rows=cases.map((c,n)=>{
        const top=c.claims.map(v=>binding.find(b=>v.post===b.key).id)
        const claims=enabled?c.claims:[]
        const sources=claims.map(({anchor,answer},i)=>({
          post_id:top[i],revision:1,number:i+1,anchor,quote:answer,url:'/post/'+top[i]+'?revision=1#'+anchor,
        }))
        const response=c.expected==='ok'
        const row={id:c.id,method,expected:c.expected,top,sources,
          paragraphs:claims.map((v,i)=>({text:v.answer,citations:[i+1]})),
          code:enabled?c.expected:'disabled',status:response?'':'社区暂未找到可靠答案',
          listMS:21,completeMS:enabled?720:null,firstMS:enabled&&response?150:null,
          timings:{model_calls:+(enabled&&response),verification_ms:1,total_ms:700},
        }
        if(method==='rerank' && phase==='warm' && concurrency===5 && n===0){
          row.timings.ranking_fallback='rerank_timeout'
          row.timings.rerank_ms=12
        }
        row.grade=judge(c,row,binding)
        return row
      })
      const stats=summary(rows)
      batches.push({id,method,concurrency,phase,digest,stats,metrics:metrics(stats,enabled),
        api:'a'.repeat(64),webIndex:'e'.repeat(64),browser:'unit',viewport:{width:800,height:600},missed:[]})
      store(id+'.jsonl',rows.map(r=>JSON.stringify(r)).join('\n'))
    }
  }
  const totals={n:1600,rankingFallbacks:1}
  const report={batches,digest,label,totals,passed:true,scores:[]}
  store(label+'-report.json',JSON.stringify(report))
  return {report,cases,read:file=>{
    if(!content.has(file))throw Error('缺少内存测试夹具 '+file)
    return content.get(file)
  }}
}
