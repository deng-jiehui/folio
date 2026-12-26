// 从 go test -json 的标准输入提取用例名、结果和用时。丢弃日志、构建信息和子用例名称。
import assert from 'node:assert/strict'
import {readFileSync,writeFileSync} from 'node:fs'
import {resolve} from 'node:path'
import {fileURLToPath} from 'node:url'

const counts=()=>({pass:0,skip:0,fail:0})
const seconds=n=>Number.isFinite(n)?n:null

export function summarize(text){
  const packages=new Map()
  const tests=counts(),subtests=counts()
  for(const line of text.split(/\r?\n/)){
    if(!line.trim())continue
    let item
    try{item=JSON.parse(line)}catch{throw Error('请仅传入 go test -json 输出')}
    const {Action:status,Package:name,Test:key,Elapsed}=item
    if(['output','build-output','pause','cont','bench'].includes(status))continue
    assert(/^folio\/[a-zA-Z0-9_/-]+$/.test(name),'非本项目测试记录')
    if(status==='start'){
      assert(!packages.has(name),'重复执行同一包')
      packages.set(name,{name,tests:[],seen:new Set(),pending:new Set()})
      continue
    }
    const p=packages.get(name)
    assert(p&&!p.status,'测试包尚未开始或已经结束')
    if(status==='run'){
      assert(key&&!p.seen.has(key),'缺少名称或重复运行')
      p.seen.add(key)
      p.pending.add(key)
      continue
    }
    assert(['pass','skip','fail'].includes(status),'未知状态或构建失败')
    if(!key){
      assert(!p.pending.size,'存在没有结束的测试')
      assert(p.tests.length||status!=='pass','未发现用例')
      p.status=status
      p.seconds=seconds(Elapsed)
    }else{
      assert(p.pending.delete(key),'测试尚未开始或重复结束')
      if(key.includes('/')){
        subtests[status]++
      }else{
        assert(/^(?:Test|Example|Fuzz)\w+$/.test(key),'非法顶层用例名称')
        tests[status]++
        p.tests.push({name:key,status,seconds:seconds(Elapsed)})
      }
    }
  }
  assert(packages.size,'没有测试结果')
  const result=[...packages.values()].map(({name,status,seconds,tests})=>{
    assert(status,'测试包未结束')
    return {name,status,seconds,tests}
  })
  return {tests,subtests,blank:result.filter(p=>p.status==='skip').length,packages:result}
}

export function requireIntegration(report){
  for(const group of [report.tests,report.subtests]){
    assert(!group.skip&&!group.fail,'存在跳过或失败的用例')
  }
  assert(report.packages.every(p=>p.status==='pass'||p.status==='skip'&&!p.tests.length),'测试包失败')
  for(const [name,test] of [
    ['answer','TestWithdrawWithBothStoresDelayed'],['answer','TestBudgetRateAndConcurrency'],
    ['post','TestCommunityModerationAndComments'],['post','TestPublishedImageReferences'],
    ['search','TestStaleIndexCannotRestoreWithdrawnBody'],['infra','TestCommunitySchemaBeforeStartup'],
  ]){
    const p=report.packages.find(p=>p.name==='folio/internal/'+name)
    assert(p?.tests.some(t=>t.name===test&&t.status==='pass'),'缺少实测 '+test)
  }
}

if(process.argv[1]&&resolve(process.argv[1])===fileURLToPath(import.meta.url)){
  const target=process.argv[2]
  assert(target?.endsWith('.json'),'请指定全新的 .json 输出路径')
  const report=summarize(readFileSync(0,'utf8'))
  writeFileSync(target,JSON.stringify(report,null,2)+'\n',{flag:'wx'})
  console.log('顶层测试',report.tests,'子测试',report.subtests,'无测试文件的包',report.blank)
  requireIntegration(report)
}
