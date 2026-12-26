// 汇总同一应用版本的浏览器试验。逐题行与报告的一致性另由 verify-runs.mjs 校验。
import assert from 'node:assert/strict'
import {readFileSync,writeFileSync} from 'node:fs'
import {resolve} from 'node:path'
import {fileURLToPath} from 'node:url'
import {table} from './review.mjs'
import {metrics} from './statistics.mjs'

const root='docs/tech-community/'
const read=path=>JSON.parse(readFileSync(root+'evidence/'+path,'utf8'))
const methods={off:'关闭',keyword:'关键词',hybrid:'混合',rerank:'重排'}
const speed=['list','first','complete']
const goals=[500,3000,10000]
const names=['列表可见','带引首段','完整回答','前五命中','完整正确','引用支持','正确拒答']
const measures=[
  ['hit5','answerable',90],['correct','answerable',85],
  ['supported','judgments',95],['refused','negative',95],
]
const sum=(all,field)=>all.reduce((n,r)=>n+r[field],0)
const fraction=([n,d])=>d?n/d:0
const worst=pairs=>pairs.reduce((a,b)=>fraction(a)<=fraction(b)?a:b)
const format=([n,d])=>n+'/'+d
const percent=pair=>(fraction(pair)*100).toFixed(2)+'%'
const cell=t=>t.n?t.p50.toFixed(1)+' / '+t.p95.toFixed(1):'—'

export function verifyBuild(run,proof,app){
  assert.match(app.sha256,/^[0-9a-f]{64}$/)
  assert.equal(proof.application,app.sha256)
  for(const key of ['api','webIndex'])assert.match(proof[key],/^[0-9a-f]{64}$/)
  for(const row of run.batches){
    for(const key of ['api','webIndex','browser','viewport']){
      assert.deepEqual(row[key],proof[key],row.id+' 的 '+key+' 不相符')
    }
  }
}

export function describeRun(run){
  const {batches,totals,label}=run
  const groups=new Set()
  for(const method of Object.keys(methods)){
    for(const n of [1,5])for(const phase of ['cold','warm'])groups.add([method,n,phase].join('-'))
  }
  for(const row of batches){
    const id=[row.method,row.concurrency,row.phase].join('-')
    assert(groups.delete(id),'未知或重复的条件 '+id)
    assert.equal(row.id,label+'-'+id)
    assert.equal(row.digest,run.digest)
    assert.equal(row.stats.n,100)
    assert.equal(row.stats.answerable,80)
    assert.equal(row.stats.negative,20)
    assert.deepEqual(row.metrics,metrics(row.stats,row.method!=='off'))
  }
  assert.equal(groups.size,0)
  const all=batches.map(b=>b.stats)
  for(const [key,value] of Object.entries(totals))assert.equal(value,sum(all,key),key)
  const enabled=batches.filter(b=>b.method!=='off')
  const on=enabled.map(b=>b.stats)
  const ok=batches.filter(b=>b.metrics.pass).length
  assert.equal(run.passed,ok===batches.length)
  return {
    ok,enabled:sum(on,'n'),answered:sum(on.map(s=>s.complete),'n'),
    refused:sum(on.map(s=>s.rejected),'n'),empty:sum(all.map(s=>s.emptyList),'n'),
    peak:speed.map(k=>Math.max(...all.filter(s=>s[k].n).map(s=>s[k].p95))),
    low:measures.map(([n,d],i)=>worst((i?on:all).map(s=>[s[n],s[d]]))),
    missed:[...new Set(enabled.flatMap(b=>b.missed.map(m=>m.id)))].sort(),
  }
}

// 检索降级可能发生在正常结束的请求内，不能用 HTTP 成败或生成超时计数代替。
export function degradations(folder,run){
  const result=[]
  for(const [slot,b] of run.batches.entries()){
    const path=root+'evidence/'+folder+'/'+b.id+'.jsonl'
    const rows=readFileSync(path,'utf8').trim().split(/\r?\n/).map(s=>JSON.parse(s))
    const marked=rows.filter(r=>r.timings?.ranking_fallback)
    assert.equal(marked.length,b.stats.rankingFallbacks)
    for(const r of marked){
      result.push({
        group:b.id,slot,id:r.id,rank:r.timings.ranking_fallback,
        rerankMS:r.timings.rerank_ms,code:r.code,modelCalls:r.timings.model_calls,
        elapsed:r.completeMS,ok:r.grade.correct||r.grade.refused,
      })
    }
  }
  assert.equal(result.length,run.totals.rankingFallbacks)
  return result
}

function batch(label,build,app){
  const [folder,,version,name]=table.find(t=>t[1]===label)
  const base=folder+'/'+label+'-'
  const run=read(base+'report.json')
  assert.equal(label,run.label)
  if(build)verifyBuild(run,build,app)
  return {base,version,name,run,folder,...describeRun(run)}
}

