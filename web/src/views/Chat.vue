<script setup lang="ts">
import { ref, nextTick, onMounted, onUnmounted, watch, computed } from 'vue'
import { useChatStore } from '@/stores/chat'
import ChatSidebar from '@/components/ChatSidebar.vue'
import ChatMessage from '@/components/ChatMessage.vue'

const store = useChatStore()
const inputText = ref('')
const messagesContainer = ref<HTMLElement | null>(null)
const inputRef = ref<HTMLTextAreaElement | null>(null)
const fileInputRef = ref<HTMLInputElement | null>(null)
const showSystemPrompt = ref(false)

// 模型列表 + 搜索
const models = ref<{ id: string; name?: string }[]>([])
const modelSearch = ref('')
const showModelDropdown = ref(false)
const modelDropdownRef = ref<HTMLElement | null>(null)

const filteredModels = computed(() => {
  const q = modelSearch.value.toLowerCase()
  if (!q) return models.value
  return models.value.filter(m =>
    (m.name || m.id).toLowerCase().includes(q) || m.id.toLowerCase().includes(q)
  )
})

const selectedModelName = computed(() => {
  const m = models.value.find(m => m.id === store.selectedModel)
  return m ? (m.name || m.id) : store.selectedModel || '选择模型'
})

function selectModel(id: string) {
  store.selectedModel = id
  showModelDropdown.value = false
  modelSearch.value = ''
}

function toggleModelDropdown() {
  showModelDropdown.value = !showModelDropdown.value
  if (showModelDropdown.value) {
    modelSearch.value = ''
    nextTick(() => {
      const input = modelDropdownRef.value?.querySelector('input')
      input?.focus()
    })
  }
}

// 点击外部关闭
function onClickOutsideModel(e: Event) {
  if (modelDropdownRef.value && !modelDropdownRef.value.contains(e.target as Node)) {
    showModelDropdown.value = false
    modelSearch.value = ''
  }
}

onMounted(() => {
  document.addEventListener('click', onClickOutsideModel, true)
})

onUnmounted(() => {
  document.removeEventListener('click', onClickOutsideModel, true)
})

// 待发送文件
const pendingFiles = ref<{ file: File; preview: string }[]>([])
const isDragOver = ref(false)

/** 确保 selectedModel 有值: 优先保留当前值, 否则用 provider 默认模型, 否则用列表第一个 */
function ensureModelSelected() {
  if (store.selectedModel && models.value.some(m => m.id === store.selectedModel)) return
  const provider = store.providers.find(p => p.id === store.selectedProviderId)
  if (provider?.default_model && models.value.some(m => m.id === provider.default_model)) {
    store.selectedModel = provider.default_model
  } else if (models.value.length > 0) {
    store.selectedModel = models.value[0].id
  }
}

onMounted(async () => {
  await store.loadProviders()
  await store.loadConversations()
  if (store.selectedProviderId) {
    models.value = await store.loadModels(store.selectedProviderId)
    ensureModelSelected()
  }
})

// Provider 变更时加载模型列表 + 回写对话
watch(() => store.selectedProviderId, async (newId) => {
  if (newId) {
    models.value = await store.loadModels(newId)
    // 切 provider 时重置为该 provider 的默认模型
    const provider = store.providers.find(p => p.id === newId)
    store.selectedModel = ''
    if (provider?.default_model) {
      store.selectedModel = provider.default_model
    }
    ensureModelSelected()
    store.syncProviderModelToConversation()
  }
})

// Model 变更时回写对话
watch(() => store.selectedModel, () => {
  store.syncProviderModelToConversation()
})

// 切换对话后确保模型有效 (可能对话保存的模型已下线)
watch(() => store.currentConversationId, async () => {
  if (store.selectedProviderId) {
    models.value = await store.loadModels(store.selectedProviderId)
    ensureModelSelected()
  }
})

// 消息数量变化时滚动到底部
watch(() => store.messages.length, () => {
  autoScrollToBottom()
})

// 流式输出时: 监听最后一条消息变化
watch(() => {
  const msgs = store.messages
  if (msgs.length === 0) return 0
  const last = msgs[msgs.length - 1]
  return (last.content?.length || 0) + (last.reasoning?.length || 0)
}, () => {
  autoScrollToBottom()
})

function autoScrollToBottom() {
  nextTick(() => {
    const el = messagesContainer.value
    if (!el) return
    const isNearBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 150
    if (isNearBottom) {
      el.scrollTop = el.scrollHeight
    }
  })
}

