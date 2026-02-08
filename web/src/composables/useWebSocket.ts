import { ref, onUnmounted } from 'vue'

export interface WSMessage {
  type: string
  topic?: string
  data?: unknown
  token?: string
}

export interface UseWebSocketOptions {
  autoReconnect?: boolean
  reconnectInterval?: number
  maxReconnects?: number
  heartbeatInterval?: number
}

export function useWebSocket(options: UseWebSocketOptions = {}) {
  const {
    autoReconnect = true,
    reconnectInterval = 3000,
    maxReconnects = 10,
    heartbeatInterval = 30000,
  } = options

  const connected = ref(false)
  const error = ref<string | null>(null)

  let ws: WebSocket | null = null
  let reconnectCount = 0
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null
  let heartbeatTimer: ReturnType<typeof setInterval> | null = null
  const listeners = new Map<string, Set<(data: unknown) => void>>()

  function getWSUrl(): string {
    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    const host = window.location.host
    return `${protocol}//${host}/ws`
  }

  function connect() {
    if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) {
      return
    }

    try {
      ws = new WebSocket(getWSUrl())

      ws.onopen = () => {
        connected.value = true
        error.value = null
        reconnectCount = 0

        // 如果需要认证, 发送首帧 auth 消息
        const token = localStorage.getItem('auth_token')
        if (token) {
          send({ type: 'auth', token })
        }

        // 启动心跳
        startHeartbeat()
      }

      ws.onmessage = (event) => {
        try {
          const msg: WSMessage = JSON.parse(event.data)
          handleMessage(msg)
        } catch {
          // 忽略无法解析的消息
        }
      }

      ws.onclose = () => {
        connected.value = false
        stopHeartbeat()

        if (autoReconnect && reconnectCount < maxReconnects) {
          reconnectCount++
          reconnectTimer = setTimeout(connect, reconnectInterval)
        }
      }

      ws.onerror = () => {
        error.value = 'WebSocket connection error'
      }
    } catch (err) {
      error.value = (err as Error).message
    }
  }

  function disconnect() {
    autoReconnect && (reconnectCount = maxReconnects) // 阻止重连
    stopHeartbeat()
    if (reconnectTimer) {
      clearTimeout(reconnectTimer)
      reconnectTimer = null
    }
    if (ws) {
      ws.close()
      ws = null
    }
    connected.value = false
  }

  function send(msg: WSMessage) {
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify(msg))
    }
  }

  function subscribe(topic: string, callback: (data: unknown) => void) {
    if (!listeners.has(topic)) {
      listeners.set(topic, new Set())
    }
    listeners.get(topic)!.add(callback)

    // 发送订阅消息
    send({ type: 'subscribe', topic })

    // 返回取消订阅函数
    return () => {
      listeners.get(topic)?.delete(callback)
      if (listeners.get(topic)?.size === 0) {
        listeners.delete(topic)
        send({ type: 'unsubscribe', topic })
      }
    }
  }

  function handleMessage(msg: WSMessage) {
    if (msg.type === 'event' && msg.topic) {
      const callbacks = listeners.get(msg.topic)
      if (callbacks) {
        callbacks.forEach(cb => cb(msg.data))
      }
    }
  }

  function startHeartbeat() {
    stopHeartbeat()
    heartbeatTimer = setInterval(() => {
      send({ type: 'ping' })
    }, heartbeatInterval)
  }

  function stopHeartbeat() {
    if (heartbeatTimer) {
      clearInterval(heartbeatTimer)
      heartbeatTimer = null
    }
  }

  onUnmounted(() => {
    disconnect()
  })

  return {
    connected,
    error,
    connect,
    disconnect,
    subscribe,
    send,
  }
}
