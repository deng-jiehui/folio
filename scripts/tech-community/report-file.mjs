import {readFileSync,writeFileSync} from 'node:fs'

// 新批次只能新建。历史批次必须与复算结果逐字节一致，不能把差异覆盖掉。
export function reportFile(file, data, check) {
  const bytes=Buffer.from(typeof data==='string'?data:JSON.stringify(data,null,2)+'\n','utf8')
  if(!check){
    try{
      writeFileSync(file,bytes,{flag:'wx'})
      return
    }catch(err){
      if(err.code!=='EEXIST')throw err
    }
  }
  if(!bytes.equals(readFileSync(file)))throw Error('复算结果与原件不同，已保留原件 '+file)
}
