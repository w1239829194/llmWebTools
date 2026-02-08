import { ref, onUnmounted } from 'vue'

export interface SSEOptions {
  url: string
  body: Record<string, unknown>
  headers?: Record<string, string>
  onMessage?: (data: string) => void
  onDone?: () => void
  onError?: (error: Error) => void
}

export function useSSE() {
  const loading = ref(false)
  const error = ref<string | null>(null)
  let abortController: AbortController | null = null

  async function start(options: SSEOptions) {
    // 保护: 先中止之前的请求
    if (abortController) {
      abortController.abort()
      abortController = null
    }

    loading.value = true
    error.value = null

    abortController = new AbortController()

    const token = localStorage.getItem('auth_token')
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
      ...options.headers,
    }
    if (token) {
      headers['Authorization'] = `Bearer ${token}`
    }

    try {
      const response = await fetch(options.url, {
        method: 'POST',
        headers,
        body: JSON.stringify(options.body),
        signal: abortController.signal,
      })

      if (!response.ok) {
        const errBody = await response.text()
        let message = `HTTP ${response.status}`
        try {
          const parsed = JSON.parse(errBody)
          message = parsed.message || parsed.error?.message || message
        } catch {
          message = errBody || message
        }
        throw new Error(message)
      }

      const reader = response.body?.getReader()
      if (!reader) {
        throw new Error('ReadableStream not supported')
      }

      const decoder = new TextDecoder()
      let buffer = ''

      while (true) {
        const { done, value } = await reader.read()
        if (done) break

        buffer += decoder.decode(value, { stream: true })
        const lines = buffer.split('\n')
        buffer = lines.pop() || ''

        for (const line of lines) {
          if (line.startsWith('data: ')) {
            const data = line.slice(6)
            if (data === '[DONE]') {
              options.onDone?.()
              loading.value = false
              return
            }
            options.onMessage?.(data)
          }
        }
      }

      options.onDone?.()
    } catch (err) {
      if ((err as Error).name === 'AbortError') {
        // 用户主动中断
      } else {
        error.value = (err as Error).message
        options.onError?.(err as Error)
      }
    } finally {
      loading.value = false
      abortController = null
    }
  }

  function abort() {
    abortController?.abort()
    abortController = null
    loading.value = false
  }

  // 组件卸载时自动清理
  onUnmounted(() => {
    abort()
  })

  return {
    loading,
    error,
    start,
    abort,
  }
}
