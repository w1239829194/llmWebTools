/**
 * 全局 WebSocket 单例 store
 * 所有页面共享同一条 WebSocket 连接
 */
import { defineStore } from 'pinia'
import { ref } from 'vue'

interface WSMessage {
  type: string
  topic?: string
  data?: unknown
  token?: string
}

export const useWSStore = defineStore('websocket', () => {
  const connected = ref(false)

  let ws: WebSocket | null = null
  let reconnectCount = 0
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null
  let heartbeatTimer: ReturnType<typeof setInterval> | null = null
  const listeners = new Map<string, Set<(data: unknown) => void>>()
  const pendingSubscriptions = new Set<string>() // 连接建立后补发

  const maxReconnects = 10
  const reconnectInterval = 3000
  const heartbeatInterval = 30000

  function getWSUrl(): string {
    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    return `${protocol}//${window.location.host}/ws`
  }

  function connect() {
    if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) return

    try {
      ws = new WebSocket(getWSUrl())

      ws.onopen = () => {
        connected.value = true
        reconnectCount = 0

        // 认证
        const token = localStorage.getItem('auth_token')
        if (token) send({ type: 'auth', token })

        // 补发 pending 订阅
        for (const topic of pendingSubscriptions) {
          send({ type: 'subscribe', topic })
        }
        pendingSubscriptions.clear()

        // 补发已注册 listeners 对应的 topic
        for (const topic of listeners.keys()) {
          send({ type: 'subscribe', topic })
        }

        startHeartbeat()
      }

      ws.onmessage = (event) => {
        try {
          const msg: WSMessage = JSON.parse(event.data)
          if (msg.type === 'event' && msg.topic) {
            const cbs = listeners.get(msg.topic)
            if (cbs) cbs.forEach(cb => cb(msg.data))
          }
        } catch { /* ignore */ }
      }

      ws.onclose = () => {
        connected.value = false
        stopHeartbeat()
        if (reconnectCount < maxReconnects) {
          reconnectCount++
          reconnectTimer = setTimeout(connect, reconnectInterval)
        }
      }

      ws.onerror = () => { /* onclose 会触发重连 */ }
    } catch { /* ignore */ }
  }

  function disconnect() {
    reconnectCount = maxReconnects // 阻止重连
    stopHeartbeat()
    if (reconnectTimer) { clearTimeout(reconnectTimer); reconnectTimer = null }
    if (ws) { ws.close(); ws = null }
    connected.value = false
  }

  function send(msg: WSMessage) {
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify(msg))
    }
  }

  function subscribe(topic: string, callback: (data: unknown) => void): () => void {
    if (!listeners.has(topic)) listeners.set(topic, new Set())
    listeners.get(topic)!.add(callback)

    // 发送订阅消息 (如果连接还没建立, 存入 pending)
    if (ws && ws.readyState === WebSocket.OPEN) {
      send({ type: 'subscribe', topic })
    } else {
      pendingSubscriptions.add(topic)
    }

    return () => {
      listeners.get(topic)?.delete(callback)
      if (listeners.get(topic)?.size === 0) {
        listeners.delete(topic)
        send({ type: 'unsubscribe', topic })
      }
    }
  }

  function startHeartbeat() {
    stopHeartbeat()
    heartbeatTimer = setInterval(() => send({ type: 'ping' }), heartbeatInterval)
  }

  function stopHeartbeat() {
    if (heartbeatTimer) { clearInterval(heartbeatTimer); heartbeatTimer = null }
  }

  return { connected, connect, disconnect, subscribe }
})
