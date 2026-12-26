// 前两套问法使用相同帖子和证据，其余题集分别另建库。题集仅供本机实验，线上请求不能选择题集。
export function corpusFile(name=process.env.XNS_CORPUS||'v1') {
  if(!['v1','v2','v3','v4','v5'].includes(name)) throw Error('题集必须选 v1、v2、v3、v4 或 v5')
  return 'bench/community/corpus-'+name+'.json'
}