function gateRows(current,first){
  const worstTime=speed.map((_,i)=>Math.max(...current.map(r=>r.peak[i])))
  const low=measures.map((_,i)=>worst(current.map(r=>r.low[i])))
  const gap=(v,unit)=>(v<0?'低于目标 ':'超出目标 ')+Math.abs(v).toFixed(2)+' '+unit
  const margin=(v,unit)=>v===0?'正好达标':gap(v,unit)
  const cell=p=>format(p)+'（'+percent(p)+'）'
  return [
    ...goals.map((limit,i)=>[
      names[i],'≤ '+limit+' ms',first.peak[i]+' ms',worstTime[i]+' ms',
      margin(worstTime[i]-limit,'ms'),
    ]),
    ...measures.map(([,,limit],i)=>[
      names[3+i],'≥ '+limit+'%',cell(first.low[i]),cell(low[i]),
      margin(100*fraction(low[i])-limit,'个百分点'),
    ]),
  ]
}

function reportLinks(item){
  const {base,name,version,run,ok,low,peak,missed}=item
  return [
    `[${version} · ${run.label}](evidence/${base}groups.csv)`,name,ok+'/16',
    peak.join(' / '),low.map(format).join(' · '),
    missed.length?`[${missed.length} 道](evidence/${base}items.csv)`:'0 道',
  ]
}

function rankingRows(current){
  return ['keyword','hybrid','rerank'].map(method=>{
    const scores=current.map(r=>r.run.scores.find(s=>s.method===method))
    const base=sum(scores,'answerable')
    const count=key=>format([sum(scores,key),base])
    return [methods[method],...['hit1','hit5','all5','selectedAll'].map(count)]
  })
}

