<script setup lang="ts">
import { computed, ref, onMounted, onUnmounted, watch } from 'vue'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import type { ChatMessage } from '@/stores/chatDB'

const props = defineProps<{
  message: ChatMessage
  isLast?: boolean
  isStreaming?: boolean
}>()

const emit = defineEmits<{
  delete: [id: string]
  regenerate: [id: string]
}>()

const isUser = computed(() => props.message.role === 'user')
const isAssistant = computed(() => props.message.role === 'assistant')

const showReasoning = ref(false)

// 文件附件
const imageFiles = computed(() =>
  (props.message.files || []).filter(f => f.type.startsWith('image/'))
)
const otherFiles = computed(() =>
  (props.message.files || []).filter(f => !f.type.startsWith('image/'))
)
function fileUrl(id: string) {
  return `/api/files/${id}`
}
function formatSize(bytes: number): string {
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB'
  return (bytes / 1024 / 1024).toFixed(1) + ' MB'
}
const copied = ref(false)
const messageEl = ref<HTMLElement | null>(null)

// 是否有思考内容
const hasReasoning = computed(() => !!props.message.reasoning?.trim())

// 格式化时间
const formattedTime = computed(() => {
  const d = new Date(props.message.createdAt)
  const h = String(d.getHours()).padStart(2, '0')
  const m = String(d.getMinutes()).padStart(2, '0')
  return `${h}:${m}`
})

// 安全的 Markdown 渲染
const renderedContent = computed(() => {
  const content = props.message.content || ''
  if (!content) return ''
  const html = marked.parse(content, { async: false }) as string
  return DOMPurify.sanitize(html, {
    ALLOWED_TAGS: ['p', 'br', 'strong', 'em', 'code', 'pre', 'ul', 'ol', 'li', 'a', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'blockquote', 'span', 'div', 'table', 'thead', 'tbody', 'tr', 'th', 'td', 'img', 'hr', 'del', 'sup', 'sub', 'details', 'summary'],
    ALLOWED_ATTR: ['href', 'target', 'class', 'rel', 'src', 'alt', 'width', 'height', 'align', 'colspan', 'rowspan'],
  })
})

// 思考内容渲染 (简单文本, 不做完整 markdown)
const renderedReasoning = computed(() => {
  const text = props.message.reasoning || ''
  if (!text) return ''
  // 基本转义 + 换行处理
  return text
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/\n/g, '<br>')
})

// 复制消息内容
function copyContent() {
  const text = props.message.content || ''
  navigator.clipboard.writeText(text).then(() => {
    copied.value = true
    setTimeout(() => { copied.value = false }, 2000)
  })
}

// 为代码块添加复制按钮 (MutationObserver 保证流式输出时也能覆盖新增 pre)
let observer: MutationObserver | null = null

function addCodeCopyButtons() {
  if (!messageEl.value) return
  const pres = messageEl.value.querySelectorAll('pre')
  pres.forEach(pre => {
    if (pre.querySelector('.code-copy-btn')) return
    const btn = document.createElement('button')
    btn.className = 'code-copy-btn'
    btn.textContent = 'Copy'
    btn.addEventListener('click', () => {
      const code = pre.querySelector('code')
      const text = code ? code.textContent || '' : pre.textContent || ''
      navigator.clipboard.writeText(text).then(() => {
        btn.textContent = 'Copied!'
        setTimeout(() => { btn.textContent = 'Copy' }, 2000)
      })
    })
    pre.style.position = 'relative'
    pre.appendChild(btn)
  })
}

onMounted(() => {
  addCodeCopyButtons()
  // 监听 DOM 变化 (流式输出时 v-html 持续更新)
  if (messageEl.value) {
    observer = new MutationObserver(() => addCodeCopyButtons())
    observer.observe(messageEl.value, { childList: true, subtree: true })
  }
})

onUnmounted(() => {
  observer?.disconnect()
  observer = null
})

// 静态消息 (历史加载) 内容变化时也补按钮
watch(() => props.message.content, () => {
  if (!props.isStreaming) addCodeCopyButtons()
})
</script>

