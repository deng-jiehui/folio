import test from 'node:test'
import assert from 'node:assert/strict'
import { judge } from './judge.mjs'
const c={expected:'ok',claims:[{post:'A',anchor:'L3',answer:'先查文件权限',must:['文件权限']},{post:'B',anchor:'L3',answer:'核对挂载属性',must:['挂载']}]}
const ref=(key,quote)=>({key,post_id:key,anchor:'L3',quote,revision:1,number:key==='A'?1:2,url:'/post/'+key+'?revision=1#L3'})
const bindings=[{id:'A',key:'A',revision:1},{id:'B',key:'B',revision:1}]
const row={code:'ok',top:['A','B'],sources:[ref('A','先查文件权限'),ref('B','核对挂载属性')],paragraphs:[{text:'先查文件权限',citations:[1]},{text:'核对挂载属性',citations:[2]}]}
test('不能把缺失的第二条必要证据计为正确答案',()=>{
  assert.equal(judge(c,row,bindings).correct,true)
  assert.equal(judge(c,{...row,paragraphs:row.paragraphs.slice(0,1)},bindings).correct,false)
  assert.equal(judge(c,{...row,top:['A']},bindings).hit5,true)
})
test('错版本、错来源和额外断言必须扣分',()=>{
  const copy=structuredClone(row)
  copy.sources[0].revision=2
  assert.equal(judge(c,copy,bindings).supported,1)
  copy.sources[0].revision=1;copy.paragraphs[0].text='猜测'+copy.paragraphs[0].text
  assert.equal(judge(c,copy,bindings).correct,false)
  copy.paragraphs[0].citations=[2]
  assert.equal(judge(c,copy,bindings).correct,false)
})
test('故障和空响应不能计为正确拒答',()=>{
  const reject={expected:'insufficient',claims:[]}
  assert.equal(judge(reject,{...row,code:'insufficient'},bindings).refused,false)
  const empty={paragraphs:[],sources:[],top:[],code:'insufficient',status:'社区暂未找到可靠答案。'}
  assert.equal(judge(reject,empty,bindings).refused,true)
  assert.equal(judge(reject,{...empty,code:'timeout'},bindings).refused,false)
  assert.equal(judge(reject,{...empty,status:''},bindings).refused,false)
})

test('重复同一条判断和重复编号不能增加有据判断数',()=>{
  const copy=structuredClone(row)
  copy.sources.push({...copy.sources[0], number:3})
  copy.paragraphs.push({...copy.paragraphs[0], citations:[3]})
  const repeated=judge(c,copy,bindings)
  assert.equal(repeated.correct,false)
  assert.equal(repeated.supported,2)
  copy.sources[2].number=2
  copy.paragraphs[2].citations=[2]
  assert.equal(judge(c,copy,bindings).correct,false)
})
test('编号必须是从一开始的正整数，故障行不能获得正确或拒答分',()=>{
  for(const invalid of [0,-1,1.2,3,'1']){
    const copy=structuredClone(row)
    copy.sources[0].number=invalid
    copy.paragraphs[0].citations=[invalid]
    assert.equal(judge(c,copy,bindings).correct,false)
  }
  assert.equal(judge(c,{...row,error:'流中断'},bindings).correct,false)
  const reject={expected:'insufficient',claims:[]}
  const empty={paragraphs:[],sources:[],top:[],code:'insufficient',status:'社区暂未找到可靠答案。',error:'页面异常'}
  assert.equal(judge(reject,empty,bindings).refused,false)
})