function markdown(){
  const build=read('checks/delivery-builds.json')
  const app=read('version.json')
  const current=['b03','h03','a03','u03','x02'].map(label=>batch(label,build,app))
  const last=current.at(-1)
  const first=batch('x01')
  const history=table.filter(t=>!current.some(r=>r.run.label===t[1])).map(t=>batch(t[1]))
  const total=key=>sum(current.map(r=>r.run.totals),key)
  const n=total('n'),enabled=sum(current,'enabled')
  const rankCount=current.flatMap(r=>r.run.scores).reduce((n,r)=>n+r.n,0)
  const {api,webIndex,browser,viewport}=build
  const firstApp=read('checks/fresh-x01-version.json')
  const [timeout,off]=read(last.base+'failures/checks.json')
  const upgrade=read('upgrade-verified/recovered.json')
  const old=read('upgrade-verified/baseline.json')
  const restore=read('upgrade-verified/restore.json')
  const rows=[]
  const line=(...items)=>rows.push(...items,'')
  function grid(header,data){
    const row=items=>'| '+items.join(' | ')+' |'
    assert(data.every(d=>d.length===header.length))
    line(row(header),row(header.map(()=>'---')),...data.map(row))
  }
  line('# 小年书实测与验收差距')
  line('[演示步骤](README.md) · [逐题复核](REVIEW.html) · [对比四种方案](REVIEW.html#x02/compare/5-cold/p95) · [复现与判分](EVALUATION.md) · [部署与恢复](DEPLOY.md)')
  line(`**本地初评**　交付版 ${app.sha256.slice(0,12)} 在五套题的 ${current.length*16} 组测试中有 ${sum(current,'ok')} 组达到目标。独立新题的首测 x01 使用 ${firstApp.sha256.slice(0,12)}，${first.ok}/16 组达到目标。后续已针对错例修订，五套复跑均为同题回归。所有内容都是自建样例，尚未经过独立人工逐条复核。`)
  line('## 距目标还有多少')
  line('每行取各组自己的最大 P95 或最低质量比例，最差值可能出自不同组。相同命中比例下取最先出现的分子与分母。耗时越低越好，比例越高越好。')
  grid(['指标','目标','v5 新题首测','交付版五套回归','交付版与目标之差'],gateRows(current,first))
  line('**权限目标为 0 次。** 在索引和详情缓存同时滞后时，检索完成、模型调用中、已发来源、已发第一段四个时点撤回，后续越权段落、引用及模型新增输入合计 0 次。再次搜索和追问均为证据不足。[含可控模型探针的逐项记录](evidence/checks/release-withdrawal.log)只覆盖这些时点。授权有效时发出的字节或模型已接收的资料无法追回。')
  line('## 五套复测与首测')
  line('每批 16 组，每组 100 次，含 80 道可答题和 20 道缺证据题。点击批次看完整 CSV，失分按启用解答的组取不同题号的并集。前五命中含关闭组，其余三项只看开启组。')
  const head=['批次','用途','达标组','P95 上限（列表 / 首段 / 完成，ms）','最低比例（前五 · 完整 · 支持 · 拒答）','有失分']
  grid(head,[...current,first].map(reportLinks))
  line(`共 ${n} 次回归提交，其中启用解答 ${enabled} 次，正常完成 ${sum(current,'answered')} 次，明确拒答 ${sum(current,'refused')} 次，空列表 ${sum(current,'empty')} 次。列表故障 ${total('listErrors')}/${n}（${percent([total('listErrors'),n])}），解答故障 ${total('errors')}/${enabled}（${percent([total('errors'),enabled])}）。下列开关和策略各有 1、5 并发的冷、热组。冷指新页面初次提交，热指同页换请求编号再提交，服务、模型和依赖常驻。`)
  line('## 第五套复测的分组延迟')
  line('每格按 P50 / P95 列出毫秒。起点是提交，终点取首篇可见标题、可见结论和引用、或回答完成。占位提示不算首段。拒答和空列表另列，缺少相应样本写作横线。')
  grid(['方案','并发与页面','列表','首段','完成','拒答','空列表'],last.run.batches.map(b=>[
    methods[b.method],b.concurrency+(b.phase==='cold'?' 冷':' 热'),
    ...[...speed,'rejected','emptyList'].map(k=>cell(b.stats[k])),
  ]))
  line('各阶段耗时见[全部 16 组](evidence/fresh2/x02-groups.csv)和[每次原始计时](evidence/fresh2/x02-items.csv)。重排是检索的一部分。传输差额还包括排队、浏览器和代理耗时。各列分位数不能相加。')
  line('## 排序、调用与成本')
  line(`另做 ${rankCount} 次只读候选测试，不计入浏览器延迟。各方案均按五套中的 400 次可答提问合计。前两套复用相同帖子，第二套重写提问。首篇命中只要求第一篇正确，前五齐全及选段齐全则要求包含全部标注帖。`)
  grid(['候选方式','首篇命中','前五至少一篇','前五齐全','选段齐全'],rankingRows(current))
  line(`五套浏览器复测实际发起 ${total('modelCalls')} 次生成，使用向量 ${total('vectors')} 次，补检 ${total('supplements')} 次，复用同次列表的候选 ${total('shared')} 次。完整答案缓存关闭。请求或模型超时 ${total('timeouts')} 次，模型回退 ${total('fallbacks')} 次，检索回退 ${total('rankingFallbacks')} 次。`)
  line(`本机 Qwen3-1.7B Q8_0 配合 BGE-small-zh-v1.5，共记录输入 ${total('inputTokens')}、输出 ${total('outputTokens')} 个令牌。外部推理费用 **0 元**。用量仅统计五套正常浏览器组的模型回执，未计预热、故障演练、只读排序、电费和硬件折旧。`)
  const fallback=current.flatMap(r=>degradations(r.folder,r.run))
  if(fallback.length){
    line('### 检索回退的实际请求')
    line('这里单列向量不可用或重排未按时完成的请求。它们可以正常返回，和请求或生成超时分开计算。时限用于决定是否采用重排结果，实际检查时间可能晚于截止点。点击题号可查看这次判断。')
    grid(['组别','题号','原因','重排耗时（ms）','生成次数','页面结束（ms）','结果'],fallback.map(r=>[
      r.group,'['+r.id+'](REVIEW.html#'+r.group.split('-')[0]+'/'+r.id+'/'+r.slot+')',
      r.rank,r.rerankMS,r.modelCalls,r.elapsed,r.code+' · '+(r.ok?'符合标注':'未符合标注'),
    ]))
  }
  line('## 首次遇到新问题时的差错')
  line('第五套使用新帖子、新问题和新库。运行前仅修正前端返回和会话保护。[题集冻结](evidence/checks/fresh-before-run.json) · [首测前的三处改动](evidence/checks/fresh-web-before-run.json) · [首测清单](evidence/checks/fresh-x01-version.json) · [原始分组](evidence/fresh/x01-groups.csv)')
  line('- [UX05](REVIEW.html#x01/UX05/4) 同时问八进制权限和文件字节数，关键词首测只给了权限。[SC05](REVIEW.html#x01/SC05/4) 要核对文件名和标签，[RT10](REVIEW.html#x01/RT10/4) 要追加并读取全部值，这两题也各缺一项。修复后对省略「先」的连续操作分开查证。',
    '- [RT16](REVIEW.html#x01/RT16/8) 问 Header.Set，混合检索首测引了一段主要讲 Header.Add 的原文。虽然提到替换行为，依旧按原标注扣分。改为优先考虑明确解释目标方法的段落。参见[排序实现](../../internal/answer/rank.go)与[反例](../../internal/answer/relevance_test.go)。')
  line('下表保留其余历史批次。它们用于查找原因，不能替换交付版结果。[v2 额外出处](REVIEW.html#h01/G09/4)、[v3 长问句误拒](REVIEW.html#a01/LX05/4)、[v4 用教程代替现场观测](REVIEW.html#u01/SH19/4)可点开逐项核查。')
  grid(head,history.filter(r=>r.run.label!=='x01').map(reportLinks))
  line('## 页面、故障与迁移')
  line('- [13 条 Chrome 流程](evidence/checks/release-browser.log)覆盖注册、发帖、互动、治理、冲突、换词、追问、断网、原文授权等。[三种触摸视口](evidence/touch/touch.json)包括 320 × 568 短屏。另在无模型、无向量模式下核实[三次 API](evidence/checks/extract-demo.json)和[两条浏览器流程](evidence/checks/extract-browser.log)。',
    `- [故障演练](evidence/${last.base}failures/checks.json)把真实生成时限压至 ${timeout.timeout} ms，返回已核验原文并保留 ${timeout.visiblePosts} 篇帖子。关闭解答后保留 ${off.visiblePosts} 篇。两种情况从原帖返回合计新增 ${timeout.afterReturn.repeated+off.afterReturn.repeated} 次生成请求。翻页从 ${off.pagination.first} 到 ${off.pagination.second} 篇，新增问答请求 ${off.pagination.requestsForSecondPage} 次。`,
    `- [原版双帖 HTTP](evidence/upgrade-verified/baseline.json) 100 次，P50 / P95 为 ${old.p50} / ${old.p95} ms，失败 ${old.failures} 次。这个起止点不含页面呈现，不能直接与新版浏览器比较。[隔离恢复](evidence/upgrade-verified/restore.json)核对 ${restore.consistentIDsAuthorsTitlesAndRevisions} 篇数据库记录和 ${restore.objects.matchedBytes} 份正文。增量 SQL 两遍、历史回填、[积压恢复](evidence/upgrade-verified/recovered.json) ${upgrade.catchUp/1000} 秒，${upgrade.visible} 篇可查、${upgrade.excluded} 篇排除。[回退只读](evidence/upgrade-verified/legacy.json)及[重新切入](evidence/upgrade-verified/forward.json)通过。`,
    '- [集成及竞争检测](evidence/checks/release-integration.log) · [投递重试和死信重放](evidence/checks/release-replay.log) · [逐项集成清单](evidence/checks/go-integration.json) · [启动器与脚本](evidence/checks/archive-tools.log) · [14 批复算](evidence/checks/all-runs.log) · [离线页检查](evidence/checks/offline-review.log) · [手册渲染](evidence/checks/word-verified.log) · [运行日志抽查](evidence/checks/audit-release.json)。抽查检测五类模式和 1120 个合成样本整句，不能据此保证所有日志均已脱敏。')
  line('## 运行版本和未验证项')
  line(`[源码清单](evidence/version.json)以原 Folio ${app.reference.slice(0,7)} 为参照。当前目录没有可代表这些升级内容的提交号。[实测构建](evidence/checks/delivery-builds.json)由交付清单复制后构建。所有复跑组使用 Chrome ${browser}，视口 ${viewport.width} × ${viewport.height}。`)
  grid(['核验内容','SHA-256'],[['应用文件',app.sha256],['测量 API',api],['构建的首页',webIndex]])
  line('Windows 11、Ryzen 7 9700X、32 GB 内存、RTX 5060。Go 1.26.8、Node 24.19.0、Elasticsearch 8.19.25 同版 IK。其余版本与演练命令见[部署与实测](manuals/03-部署与实测.md)。')
  line('**未验证**　真实终端、真实社区流量、外部邮件、远程模型和生产迁移部署。没有将用户内容发送给外部模型。需在取得授权和配置后按[恢复步骤](DEPLOY.md)另验。批次仅反映本机回环、常驻服务和合成语料，无法推断公网容量。')
  return rows.join('\n')
}

if(process.argv[1]&&resolve(process.argv[1])===fileURLToPath(import.meta.url)){
  const args=process.argv.slice(2)
  assert(args.length===0||args.length===1&&args[0]==='--write','仅接受 --write 新建文件')
  const target=root+'RESULTS.md'
  const source=markdown()
  if(args.length)writeFileSync(target,source,{flag:'wx'})
  else assert(readFileSync(target,'utf8').replaceAll('\r\n','\n')===source,'实测汇总不一致')
  console.log(target,args.length?'已创建':'已核验','五套交付版与历史分组、三个构建摘要相符')
}