const sendError = ref('')

async function handleSend() {
  const text = inputText.value.trim()
  const files = pendingFiles.value.map(pf => pf.file)
  if ((!text && files.length === 0) || store.isStreaming) return

  inputText.value = ''
  pendingFiles.value = []
  sendError.value = ''
  resetTextareaHeight()

  try {
    await store.sendMessage(text, files.length > 0 ? files : undefined)
  } catch (err) {
    sendError.value = (err as Error).message || '发送失败'
    setTimeout(() => { sendError.value = '' }, 5000)
  }

  nextTick(() => {
    inputRef.value?.focus()
  })
}

function handleKeyDown(e: KeyboardEvent) {
  if (e.key === 'Enter' && !e.shiftKey) {
    e.preventDefault()
    handleSend()
  }
}

// textarea 自动高度
function autoResize() {
  const el = inputRef.value
  if (!el) return
  el.style.height = 'auto'
  el.style.height = Math.min(el.scrollHeight, 160) + 'px'
}

function resetTextareaHeight() {
  nextTick(() => {
    const el = inputRef.value
    if (el) el.style.height = 'auto'
  })
}

// --- 文件操作 ---

function openFilePicker() {
  fileInputRef.value?.click()
}

function handleFileSelect(e: Event) {
  const input = e.target as HTMLInputElement
  if (input.files) {
    addFiles(Array.from(input.files))
  }
  input.value = '' // 允许重复选择同一文件
}

function addFiles(files: File[]) {
  for (const file of files) {
    if (file.size > 20 * 1024 * 1024) {
      alert(`文件 "${file.name}" 超过 20MB 限制`)
      continue
    }
    const preview = file.type.startsWith('image/') ? URL.createObjectURL(file) : ''
    pendingFiles.value.push({ file, preview })
  }
}

function removePendingFile(index: number) {
  const item = pendingFiles.value[index]
  if (item.preview) URL.revokeObjectURL(item.preview)
  pendingFiles.value.splice(index, 1)
}

function formatFileSize(bytes: number): string {
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB'
  return (bytes / 1024 / 1024).toFixed(1) + ' MB'
}

// 粘贴图片
function handlePaste(e: ClipboardEvent) {
  const items = e.clipboardData?.items
  if (!items) return
  const files: File[] = []
  for (const item of items) {
    if (item.kind === 'file') {
      const file = item.getAsFile()
      if (file) files.push(file)
    }
  }
  if (files.length > 0) {
    addFiles(files)
  }
}

// 拖放文件
function handleDragOver(e: DragEvent) {
  e.preventDefault()
  isDragOver.value = true
}
function handleDragLeave() {
  isDragOver.value = false
}
function handleDrop(e: DragEvent) {
  e.preventDefault()
  isDragOver.value = false
  if (e.dataTransfer?.files) {
    addFiles(Array.from(e.dataTransfer.files))
  }
}

// 删除消息
async function handleDelete(msgId: string) {
  await store.deleteMessage(msgId)
}

// 重新生成
async function handleRegenerate(msgId: string) {
  await store.regenerateMessage(msgId)
}

const hasMessages = computed(() => store.messages.length > 0)
const canSend = computed(() => inputText.value.trim() || pendingFiles.value.length > 0)

function isLastAssistantMessage(msgId: string): boolean {
  const msgs = store.messages
  for (let i = msgs.length - 1; i >= 0; i--) {
    if (msgs[i].role === 'assistant') return msgs[i].id === msgId
  }
  return false
}
</script>

