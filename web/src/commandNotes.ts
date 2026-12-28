// 只提示能从命令本身判断的风险。原文、引用、复制内容和下轮上下文保持不变。
const checkout = {
  title: '这条命令会覆盖工作区内容',
  body: 'git checkout -- 会用暂存区的版本覆盖指定文件。若只想取消暂存且已有提交，可用 git restore --staged -- <路径>。'
}
const install = {
  title: '安装命令可能在宿主机执行',
  body: '这里的 && 由宿主机的命令行解释。确认目标容器后，请对每条命令分别使用 docker exec。'
}

export function commandNotes(prose: string) {
  const notes = []
  if (/\bgit[ \t]+checkout[ \t]+--[ \t]+[^\s`]/.test(prose)) notes.push(checkout)
  // 限定直接运行 apt 的情形，避免把 sh -c 的引号内脚本当作宿主机命令。
  const direct = /\bdocker[ \t]+exec[ \t]+(?:[-\w.:<>/]+[ \t]+)+apt(?:-get)?[ \t]+update[ \t]*&&[ \t]+(?:sudo[ \t]+)?apt(?:-get)?[ \t]+install\b/
  if (direct.test(prose.replace(/\\\r?\n/g, ' '))) notes.push(install)
  return notes
}
