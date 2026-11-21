import { session } from './session.js'

const base = () => import.meta.env.VITE_API_BASE || 'http://127.0.0.1:8000'

export async function connectWatchCase(caseId, token, onEvent, signal) {
  const url = `${base()}/v1/cases/${encodeURIComponent(caseId)}/events?after_seq=0`
  try {
    const res = await fetch(url, {
      headers: {
        Authorization: `Bearer ${token}`,
        Accept: 'text/event-stream',
      },
      signal,
    })
    if (!res.ok) {
      session.sseStatus = '事件流尚未就绪（需要 Go M3）'
      return
    }
  if (!(res.headers.get('content-type') || '').includes('text/event-stream')) {
      session.sseStatus = '事件流尚未就绪（需要 Go M3）'
      return
    }
    session.sseStatus = '已连接事件流'
    const reader = res.body.getReader()
    const dec = new TextDecoder()
    let buf = ''
    for (;;) {
      const { done, value } = await reader.read()
      if (done) break
      buf += dec.decode(value, { stream: true })
      const parts = buf.split('\n\n')
      buf = parts.pop() || ''
      for (const block of parts) {
        const data = parseSSEBlock(block)
        if (data) onEvent(data)
      }
    }
  } catch (err) {
    if (signal?.aborted) return
    session.sseStatus = '事件流尚未就绪（需要 Go M3）'
  }
}

function parseSSEBlock(block) {
  const lines = block.split('\n')
  let dataLine = ''
  for (const line of lines) {
    if (line.startsWith('data:')) {
      dataLine += line.slice(5).trim()
    }
  }
  if (!dataLine) return null
  try {
    return JSON.parse(dataLine)
  } catch {
    return null
  }
}