<template>
  <div class="flex h-full">
    <ChatSidebar />

    <div class="flex-1 flex flex-col h-full">
      <!-- 顶部工具栏 -->
      <div class="border-b border-gray-200 bg-white shrink-0">
        <div class="h-14 flex items-center px-4 gap-4">
          <select v-model="store.selectedProviderId"
            class="text-sm border border-gray-300 rounded-lg px-3 py-1.5 bg-white focus:outline-none focus:ring-2 focus:ring-indigo-500">
            <option value="" disabled>选择 Provider</option>
            <option v-for="p in store.providers" :key="p.id" :value="p.id">{{ p.name || p.id }}</option>
          </select>
          <!-- 可搜索模型下拉 -->
          <div ref="modelDropdownRef" class="relative">
            <button @click="toggleModelDropdown"
              class="flex items-center gap-1 text-sm border border-gray-300 rounded-lg px-3 py-1.5 bg-white hover:bg-gray-50 focus:outline-none focus:ring-2 focus:ring-indigo-500 min-w-[140px] max-w-[240px]">
              <span class="truncate flex-1 text-left">{{ selectedModelName }}</span>
              <svg class="w-3.5 h-3.5 text-gray-400 shrink-0" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
                <path stroke-linecap="round" stroke-linejoin="round" d="M19 9l-7 7-7-7" />
              </svg>
            </button>
            <div v-if="showModelDropdown"
              class="absolute top-full left-0 mt-1 w-72 bg-white border border-gray-200 rounded-xl shadow-lg z-50 overflow-hidden">
              <!-- 搜索框 -->
              <div class="p-2 border-b border-gray-100">
                <input v-model="modelSearch" placeholder="搜索模型..."
                  class="w-full border border-gray-200 rounded-lg px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500"
                  @keydown.enter.prevent="filteredModels.length && selectModel(filteredModels[0].id)"
                  @keydown.escape="showModelDropdown = false" />
              </div>
              <!-- 模型列表 -->
              <div class="max-h-60 overflow-y-auto">
                <button v-for="m in filteredModels" :key="m.id"
                  @click="selectModel(m.id)"
                  :class="['w-full text-left px-3 py-2 text-sm hover:bg-indigo-50 transition-colors flex items-center justify-between',
                    m.id === store.selectedModel ? 'bg-indigo-50 text-indigo-700' : 'text-gray-700']">
                  <span class="truncate">{{ m.name || m.id }}</span>
                  <svg v-if="m.id === store.selectedModel" class="w-4 h-4 text-indigo-500 shrink-0" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
                    <path stroke-linecap="round" stroke-linejoin="round" d="M5 13l4 4L19 7" />
                  </svg>
                </button>
                <div v-if="filteredModels.length === 0" class="px-3 py-4 text-sm text-gray-400 text-center">
                  无匹配模型
                </div>
              </div>
            </div>
          </div>
          <!-- System Prompt 开关 -->
          <button @click="showSystemPrompt = !showSystemPrompt"
            :class="['px-2.5 py-1.5 text-xs rounded-lg border transition-colors',
              store.systemPrompt ? 'border-violet-300 bg-violet-50 text-violet-600' : 'border-gray-300 text-gray-500 hover:bg-gray-50']"
          >
            <span>System</span>
            <span v-if="store.systemPrompt" class="ml-1 w-1.5 h-1.5 inline-block rounded-full bg-violet-500"></span>
          </button>
        </div>
        <!-- System Prompt 编辑区 (折叠) -->
        <div v-if="showSystemPrompt" class="px-4 pb-3">
          <textarea
            :value="store.systemPrompt"
            @input="store.updateSystemPrompt(($event.target as HTMLTextAreaElement).value)"
            placeholder="输入 System Prompt... (对当前对话生效)"
            rows="3"
            class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm resize-none focus:outline-none focus:ring-2 focus:ring-violet-500 focus:border-transparent"
          ></textarea>
        </div>
      </div>

      <!-- 消息区域 -->
      <div ref="messagesContainer" class="flex-1 overflow-y-auto bg-gray-50"
        @dragover="handleDragOver" @dragleave="handleDragLeave" @drop="handleDrop">

        <!-- 拖放遮罩 -->
        <div v-if="isDragOver"
          class="absolute inset-0 z-10 bg-indigo-500/10 border-2 border-dashed border-indigo-400 rounded-xl flex items-center justify-center pointer-events-none">
          <div class="bg-white rounded-xl shadow-lg px-6 py-4 text-indigo-600 font-medium">
            释放文件以添加附件
          </div>
        </div>

        <!-- 空状态 -->
        <div v-if="!hasMessages" class="flex items-center justify-center h-full">
          <div class="text-center text-gray-400">
            <div class="text-5xl mb-4">💬</div>
            <h3 class="text-lg font-medium mb-1">开始新对话</h3>
            <p class="text-sm">选择 Provider 和 Model，然后发送消息</p>
            <p class="text-xs mt-2 text-gray-300">支持粘贴或拖放图片</p>
          </div>
        </div>

        <!-- 消息列表 -->
        <div v-else class="max-w-3xl mx-auto py-6 px-4 space-y-4">
          <ChatMessage
            v-for="msg in store.messages"
            :key="msg.id"
            :message="msg"
            :is-last="isLastAssistantMessage(msg.id)"
            :is-streaming="store.isStreaming"
            @delete="handleDelete"
            @regenerate="handleRegenerate"
          />
          <div v-if="store.isStreaming && store.messages[store.messages.length - 1]?.content" class="flex items-center gap-2 text-gray-400 text-sm pl-11">
            <div class="flex gap-1">
              <span class="w-1.5 h-1.5 bg-gray-400 rounded-full animate-bounce" style="animation-delay: 0ms"></span>
              <span class="w-1.5 h-1.5 bg-gray-400 rounded-full animate-bounce" style="animation-delay: 150ms"></span>
              <span class="w-1.5 h-1.5 bg-gray-400 rounded-full animate-bounce" style="animation-delay: 300ms"></span>
            </div>
          </div>
        </div>
      </div>

      <!-- 输入区域 -->
      <div class="border-t border-gray-200 bg-white p-4 shrink-0">
        <div class="max-w-3xl mx-auto">
          <!-- 错误提示 -->
          <div v-if="sendError"
            class="mb-2 px-3 py-2 bg-red-50 border border-red-200 rounded-lg text-xs text-red-600 flex items-center justify-between">
            <span>{{ sendError }}</span>
            <button @click="sendError = ''" class="text-red-400 hover:text-red-600 ml-2">✕</button>
          </div>
          <!-- 文件预览 -->
          <div v-if="pendingFiles.length > 0" class="flex flex-wrap gap-2 mb-3">
            <div v-for="(pf, idx) in pendingFiles" :key="idx"
              class="relative group flex items-center gap-2 bg-gray-50 border border-gray-200 rounded-lg px-3 py-2 text-xs">
              <!-- 图片缩略图 -->
              <img v-if="pf.preview" :src="pf.preview" class="w-10 h-10 rounded object-cover" />
              <!-- 文件图标 -->
              <div v-else class="w-10 h-10 rounded bg-gray-200 flex items-center justify-center text-gray-500 text-lg">
                📄
              </div>
              <div class="min-w-0">
                <div class="font-medium text-gray-700 truncate max-w-[120px]">{{ pf.file.name }}</div>
                <div class="text-gray-400">{{ formatFileSize(pf.file.size) }}</div>
              </div>
              <!-- 移除按钮 -->
              <button @click="removePendingFile(idx)"
                class="absolute -top-1.5 -right-1.5 w-5 h-5 bg-gray-500 text-white rounded-full text-xs flex items-center justify-center hover:bg-red-500 opacity-0 group-hover:opacity-100 transition-opacity">
                ✕
              </button>
            </div>
          </div>

          <div class="relative flex items-end gap-2">
            <!-- 附件按钮 -->
            <button @click="openFilePicker" :disabled="store.isStreaming"
              class="shrink-0 p-3 text-gray-400 hover:text-gray-600 hover:bg-gray-100 rounded-xl transition-colors disabled:opacity-50"
              title="添加附件">
              <svg class="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
                <path stroke-linecap="round" stroke-linejoin="round" d="M15.172 7l-6.586 6.586a2 2 0 102.828 2.828l6.414-6.586a4 4 0 00-5.656-5.656l-6.415 6.585a6 6 0 108.486 8.486L20.5 13" />
              </svg>
            </button>
            <input ref="fileInputRef" type="file" multiple class="hidden" @change="handleFileSelect"
              accept="image/*,.txt,.md,.csv,.json,.log,.xml,.yaml,.yml,.js,.ts,.py,.go,.java,.c,.cpp,.h,.html,.css" />

            <textarea
              ref="inputRef"
              v-model="inputText"
              @keydown="handleKeyDown"
              @input="autoResize"
              @paste="handlePaste"
              :disabled="store.isStreaming"
              placeholder="输入消息... (Enter 发送, Shift+Enter 换行, 可粘贴图片)"
              rows="1"
              class="flex-1 resize-none border border-gray-300 rounded-xl px-4 py-3 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500 focus:border-transparent disabled:opacity-50 overflow-y-auto transition-[height]"
              style="max-height: 160px"
            ></textarea>

            <button
              v-if="!store.isStreaming"
              @click="handleSend"
              :disabled="!canSend || store.isUploading"
              class="shrink-0 bg-indigo-500 text-white rounded-xl px-4 py-3 text-sm font-medium hover:bg-indigo-600 disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
            >{{ store.isUploading ? '上传中...' : '发送' }}</button>
            <button
              v-else
              @click="store.abortStream()"
              class="shrink-0 bg-red-500 text-white rounded-xl px-4 py-3 text-sm font-medium hover:bg-red-600 transition-colors"
            >停止</button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
