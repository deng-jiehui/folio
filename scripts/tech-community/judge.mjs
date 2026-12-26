// 初评采用严格口径。逐段核对编号、修订、锚点、摘录与离线标注，不调用模型打分。
import { quantile } from './client.mjs'
const warning='有数据丢失风险，请先只读核对目标、差异和备份。'

export function judge(item, row, bindings){
  const ok=item.expected==='ok'
  const matched=new Set()
  const labels=item.claims.map(c=>({...c,expected:bindings.find(b=>b.key===c.post)}))
  const hit5=ok&&labels.some(c=>row.top.slice(0,5).includes(c.expected.id))
  let supported=0
  const reasons=[]
  // 服务端按段落依次发出来源。一个编号只对应一个判断，重复摘抄不能增加支持率。
  for (const [index,p] of row.paragraphs.entries()){
    const actual=row.sources[index]
    if(!actual||actual.number!==index+1||!Array.isArray(p.citations)||
       p.citations.length!==1||p.citations[0]!==actual.number){
      reasons.push('缺少有效编号');continue
    }
    const label=labels.find(c=>c.expected.id===actual.post_id)
    if(!label){reasons.push('额外或不相关的出处');continue}
    const text=p.text.startsWith(warning)?p.text.slice(warning.length):p.text
    if(label.expected.revision!==actual.revision||label.anchor!==actual.anchor||
        actual.url!=='/post/'+actual.post_id+'?revision='+actual.revision+'#'+actual.anchor||
        actual.quote!==text||text!==label.answer||!label.must.every(w=>text.includes(w))){
      reasons.push('修订、锚点、结论或原文不符');continue
    }
    if(matched.has(label.post)){reasons.push('重复判断');continue}
    matched.add(label.post)
    supported++
  }
  const length=row.paragraphs.reduce((n,p)=>n+[...p.text].length+3,0)
  if(length>300)reasons.push('超过 300 字')
  const missing=ok?labels.filter(c=>!matched.has(c.post)).map(c=>c.post):[]
  if(missing.length)reasons.push('缺少 '+missing.join('、'))
  const refused=!row.error&&!ok&&row.code==='insufficient'&&row.paragraphs.length===0&&row.sources.length===0&&
    (row.status||'').includes('社区暂未找到可靠答案')
  const correct=!row.error&&ok&&row.code==='ok'&&!reasons.length&&supported===row.paragraphs.length&&row.sources.length===supported
  return {hit5,correct,refused,supported,claims:row.paragraphs.length,length,missing,reasons}
}
function distribution(values) {
  const data=values.filter(x=>Number.isFinite(x))
  return {n:data.length,p50:quantile(data,.5),p95:quantile(data,.95)}
}
export function summary(rows){
  const sum=fn=>rows.reduce((n,r)=>n+(Number(fn(r))||0),0)
  const answers=rows.filter(r=>r.expected==='ok')
  const negatives=rows.length-answers.length
  const support=sum(r=>r.grade.supported)
  const judgments=sum(r=>r.grade.claims)
  return {
    n:rows.length,answerable:answers.length,negative:negatives,
    hit5:sum(r=>r.grade.hit5),correct:sum(r=>r.grade.correct),refused:sum(r=>r.grade.refused),supported:support,judgments,
    longest:Math.max(0,...rows.map(r=>r.grade.length)),
    refusedTotal:sum(r=>r.code==='insufficient'),noAnswer:sum(r=>r.expected==='ok'&&r.code!=='ok'),
    errors:sum(r=>!['disabled','ok','insufficient'].includes(r.code)||!!r.error),listErrors:sum(r=>r.listError),
    model:sum(r=>r.mode==='model'),modelCalls:sum(r=>r.timings?.model_calls),
    timeouts:sum(r=>r.code==='timeout'||r.timings?.fallback==='model_timeout'),
    fallbacks:sum(r=>!!r.timings?.fallback),vectors:sum(r=>r.timings?.vector),
    shared:sum(r=>r.timings?.shared_candidates),supplements:sum(r=>r.timings?.searches>1),
    rankingFallbacks:sum(r=>!!r.timings?.ranking_fallback),
    listHTTP:distribution(rows.map(r=>r.listHTTP)),listRest:distribution(rows.map(r=>r.listRestMS)),
    rerank:distribution(rows.filter(r=>r.timings?.vector&&r.method==='rerank').map(r=>r.timings?.rerank_ms)),
    inputTokens:sum(r=>r.timings?.prompt_tokens),outputTokens:sum(r=>r.timings?.completion_tokens),
    list:distribution(rows.map(r=>r.listMS)),first:distribution(rows.filter(r=>r.code==='ok').map(r=>r.firstMS)),
    complete:distribution(rows.filter(r=>r.code==='ok').map(r=>r.completeMS)),
    rejected:distribution(rows.filter(r=>r.code==='insufficient').map(r=>r.completeMS)),
    emptyList:distribution(rows.map(r=>r.emptyMS)),transport:distribution(rows.map(r=>r.transportMS)),
    retrieve:distribution(rows.filter(r=>r.timings?.searches).map(r=>r.timings?.retrieval_ms)),
    verify:distribution(rows.filter(r=>r.timings?.verification_ms||r.timings?.model_calls||r.code==='ok').map(r=>r.timings?.verification_ms)),
    inference:distribution(rows.filter(r=>r.timings?.model_calls).map(r=>r.timings?.model_ms)),
    total:distribution(rows.map(r=>r.timings?.total_ms)),
  }
}
