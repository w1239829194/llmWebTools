<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { api } from '@/api/request'

interface Task {
  id: string
  prompt: string
  status: string
  result?: unknown
  logs?: string[]
  error?: string
  created_at?: string
}

const tasks = ref<Task[]>([])
const selectedTask = ref<Task | null>(null)
const prompt = ref('')
const isSubmitting = ref(false)
const healthy = ref<boolean | null>(null)

onMounted(async () => {
  await checkHealth()
  await loadTasks()
})

async function checkHealth() {
  try {
    const res = await api.get('/api/openclaw/health')
    healthy.value = res.data.data?.healthy === true
  } catch {
    healthy.value = false
  }
}

async function loadTasks() {
  try {
    const res = await api.get('/api/openclaw/tasks')
    tasks.value = res.data.data || []
  } catch { /* ignore */ }
}

async function createTask() {
  if (!prompt.value.trim() || isSubmitting.value) return
  isSubmitting.value = true
  try {
    const res = await api.post('/api/openclaw/tasks', { prompt: prompt.value.trim() })
    prompt.value = ''
    await loadTasks()
    if (res.data.data?.id) selectTask(res.data.data.id)
  } catch (err) {
    alert('创建失败: ' + (err as Error).message)
  } finally {
    isSubmitting.value = false
  }
}

async function selectTask(id: string) {
  try {
    const res = await api.get(`/api/openclaw/tasks/${id}`)
    selectedTask.value = res.data.data
  } catch { /* ignore */ }
}

function statusColor(status: string) {
  switch (status) {
    case 'completed': return 'text-green-600 bg-green-50'
    case 'running': return 'text-yellow-600 bg-yellow-50'
    case 'failed': return 'text-red-600 bg-red-50'
    default: return 'text-gray-500 bg-gray-50'
  }
}
</script>

<template>
  <div class="flex h-full">
    <!-- 左侧任务列表 -->
    <div class="w-80 border-r border-gray-200 bg-white flex flex-col shrink-0">
      <div class="p-4 border-b border-gray-200">
        <div class="flex items-center justify-between mb-3">
          <h2 class="font-semibold text-sm text-gray-800">OpenClaw Tasks</h2>
          <div :class="['w-2 h-2 rounded-full', healthy === true ? 'bg-green-500' : healthy === false ? 'bg-red-500' : 'bg-gray-400']"></div>
        </div>
        <textarea v-model="prompt" rows="3" placeholder="输入 Agent 任务指令..."
          class="w-full border border-gray-300 rounded-lg p-2 text-sm resize-none focus:outline-none focus:ring-2 focus:ring-indigo-500 mb-2"></textarea>
        <button @click="createTask" :disabled="!prompt.trim() || isSubmitting"
          class="w-full px-3 py-2 bg-indigo-500 text-white text-sm rounded-lg hover:bg-indigo-600 disabled:opacity-50">
          {{ isSubmitting ? '提交中...' : '发送任务' }}
        </button>
      </div>

      <div class="flex-1 overflow-y-auto p-2 space-y-1">
        <div v-for="t in tasks" :key="t.id"
          @click="selectTask(t.id)"
          :class="['p-3 rounded-lg cursor-pointer text-sm',
            selectedTask?.id === t.id ? 'bg-indigo-50 border border-indigo-200' : 'hover:bg-gray-50 border border-transparent']"
        >
          <div class="truncate font-medium text-gray-800">{{ t.prompt }}</div>
          <div class="flex items-center gap-2 mt-1">
            <span :class="['text-xs px-1.5 py-0.5 rounded', statusColor(t.status)]">{{ t.status }}</span>
            <span v-if="t.created_at" class="text-xs text-gray-400">{{ t.created_at }}</span>
          </div>
        </div>
        <div v-if="tasks.length === 0" class="text-center text-gray-400 text-xs py-8">
          {{ healthy === false ? 'OpenClaw 未连接，请在 Settings 中配置 endpoint' : '暂无任务' }}
        </div>
      </div>
    </div>

    <!-- 右侧详情 -->
    <div class="flex-1 overflow-y-auto">
      <div v-if="!selectedTask" class="flex items-center justify-center h-full text-gray-400">
        <div class="text-center">
          <span class="text-5xl block mb-3">🦞</span>
          <p>选择一个任务查看详情</p>
        </div>
      </div>

      <div v-else class="p-6 max-w-3xl mx-auto space-y-4">
        <div>
          <h2 class="text-lg font-bold text-gray-900">任务详情</h2>
          <span :class="['text-xs px-2 py-0.5 rounded ml-2', statusColor(selectedTask.status)]">{{ selectedTask.status }}</span>
        </div>

        <div class="bg-white rounded-xl border border-gray-200 p-4">
          <h3 class="text-sm font-semibold text-gray-700 mb-2">指令</h3>
          <p class="text-sm text-gray-600 whitespace-pre-wrap">{{ selectedTask.prompt }}</p>
        </div>

        <div v-if="selectedTask.error" class="bg-red-50 rounded-xl border border-red-200 p-4">
          <h3 class="text-sm font-semibold text-red-700 mb-1">错误</h3>
          <p class="text-sm text-red-600">{{ selectedTask.error }}</p>
        </div>

        <div v-if="selectedTask.logs?.length" class="bg-white rounded-xl border border-gray-200 p-4">
          <h3 class="text-sm font-semibold text-gray-700 mb-2">执行日志</h3>
          <div class="bg-gray-900 text-gray-100 rounded-lg p-3 font-mono text-xs max-h-60 overflow-y-auto">
            <div v-for="(line, i) in selectedTask.logs" :key="i">{{ line }}</div>
          </div>
        </div>

        <div v-if="selectedTask.result" class="bg-white rounded-xl border border-gray-200 p-4">
          <h3 class="text-sm font-semibold text-gray-700 mb-2">结果</h3>
          <pre class="bg-gray-50 rounded-lg p-3 text-xs overflow-x-auto max-h-60 overflow-y-auto">{{ JSON.stringify(selectedTask.result, null, 2) }}</pre>
        </div>
      </div>
    </div>
  </div>
</template>