<template>
  <div :class="['group flex gap-3', isUser ? 'flex-row-reverse' : '']">
    <!-- 头像 -->
    <div :class="[
      'w-8 h-8 rounded-full flex items-center justify-center shrink-0 text-sm font-medium',
      isUser ? 'bg-indigo-500 text-white' : 'bg-gray-200 text-gray-600'
    ]">
      {{ isUser ? 'U' : 'A' }}
    </div>

    <!-- 消息主体 -->
    <div class="flex-1 min-w-0" :class="isUser ? 'flex flex-col items-end' : ''">
      <!-- 思考过程 (折叠) -->
      <div v-if="hasReasoning && isAssistant" class="mb-2" :class="isUser ? 'max-w-[80%]' : 'max-w-[80%]'">
        <button
          @click="showReasoning = !showReasoning"
          class="flex items-center gap-1.5 text-xs text-violet-600 hover:text-violet-700 transition-colors py-1"
        >
          <svg :class="['w-3 h-3 transition-transform', showReasoning ? 'rotate-90' : '']" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
            <path stroke-linecap="round" stroke-linejoin="round" d="M9 5l7 7-7 7" />
          </svg>
          <span class="font-medium">思考过程</span>
          <span v-if="isStreaming && isLast && !message.content" class="flex gap-0.5 ml-1">
            <span class="w-1 h-1 bg-violet-400 rounded-full animate-bounce" style="animation-delay: 0ms"></span>
            <span class="w-1 h-1 bg-violet-400 rounded-full animate-bounce" style="animation-delay: 150ms"></span>
            <span class="w-1 h-1 bg-violet-400 rounded-full animate-bounce" style="animation-delay: 300ms"></span>
          </span>
        </button>
        <div v-show="showReasoning"
          class="mt-1 bg-violet-50 border border-violet-200 rounded-xl px-4 py-3 text-xs text-violet-800 leading-relaxed max-h-64 overflow-y-auto"
          v-html="renderedReasoning"
        ></div>
      </div>

      <!-- 图片附件 (消息气泡上方) -->
      <div v-if="imageFiles.length > 0" :class="['max-w-[80%] flex flex-wrap gap-2 mb-1', isUser ? 'justify-end' : '']">
        <a v-for="img in imageFiles" :key="img.id" :href="fileUrl(img.id)" target="_blank"
          class="block rounded-xl overflow-hidden border border-gray-200 shadow-sm hover:shadow-md transition-shadow">
          <img :src="fileUrl(img.id)" :alt="img.name"
            class="max-w-[280px] max-h-[240px] object-contain bg-gray-50" loading="lazy" />
        </a>
      </div>

      <!-- 消息气泡 -->
      <div :class="[
        'max-w-[80%] rounded-2xl px-4 py-2.5 text-sm leading-relaxed',
        isUser
          ? 'bg-indigo-500 text-white rounded-tr-sm'
          : 'bg-white border border-gray-200 text-gray-800 rounded-tl-sm shadow-sm'
      ]">
        <!-- 助手消息: Markdown 渲染 -->
        <div
          v-if="isAssistant"
          ref="messageEl"
          v-html="renderedContent"
          class="prose prose-sm max-w-none break-words
            [&_pre]:bg-gray-800 [&_pre]:text-gray-100 [&_pre]:rounded-lg [&_pre]:p-3 [&_pre]:my-2 [&_pre]:overflow-x-auto [&_pre]:text-xs
            [&_code]:bg-gray-100 [&_code]:text-red-600 [&_code]:px-1 [&_code]:py-0.5 [&_code]:rounded [&_code]:text-xs
            [&_pre_code]:bg-transparent [&_pre_code]:text-gray-100 [&_pre_code]:p-0
            [&_table]:border-collapse [&_th]:border [&_th]:border-gray-300 [&_th]:px-3 [&_th]:py-1.5 [&_th]:bg-gray-50
            [&_td]:border [&_td]:border-gray-300 [&_td]:px-3 [&_td]:py-1.5"
        ></div>
        <!-- 空内容 + 正在思考 -->
        <div v-else-if="isAssistant && !message.content && isStreaming && isLast" class="text-gray-400 text-xs italic">
          思考中...
        </div>
        <!-- 用户消息 -->
        <div v-else class="whitespace-pre-wrap break-words">{{ message.content }}</div>

        <!-- 非图片文件附件 -->
        <div v-if="otherFiles.length > 0" class="mt-2 space-y-1">
          <a v-for="f in otherFiles" :key="f.id" :href="fileUrl(f.id)" download :title="f.name"
            :class="['flex items-center gap-2 px-2.5 py-1.5 rounded-lg text-xs transition-colors',
              isUser ? 'bg-indigo-400/30 hover:bg-indigo-400/50 text-white' : 'bg-gray-50 hover:bg-gray-100 text-gray-600']">
            <svg class="w-4 h-4 shrink-0" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
              <path stroke-linecap="round" stroke-linejoin="round" d="M12 10v6m0 0l-3-3m3 3l3-3m2 8H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z" />
            </svg>
            <span class="truncate max-w-[200px]">{{ f.name }}</span>
            <span class="shrink-0 opacity-70">{{ formatSize(f.size) }}</span>
          </a>
        </div>
      </div>

      <!-- 底部: 时间 + 操作按钮 -->
      <div :class="['flex items-center gap-2 mt-1 h-6', isUser ? 'flex-row-reverse' : '']">
        <span class="text-[10px] text-gray-400">{{ formattedTime }}</span>

        <!-- 操作按钮 (hover 时显示) -->
        <div class="hidden group-hover:flex items-center gap-0.5">
          <!-- 复制 -->
          <button
            v-if="message.content"
            @click="copyContent"
            class="p-1 rounded text-gray-400 hover:text-gray-600 hover:bg-gray-100 transition-colors"
            :title="copied ? '已复制' : '复制'"
          >
            <svg v-if="!copied" class="w-3.5 h-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
              <path stroke-linecap="round" stroke-linejoin="round" d="M8 16H6a2 2 0 01-2-2V6a2 2 0 012-2h8a2 2 0 012 2v2m-6 12h8a2 2 0 002-2v-8a2 2 0 00-2-2h-8a2 2 0 00-2 2v8a2 2 0 002 2z" />
            </svg>
            <svg v-else class="w-3.5 h-3.5 text-green-500" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
              <path stroke-linecap="round" stroke-linejoin="round" d="M5 13l4 4L19 7" />
            </svg>
          </button>

          <!-- 重新生成 (仅助手最后一条) -->
          <button
            v-if="isAssistant && isLast && !isStreaming"
            @click="emit('regenerate', message.id)"
            class="p-1 rounded text-gray-400 hover:text-gray-600 hover:bg-gray-100 transition-colors"
            title="重新生成"
          >
            <svg class="w-3.5 h-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
              <path stroke-linecap="round" stroke-linejoin="round" d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15" />
            </svg>
          </button>

          <!-- 删除 -->
          <button
            v-if="!isStreaming"
            @click="emit('delete', message.id)"
            class="p-1 rounded text-gray-400 hover:text-red-500 hover:bg-red-50 transition-colors"
            title="删除"
          >
            <svg class="w-3.5 h-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
              <path stroke-linecap="round" stroke-linejoin="round" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" />
            </svg>
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
:deep(.code-copy-btn) {
  position: absolute;
  top: 6px;
  right: 6px;
  padding: 2px 8px;
  font-size: 11px;
  background: rgba(255,255,255,0.15);
  color: #ccc;
  border: 1px solid rgba(255,255,255,0.2);
  border-radius: 4px;
  cursor: pointer;
  opacity: 0;
  transition: opacity 0.15s;
}
:deep(pre:hover .code-copy-btn) {
  opacity: 1;
}
:deep(.code-copy-btn:hover) {
  background: rgba(255,255,255,0.25);
  color: #fff;
}
</style>
