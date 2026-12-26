export type Source = {
  number: number
  post_id: string
  revision: number
  title: string
  anchor: string
  heading: string
  url: string
  quote: string
}
export type StreamData = {
  request_id: string
  text?: string
  code?: string
  sources?: Source[]
  citations?: number[]
  mode?: string
  continuation?: string
  timings?: Record<string, number>
  [key: string]: unknown
}

// 解码器需要跨网络分片保留 UTF-8 状态，不能对半个汉字做 JSON.parse。
export async function readEvents(
  body: ReadableStream<Uint8Array>,
  id: string,
  handle: (event: string, data: StreamData) => void,
) {
  const reader = body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  let complete = false
  try {
    while (!complete) {
      const { value, done } = await reader.read()
      buffer += decoder.decode(value, { stream: !done })
      let separator: RegExpExecArray | null
      while ((separator = /\r?\n\r?\n/.exec(buffer))) {
        const lines = buffer.slice(0, separator.index).split(/\r?\n/)
        buffer = buffer.slice(separator.index + separator[0].length)
        const name = lines.find(line => line.startsWith('event:'))?.slice(6).trim()
        const raw = lines.filter(line => line.startsWith('data:')).map(line => line.slice(5).trimStart()).join('\n')
        if (!name || !raw) continue
        const data: StreamData = JSON.parse(raw)
        if (data.request_id !== id) continue
        handle(name, data)
        if (name === 'done' || name === 'error') {
          complete = true
          break
        }
      }
      if (buffer.length > 128 * 1024) throw new Error('解答数据过长')
      if (done && !complete) throw new Error('解答连接中断，可重试')
    }
  } finally {
    await reader.cancel().catch(() => {})
    reader.releaseLock()
  }
}

// 导航返回时仅按状态枚举恢复提示。引用原文重新核验，生成正文只在页面内存中保留。
export function restoredStatus(code: string, fallback: boolean) {
  switch (code) {
    case 'ok': return fallback ? '模型暂不可用或引用校验未通过，以下为已核验原文。' : ''
    case 'expired': return '对话已过期或账号已变化，可重试重新开始。'
    case 'model_error': return '暂时无法生成解答，请稍后重试。'
    case 'model_timeout': return '模型响应超时，请稍后重试。'
    case 'disabled': return '社区解答已关闭，仍可浏览搜索结果。'
    case 'insufficient': return '社区暂未找到可靠答案。当前范围内证据不足。'
    case 'timeout': return '解答超时，仍可浏览下方帖子。'
    case 'unavailable': return '暂时无法核验社区原文，请稍后重试。'
    case 'withdrawn': return '来源权限或版本已变化，已停止显示。请重新检索。'
    case 'failed': return '解答连接中断，可重试。'
    default: return '上一次解答已停止，可重新查找。'
  }
}
