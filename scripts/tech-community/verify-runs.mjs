// 统一调用可离线复算的 API 评测。只读取本机文件，不需要密钥或数据库。
import {spawnSync} from 'node:child_process'
import {existsSync} from 'node:fs'
import {resolve} from 'node:path'
import {fileURLToPath} from 'node:url'

export function verifyAPI(){
  const checks=[['scripts/rag/rag_scores.py','verify'],['scripts/rag/rag_counter.py','verify']]
  if(existsSync('docs/tech-community/evidence/blog/metrics.json'))checks.push(['scripts/blog/report.py','verify'])
  for(const args of checks){
    const r=spawnSync(process.env.XNS_PYTHON||'python',args,{stdio:'inherit',windowsHide:true})
    if(r.error)throw r.error
    if(r.status!==0)throw Error('API 评测复算失败 '+args[0])
  }
}
if(process.argv[1]&&resolve(process.argv[1])===fileURLToPath(import.meta.url))verifyAPI()
