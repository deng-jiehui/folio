// 仅做真实接口初评，计时不作为浏览器首屏成绩。默认 5 名独立读者，每人每秒不超过两次请求。
import {randomUUID} from 'node:crypto'
import {setTimeout as wait} from 'node:timers/promises'
import {corpus, endpoint, startServer, fileFor, finish, readers, saveResult, decode, empty, prepare} from './eval-common.mjs'
prepare()
const method=process.argv[3]||'keyword'
const file=fileFor(process.argv[2]+'-'+method+'-http')
const accounts=await readers(5)
const close=await startServer(method)
const rows=[]
const started=new Date().toISOString()
try{
  for(let i=0;i<corpus.cases.length;i+=accounts.length){
    const t=performance.now()
    const chunk=corpus.cases.slice(i,i+accounts.length)
    await Promise.all(chunk.map(async (c,idx)=>{
      const request_id=randomUUID()
      const hdr={Authorization:'Bearer '+accounts[idx].tokens.access_token}
      try{
        const [page,stream]=await Promise.all([
          fetch(endpoint+'/api/v1/search?'+new URLSearchParams({q:c.question}),{headers:{...hdr,'X-Search-Request':request_id},signal:AbortSignal.timeout(15000)}).then(r=>r.json()),
          fetch(endpoint+'/api/v1/search/answer',{method:'POST',headers:{...hdr,'Content-Type':'application/json'},body:JSON.stringify({request_id,question:c.question}),signal:AbortSignal.timeout(15000)}),
        ])
        if(!stream.ok||!page.items)throw Error('HTTP '+stream.status)
        const evidence=decode(await stream.text())
        rows.push(saveResult(file,c,{...evidence,top:page.items.slice(0,5).map(p=>p.id)}))
      }catch(err){rows.push(saveResult(file,c,{...empty,error:err.name,listError:true}))}
    }))
    await wait(Math.max(0,530-performance.now()+t))
  }
  finish(rows,file,{method,started,protocol:'HTTP',concurrency:5})
}finally{await close()}
