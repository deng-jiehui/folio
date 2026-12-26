// 离线复核随包的历史与当前批次。早期未达标是原始记录的一部分。
import assert from 'node:assert/strict'
import {spawnSync} from 'node:child_process'
import {readFileSync} from 'node:fs'
import {table} from './review.mjs'
import {corpusFile} from './corpus.mjs'
import {verifySeed,verifyFaults} from './statistics.mjs'

const rechecked=new Set(['x01','x02','b03','h03','a03','u03'])

const archive=table
const ids=new Set(process.argv.slice(2))
for(const id of ids)assert(archive.some(item=>item[1]===id),'未知批次 '+id)
let total=0,rank=0
const unmet=[]
for(const [folder,label,version] of archive){
  if(ids.size&&!ids.has(label))continue
  const dir='docs/tech-community/evidence/'+folder
  const read=name=>JSON.parse(readFileSync(dir+'/'+label+'-'+name,'utf8'))
  const result=spawnSync(process.execPath,['scripts/tech-community/report.mjs',label,'--check'],{
    encoding:'utf8',windowsHide:true,env:{...process.env,XNS_CORPUS:version,XNS_EVIDENCE:dir},
  })
  if(result.error)throw result.error
  if(result.status!==0&&result.status!==2)throw Error(label+' 复算失败 '+result.stderr)
  const summary=read('report.json')
  assert.equal(summary.label,label)
  assert.equal(summary.batches.length,16)
  assert.equal(summary.totals.n,1600)
  assert.equal(result.status===0,summary.passed)
  if(!summary.passed)unmet.push(label)
  const local=name=>JSON.parse(readFileSync(dir+'/'+name+'.json','utf8'))
  const corpus=JSON.parse(readFileSync(corpusFile(version),'utf8'))
  verifySeed(corpus,local('bindings'),local('seed-check'),summary.digest)
  verifyFaults(read('failures/checks.json'),rechecked.has(label))
  const ranked=summary.scores.reduce((n,r)=>n+r.n,0)
  assert.equal(ranked,300)
  total+=summary.totals.n
  rank+=ranked
  console.log(version,label,'原始行、CSV、报告相符，故障记录完整。指标'+(summary.passed?'达标':'未达标'))
}
console.log('逐题复算通过。浏览器',total,'条，候选',rank,'条，未达标批次',unmet.join('、')||'无')
