import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import {
  type Conversation, type ChatMessage, type FileAttachment,
  getConversations, saveConversation, deleteConversation as deleteConv,
  getMessages, saveMessage, deleteMessage as deleteMsg,
  generateId,
} from './chatDB'
import { api } from '@/api/request'

export interface ProviderInfo {
  id: string
  type: string
  name: string
  endpoint: string
  api_key: string
  default_model: string
  process_id?: string
}

export const useChatStore = defineStore('chat', () => {
  // --- 状态 ---
  const conversations = ref<Conversation[]>([])
  const currentConversationId = ref<string | null>(null)
  const messages = ref<ChatMessage[]>([])
  const providers = ref<ProviderInfo[]>([])
  const selectedProviderId = ref<string>('')
  const selectedModel = ref<string>('')
  const systemPrompt = ref<string>('')
  const isStreaming = ref(false)
  const isUploading = ref(false)
  let streamAbort: AbortController | null = null

  // 图片 base64 内存缓存 (fileId -> dataURL)
  const imageCache = new Map<string, string>()

  // --- 计算属性 ---
  const currentConversation = computed(() =>
    conversations.value.find(c => c.id === currentConversationId.value)
  )
  const selectedProvider = computed(() =>
    providers.value.find(p => p.id === selectedProviderId.value)
  )

  // ========== Provider 操作 ==========

  async function loadProviders() {
    try {
      const res = await api.get('/api/llm/providers')
      providers.value = res.data.data || []
      if (!selectedProviderId.value && providers.value.length > 0) {
        selectedProviderId.value = providers.value[0].id
        selectedModel.value = providers.value[0].default_model
      }
    } catch { /* ignore */ }
  }

  async function loadModels(providerId: string): Promise<{ id: string; name?: string }[]> {
    try {
      const res = await api.get(`/api/llm/providers/${providerId}/models`)
      return res.data.data || []
    } catch { return [] }
  }

  async function addProvider(provider: Omit<ProviderInfo, 'process_id'> & { process_id?: string }) {
    const res = await api.post('/api/llm/providers', provider)
    await loadProviders()
    return res.data
  }

  async function updateProvider(id: string, provider: Partial<ProviderInfo>) {
    const res = await api.put(`/api/llm/providers/${id}`, provider)
    await loadProviders()
    return res.data
  }

  async function deleteProvider(id: string) {
    const res = await api.delete(`/api/llm/providers/${id}`)
    await loadProviders()
    if (selectedProviderId.value === id) {
      selectedProviderId.value = providers.value.length > 0 ? providers.value[0].id : ''
      selectedModel.value = providers.value.length > 0 ? providers.value[0].default_model : ''
    }
    return res.data
  }

  async function checkProviderHealth(id: string): Promise<{ healthy: boolean; error?: string }> {
    try {
      const res = await api.get(`/api/llm/providers/${id}/health`)
      return res.data.data || { healthy: false }
    } catch { return { healthy: false, error: '请求失败' } }
  }

  // ========== 对话操作 ==========

  async function loadConversations() {
    conversations.value = await getConversations()
  }

  async function createConversation(): Promise<string> {
    const conv: Conversation = {
      id: generateId(),
      title: '新对话',
      providerId: selectedProviderId.value,
      model: selectedModel.value,
      systemPrompt: systemPrompt.value || undefined,
      createdAt: Date.now(),
      updatedAt: Date.now(),
    }
    await saveConversation(conv)
    conversations.value.unshift(conv)
    currentConversationId.value = conv.id
    messages.value = []
    return conv.id
  }

  async function selectConversation(id: string) {
    currentConversationId.value = id
    messages.value = await getMessages(id)

    // 恢复该对话的 Provider / Model / System Prompt
    const conv = conversations.value.find(c => c.id === id)
    if (conv) {
      if (conv.providerId && providers.value.some(p => p.id === conv.providerId)) {
        selectedProviderId.value = conv.providerId
      }
      if (conv.model) {
        selectedModel.value = conv.model
      }
      systemPrompt.value = conv.systemPrompt || ''
    }
  }

  async function deleteConversation(id: string) {
    const convMsgs = await getMessages(id)
    for (const m of convMsgs) {
      deleteBackendFiles(m.files)
    }
    await deleteConv(id)
    conversations.value = conversations.value.filter(c => c.id !== id)
    if (currentConversationId.value === id) {
      currentConversationId.value = null
      messages.value = []
      systemPrompt.value = ''
    }
  }

  async function renameConversation(id: string, title: string) {
    const conv = conversations.value.find(c => c.id === id)
    if (conv) {
      conv.title = title
      conv.updatedAt = Date.now()
      await saveConversation(conv)
    }
  }

  /** 保存当前对话的 system prompt (防抖, 停止输入 500ms 后写 IndexedDB) */
  let systemPromptTimer: ReturnType<typeof setTimeout> | null = null
  function updateSystemPrompt(prompt: string) {
    systemPrompt.value = prompt
    if (systemPromptTimer) clearTimeout(systemPromptTimer)
    systemPromptTimer = setTimeout(() => {
      const conv = conversations.value.find(c => c.id === currentConversationId.value)
      if (conv) {
        conv.systemPrompt = prompt || undefined
        conv.updatedAt = Date.now()
        saveConversation(conv)
      }
    }, 500)
  }

  /** 将当前 Provider/Model 选择回写到对话记录 */
  let convSyncTimer: ReturnType<typeof setTimeout> | null = null
  function syncProviderModelToConversation() {
    if (convSyncTimer) clearTimeout(convSyncTimer)
    convSyncTimer = setTimeout(() => {
      const conv = conversations.value.find(c => c.id === currentConversationId.value)
      if (conv && (conv.providerId !== selectedProviderId.value || conv.model !== selectedModel.value)) {
        conv.providerId = selectedProviderId.value
        conv.model = selectedModel.value
        conv.updatedAt = Date.now()
        saveConversation(conv)
      }
    }, 300)
  }

  // ========== 文件工具 ==========

  async function uploadFile(file: File): Promise<FileAttachment> {
    const formData = new FormData()
    formData.append('file', file)
    const res = await api.post('/api/files/upload', formData, {
      headers: { 'Content-Type': 'multipart/form-data' },
    })
    return res.data.data
  }

  function readAsDataURL(file: File): Promise<string> {
    return new Promise((resolve, reject) => {
      const reader = new FileReader()
      reader.onload = () => resolve(reader.result as string)
      reader.onerror = reject
      reader.readAsDataURL(file)
    })
  }

  function readAsText(file: File): Promise<string> {
    return new Promise((resolve, reject) => {
      const reader = new FileReader()
      reader.onload = () => resolve(reader.result as string)
      reader.onerror = reject
      reader.readAsText(file)
    })
  }

  async function fetchImageAsDataURL(fileId: string): Promise<string> {
    const res = await fetch(`/api/files/${fileId}`)
    if (!res.ok) throw new Error('fetch failed')
    const blob = await res.blob()
    return new Promise((resolve, reject) => {
      const reader = new FileReader()
      reader.onload = () => resolve(reader.result as string)
      reader.onerror = reject
      reader.readAsDataURL(blob)
    })
  }

  async function collectImageDataUrls(
    msgs: ChatMessage[],
    newEntries?: Map<string, string>,
  ): Promise<Map<string, string>> {
    if (newEntries) {
      for (const [id, dataUrl] of newEntries) imageCache.set(id, dataUrl)
    }
    const toFetch: string[] = []
    for (const m of msgs) {
      for (const f of m.files || []) {
        if (f.type.startsWith('image/') && !imageCache.has(f.id)) toFetch.push(f.id)
      }
    }
    if (toFetch.length > 0) {
      await Promise.all(toFetch.map(async id => {
        try { imageCache.set(id, await fetchImageAsDataURL(id)) } catch { /* skip */ }
      }))
    }
    const result = new Map<string, string>()
    for (const m of msgs) {
      for (const f of m.files || []) {
        if (f.type.startsWith('image/') && imageCache.has(f.id)) {
          result.set(f.id, imageCache.get(f.id)!)
        }
      }
    }
    return result
  }

  function deleteBackendFiles(files?: FileAttachment[]) {
    if (!files?.length) return
    for (const f of files) {
      api.delete(`/api/files/${f.id}`).catch(() => {})
      imageCache.delete(f.id)
    }
  }

  // ========== LLM 请求构建 ==========

  function buildReqMessage(m: ChatMessage, imageDataUrls?: Map<string, string>) {
    const hasImages = imageDataUrls && m.files?.some(f => f.type.startsWith('image/') && imageDataUrls.has(f.id))
    if (hasImages) {
      const parts: unknown[] = []
      if (m.content) parts.push({ type: 'text', text: m.content })
      for (const f of m.files || []) {
        if (f.type.startsWith('image/')) {
          const dataUrl = imageDataUrls!.get(f.id)
          if (dataUrl) parts.push({ type: 'image_url', image_url: { url: dataUrl } })
        }
      }
      return { role: m.role, content: parts.length > 0 ? parts : m.content }
    }
    return { role: m.role, content: m.content }
  }

  /** 构建完整的 LLM messages 数组 (含 system prompt + 历史消息 + 多模态) */
  async function buildFullReqMessages(
    convId: string,
    excludeId: string,
    newImageEntries?: Map<string, string>,
  ) {
    const convMsgs = messages.value.filter(m => m.conversationId === convId && m.id !== excludeId)
    const imgUrls = await collectImageDataUrls(convMsgs, newImageEntries)
    const reqMessages: unknown[] = []

    // System prompt
    if (systemPrompt.value.trim()) {
      reqMessages.push({ role: 'system', content: systemPrompt.value.trim() })
    }

    for (const m of convMsgs) {
      reqMessages.push(buildReqMessage(m, imgUrls))
    }
    return reqMessages
  }

  // ========== 核心: 流式请求 (共用逻辑) ==========

  /**
   * 向 LLM 发送流式请求, 将结果写入 assistantMsg
   * 调用方负责: 创建 assistantMsg 占位 + push 到 messages + 构建 reqMessages
   */
  async function streamChat(convId: string, reqMessages: unknown[], assistantMsg: ChatMessage): Promise<void> {
    isStreaming.value = true
    streamAbort = new AbortController()

    try {
      const token = localStorage.getItem('auth_token')
      const headers: Record<string, string> = { 'Content-Type': 'application/json' }
      if (token) headers['Authorization'] = `Bearer ${token}`

      const response = await fetch('/api/chat/completions', {
        method: 'POST',
        headers,
        body: JSON.stringify({
          provider: selectedProviderId.value,
          model: selectedModel.value,
          messages: reqMessages,
          stream: true,
        }),
        signal: streamAbort.signal,
      })

      if (!response.ok) {
        const errBody = await response.text()
        let errorMsg = `HTTP ${response.status}`
        try {
          const parsed = JSON.parse(errBody)
          errorMsg = parsed.message || errorMsg
        } catch { /* ignore */ }
        throw new Error(errorMsg)
      }

      const reader = response.body?.getReader()
      if (!reader) throw new Error('ReadableStream not supported')

      const decoder = new TextDecoder()
      let buffer = ''
      let streamDone = false

      while (!streamDone) {
        const { done, value } = await reader.read()
        if (done) break

        buffer += decoder.decode(value, { stream: true })
        const lines = buffer.split('\n')
        buffer = lines.pop() || ''

        for (const line of lines) {
          if (!line.startsWith('data: ')) continue
          const data = line.slice(6)
          if (data === '[DONE]') { streamDone = true; break }

          try {
            const chunk = JSON.parse(data)
            const delta = chunk.choices?.[0]?.delta
            let updated = false
            if (delta?.reasoning_content) {
              assistantMsg.reasoning = (assistantMsg.reasoning || '') + delta.reasoning_content
              updated = true
            }
            if (delta?.content) {
              assistantMsg.content += delta.content
              updated = true
            }
            if (updated) {
              const idx = messages.value.findIndex(m => m.id === assistantMsg.id)
              if (idx >= 0) messages.value[idx] = { ...assistantMsg }
            }
          } catch { /* ignore parse errors */ }
        }
      }

      // 流正常结束: 保存消息 + 更新对话时间
      await saveMessage(assistantMsg)
      const conv = conversations.value.find(c => c.id === convId)
      if (conv) {
        conv.updatedAt = Date.now()
        await saveConversation(conv)
      }
    } catch (err) {
      if ((err as Error).name === 'AbortError') {
        if (assistantMsg.content || assistantMsg.reasoning) {
          await saveMessage(assistantMsg)
        } else {
          messages.value = messages.value.filter(m => m.id !== assistantMsg.id)
        }
      } else {
        assistantMsg.content = `**Error:** ${(err as Error).message}`
        const idx = messages.value.findIndex(m => m.id === assistantMsg.id)
        if (idx >= 0) messages.value[idx] = { ...assistantMsg }
        await saveMessage(assistantMsg)
      }
    } finally {
      isStreaming.value = false
      streamAbort = null
    }
  }

  // ========== 消息操作 ==========

  async function sendMessage(content: string, attachedFiles?: File[]): Promise<void> {
    if ((!content.trim() && !attachedFiles?.length) || isStreaming.value) return

    let convId = currentConversationId.value
    if (!convId) convId = await createConversation()

    // 上传文件
    const fileAttachments: FileAttachment[] = []
    const currentImageDataUrls = new Map<string, string>()
    let textFileContent = ''

    if (attachedFiles?.length) {
      isUploading.value = true
      try {
        for (const file of attachedFiles) {
          const attachment = await uploadFile(file)
          fileAttachments.push(attachment)
          if (file.type.startsWith('image/')) {
            currentImageDataUrls.set(attachment.id, await readAsDataURL(file))
          } else if (file.type.startsWith('text/') || ['application/json', 'text/csv'].includes(file.type)) {
            try {
              const text = await readAsText(file)
              textFileContent += `\n\n--- ${file.name} ---\n${text}\n--- end ---\n`
            } catch { /* ignore */ }
          }
        }
      } catch (err) {
        isUploading.value = false
        throw new Error(`文件上传失败: ${(err as Error).message}`)
      }
      isUploading.value = false
    }

    const fullContent = (content.trim() + textFileContent).trim()

    // 保存用户消息
    const userMsg: ChatMessage = {
      id: generateId(),
      conversationId: convId,
      role: 'user',
      content: fullContent,
      files: fileAttachments.length > 0 ? fileAttachments : undefined,
      createdAt: Date.now(),
    }
    messages.value.push(userMsg)
    await saveMessage(userMsg)

    // 自动命名
    const conv = conversations.value.find(c => c.id === convId)
    if (conv && conv.title === '新对话') {
      const title = content.trim().slice(0, 30) + (content.length > 30 ? '...' : '')
      conv.title = title
      conv.updatedAt = Date.now()
      await saveConversation(conv)
    }

    // 创建助手占位 + 发起流式请求
    const assistantMsg: ChatMessage = {
      id: generateId(),
      conversationId: convId,
      role: 'assistant',
      content: '',
      createdAt: Date.now(),
    }
    messages.value.push(assistantMsg)

    const reqMessages = await buildFullReqMessages(convId, assistantMsg.id, currentImageDataUrls)
    await streamChat(convId, reqMessages, assistantMsg)
  }

  async function deleteMessage(msgId: string) {
    const msg = messages.value.find(m => m.id === msgId)
    deleteBackendFiles(msg?.files)
    await deleteMsg(msgId)
    messages.value = messages.value.filter(m => m.id !== msgId)
  }

  async function regenerateMessage(msgId: string) {
    if (isStreaming.value) return

    const msgIdx = messages.value.findIndex(m => m.id === msgId)
    if (msgIdx < 0) return
    const targetMsg = messages.value[msgIdx]
    if (targetMsg.role !== 'assistant') return

    const convId = targetMsg.conversationId

    // 删除该条及之后的所有消息
    const toDelete = messages.value.slice(msgIdx)
    for (const m of toDelete) {
      deleteBackendFiles(m.files)
      await deleteMsg(m.id)
    }
    messages.value = messages.value.slice(0, msgIdx)

    const lastUserMsg = [...messages.value].reverse().find(m => m.role === 'user' && m.conversationId === convId)
    if (!lastUserMsg) return

    // 创建助手占位 + 发起流式请求
    const assistantMsg: ChatMessage = {
      id: generateId(),
      conversationId: convId,
      role: 'assistant',
      content: '',
      createdAt: Date.now(),
    }
    messages.value.push(assistantMsg)

    const reqMessages = await buildFullReqMessages(convId, assistantMsg.id)
    await streamChat(convId, reqMessages, assistantMsg)
  }

  function abortStream() {
    streamAbort?.abort()
    streamAbort = null
  }

  return {
    // 状态
    conversations, currentConversationId, messages,
    providers, selectedProviderId, selectedModel,
    systemPrompt, isStreaming, isUploading,
    // 计算
    currentConversation, selectedProvider,
    // 方法
    loadProviders, loadModels, addProvider, updateProvider, deleteProvider, checkProviderHealth,
    loadConversations, createConversation, selectConversation, deleteConversation, renameConversation,
    updateSystemPrompt, syncProviderModelToConversation,
    uploadFile, sendMessage, deleteMessage, regenerateMessage, abortStream,
  }
})
