export const templates = {
  '教程': '## 适用环境\n\n系统与版本：\n\n## 希望达到的效果\n\n\n\n## 操作步骤\n\n1. \n\n```bash\n\n```\n\n## 验证结果\n\n预期：\n实际：\n',
  '排错': '## 问题现象\n\n\n\n## 系统与版本\n\n\n\n## 复现步骤\n\n1. \n\n```text\n粘贴已脱敏的报错\n```\n\n## 预期与实际\n\n预期：\n实际：\n\n## 原因与验证\n\n',
  '提问': '## 想解决的问题\n\n\n\n## 系统和工具版本\n\n\n\n## 最小复现步骤\n\n1. \n\n## 预期结果\n\n\n\n## 实际结果\n\n\n\n## 已尝试的办法\n\n',
}
export function tagError(name:string,existing:string[]){
  if(!name)return '标签不能为空'
  if(Array.from(name).length>20)return '每个标签最多 20 字'
  if(existing.includes(name))return '这个标签已添加'
  if(existing.length>=5)return '最多添加 5 个标签'
  return ''
}
export function summaryOf(source:string) {
  const paragraph=source.replace(/```[\s\S]*?```/g,'').replace(/^#{1,6} .*$/gm,'')
    .replace(/!\[.*?\]\(.*?\)/g,'').replace(/\[(.*?)\]\([^)]+\)/g,'$1').replace(/[*`>_~]/g,'').trim().split(/\n\s*\n/)[0]||''
  return Array.from(paragraph).slice(0,140).join('')
}
