/**
 * 对话历史 IndexedDB 存储
 * 使用原生 IndexedDB API (无第三方依赖)
 */

const DB_NAME = 'llm-web-tools'
const DB_VERSION = 1
const STORE_CONVERSATIONS = 'conversations'
const STORE_MESSAGES = 'messages'

export interface Conversation {
  id: string
  title: string
  providerId: string
  model: string
  systemPrompt?: string
  createdAt: number
  updatedAt: number
}

export interface FileAttachment {
  id: string
  name: string
  type: string
  size: number
}

export interface ChatMessage {
  id: string
  conversationId: string
  role: 'system' | 'user' | 'assistant' | 'tool'
  content: string
  reasoning?: string
  files?: FileAttachment[]
  toolCalls?: unknown[]
  toolCallId?: string
  createdAt: number
}

let db: IDBDatabase | null = null

function openDB(): Promise<IDBDatabase> {
  if (db) return Promise.resolve(db)

  return new Promise((resolve, reject) => {
    const request = indexedDB.open(DB_NAME, DB_VERSION)

    request.onupgradeneeded = (event) => {
      const database = (event.target as IDBOpenDBRequest).result

      // 对话表
      if (!database.objectStoreNames.contains(STORE_CONVERSATIONS)) {
        const convStore = database.createObjectStore(STORE_CONVERSATIONS, { keyPath: 'id' })
        convStore.createIndex('updatedAt', 'updatedAt', { unique: false })
      }

      // 消息表
      if (!database.objectStoreNames.contains(STORE_MESSAGES)) {
        const msgStore = database.createObjectStore(STORE_MESSAGES, { keyPath: 'id' })
        msgStore.createIndex('conversationId', 'conversationId', { unique: false })
        msgStore.createIndex('createdAt', 'createdAt', { unique: false })
      }
    }

    request.onsuccess = (event) => {
      db = (event.target as IDBOpenDBRequest).result
      resolve(db)
    }

    request.onerror = () => {
      reject(new Error('Failed to open IndexedDB'))
    }
  })
}

// --- 对话操作 ---

export async function getConversations(): Promise<Conversation[]> {
  const database = await openDB()
  return new Promise((resolve, reject) => {
    const tx = database.transaction(STORE_CONVERSATIONS, 'readonly')
    const store = tx.objectStore(STORE_CONVERSATIONS)
    const index = store.index('updatedAt')
    const request = index.getAll()

    request.onsuccess = () => {
      // 按 updatedAt 降序排列
      const conversations = (request.result as Conversation[]).reverse()
      resolve(conversations)
    }
    request.onerror = () => reject(request.error)
  })
}

export async function getConversation(id: string): Promise<Conversation | undefined> {
  const database = await openDB()
  return new Promise((resolve, reject) => {
    const tx = database.transaction(STORE_CONVERSATIONS, 'readonly')
    const store = tx.objectStore(STORE_CONVERSATIONS)
    const request = store.get(id)

    request.onsuccess = () => resolve(request.result as Conversation | undefined)
    request.onerror = () => reject(request.error)
  })
}

export async function saveConversation(conv: Conversation): Promise<void> {
  const database = await openDB()
  return new Promise((resolve, reject) => {
    const tx = database.transaction(STORE_CONVERSATIONS, 'readwrite')
    const store = tx.objectStore(STORE_CONVERSATIONS)
    const request = store.put(toPlain(conv))

    request.onsuccess = () => resolve()
    request.onerror = () => reject(request.error)
  })
}

export async function deleteConversation(id: string): Promise<void> {
  const database = await openDB()
  return new Promise((resolve, reject) => {
    const tx = database.transaction([STORE_CONVERSATIONS, STORE_MESSAGES], 'readwrite')

    // 删除对话
    tx.objectStore(STORE_CONVERSATIONS).delete(id)

    // 删除对话下的所有消息
    const msgStore = tx.objectStore(STORE_MESSAGES)
    const index = msgStore.index('conversationId')
    const cursorRequest = index.openCursor(IDBKeyRange.only(id))

    cursorRequest.onsuccess = (event) => {
      const cursor = (event.target as IDBRequest).result
      if (cursor) {
        cursor.delete()
        cursor.continue()
      }
    }

    tx.oncomplete = () => resolve()
    tx.onerror = () => reject(tx.error)
  })
}

// --- 消息操作 ---

export async function getMessages(conversationId: string): Promise<ChatMessage[]> {
  const database = await openDB()
  return new Promise((resolve, reject) => {
    const tx = database.transaction(STORE_MESSAGES, 'readonly')
    const store = tx.objectStore(STORE_MESSAGES)
    const index = store.index('conversationId')
    const request = index.getAll(IDBKeyRange.only(conversationId))

    request.onsuccess = () => {
      const messages = (request.result as ChatMessage[]).sort((a, b) => a.createdAt - b.createdAt)
      resolve(messages)
    }
    request.onerror = () => reject(request.error)
  })
}

export async function saveMessage(msg: ChatMessage): Promise<void> {
  const database = await openDB()
  return new Promise((resolve, reject) => {
    const tx = database.transaction(STORE_MESSAGES, 'readwrite')
    const store = tx.objectStore(STORE_MESSAGES)
    const request = store.put(toPlain(msg))

    request.onsuccess = () => resolve()
    request.onerror = () => reject(request.error)
  })
}

export async function deleteMessage(id: string): Promise<void> {
  const database = await openDB()
  return new Promise((resolve, reject) => {
    const tx = database.transaction(STORE_MESSAGES, 'readwrite')
    const store = tx.objectStore(STORE_MESSAGES)
    store.delete(id)
    tx.oncomplete = () => resolve()
    tx.onerror = () => reject(tx.error)
  })
}

export async function updateMessage(id: string, content: string): Promise<void> {
  const database = await openDB()
  return new Promise((resolve, reject) => {
    const tx = database.transaction(STORE_MESSAGES, 'readwrite')
    const store = tx.objectStore(STORE_MESSAGES)
    const getReq = store.get(id)

    getReq.onsuccess = () => {
      const msg = getReq.result as ChatMessage
      if (msg) {
        msg.content = content
        store.put(msg)
      }
    }
    getReq.onerror = () => reject(getReq.error)
    // 等待整个事务完成, 确保 put 落盘
    tx.oncomplete = () => resolve()
    tx.onerror = () => reject(tx.error)
  })
}

// --- 工具函数 ---

/** 将可能被 Vue Proxy 包裹的对象转为可被 IndexedDB 结构化克隆的纯对象 */
function toPlain<T>(obj: T): T {
  return JSON.parse(JSON.stringify(obj))
}

export function generateId(): string {
  return Date.now().toString(36) + Math.random().toString(36).substring(2, 8)
}
