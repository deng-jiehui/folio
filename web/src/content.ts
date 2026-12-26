export function highlightParts(value: string) {
  return value.split(/(<em>[^<>]*<\/em>)/g).filter(Boolean).map(part => {
    const hit = /^<em>[^<>]*<\/em>$/.test(part)
    return { hit, text: hit ? part.slice(4, -5) : part }
  })
}

// 搜索引擎可能在链接中间截断摘要。只显示可读文字，纯链接优先替换为帖子简介。
export function excerptText(value: string, description: string) {
  const raw = value.replace(/^\s*#{1,6}[^\n]*\n+/, '')
    .replace(/!\[[^\]\n]*\]\([^)\n]*(?:\)|$)/g, '')
    .replace(/```[^\n]*\n/g, '')
  const link = /\[([^\]\n]+)\]\([^)\n]*(?:\)|$)/g
  const plain = raw.replace(link, '').replace(/<\/?em>/g, '').replace(/https?:\/\/[^\s]+/g, '')
  if (description && !/[\p{L}\d]/u.test(plain)) return description
  return raw.replace(link, '$1').replace(/`([^`\n]+)`/g, '$1')
    .replace(/\*\*([^*\n]+)\*\*/g, '$1').replace(/\s+/g, ' ').trim() || description
}

export function safeLink(value: string) {
  try {
    const url = new URL(value)
    return ['https:', 'http:'].includes(url.protocol) && !url.username && !url.password
  } catch {
    return false
  }
}

// 仅使用本站当前帖子的图片路径。私密图片由带身份的请求单独获取。
export function imagePath(value: string, postId: string) {
  if (!postId || !value) return ''
  try {
    const url = new URL(value, 'http://localhost')
    const prefix = '/api/v1/posts/' + postId + '/images/'
    if (!url.pathname.startsWith(prefix) || !/^[a-zA-Z0-9_-]+\.(png|jpg|webp)$/.test(url.pathname.slice(prefix.length))) return ''
    return url.pathname
  } catch {
    return ''
  }
}
