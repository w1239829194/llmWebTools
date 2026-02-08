<script setup lang="ts">
import { ref, onMounted, onUnmounted, computed } from 'vue'
import { api } from '@/api/request'
import { useWSStore } from '@/stores/websocket'

// --- 进程状态 ---
const processStatus = ref<string>('unknown')
const processPid = ref<number>(0)
const processUptime = ref<string>('')
const processError = ref<string>('')
const processLoading = ref(false)
const showLogs = ref(false)
const processLogs = ref<string[]>([])

// --- ComfyUI 状态 ---
const comfyHealthy = ref(false)
const workflows = ref<WorkflowMeta[]>([])
const selectedWorkflowId = ref<string>('')
const workflowJson = ref<string>('')
const isRunning = ref(false)
const promptId = ref<string>('')
const progressNode = ref<string>('')
const progressValue = ref(0)
const progressMax = ref(0)
const generatedImages = ref<string[]>([])

interface WorkflowMeta {
  id: string
  name: string
  description?: string
}

// --- WebSocket (全局单例) ---
const wsStore = useWSStore()

let unsubProcess: (() => void) | null = null
let unsubProgress: (() => void) | null = null

onMounted(async () => {
  unsubProcess = wsStore.subscribe('process_status', (data: unknown) => {
    const d = data as { name: string; status: string; error?: string; pid?: number }
    if (d.name === 'comfyui') {
      processStatus.value = d.status
      processError.value = d.error || ''
      if (d.pid) processPid.value = d.pid
    }
  })

  unsubProgress = wsStore.subscribe('comfyui_progress', (data: unknown) => {
    const d = data as { type: string; data: Record<string, unknown> }
    handleComfyEvent(d.type, d.data)
  })

  await loadProcessStatus()
  await checkHealth()
  if (comfyHealthy.value) {
    await loadWorkflows()
  }
})

onUnmounted(() => {
  unsubProcess?.()
  unsubProgress?.()
})

async function loadProcessStatus() {
  try {
    const res = await api.get('/api/processes/comfyui/status')
    const data = res.data.data
    processStatus.value = data.status
    processPid.value = data.pid || 0
    processUptime.value = data.uptime || ''
    processError.value = data.error || ''
  } catch {
    processStatus.value = 'unknown'
  }
}

async function checkHealth() {
  try {
    const res = await api.get('/api/comfyui/health')
    comfyHealthy.value = res.data.data?.healthy === true
  } catch {
    comfyHealthy.value = false
  }
}

async function loadWorkflows() {
  try {
    const res = await api.get('/api/comfyui/workflows')
    workflows.value = res.data.data || []
  } catch {
    // ignore
  }
}

async function startProcess() {
  processLoading.value = true
  try {
    await api.post('/api/processes/comfyui/start')
  } finally {
    processLoading.value = false
  }
}

async function stopProcess() {
  processLoading.value = true
  try {
    await api.post('/api/processes/comfyui/stop')
  } finally {
    processLoading.value = false
  }
}

async function restartProcess() {
  processLoading.value = true
  try {
    await api.post('/api/processes/comfyui/restart')
  } finally {
    processLoading.value = false
  }
}

async function loadLogs() {
  try {
    const res = await api.get('/api/processes/comfyui/logs?lines=200')
    processLogs.value = res.data.data?.lines || []
    showLogs.value = true
  } catch {
    // ignore
  }
}

async function runWorkflow() {
  let wfData: unknown
  try {
    wfData = JSON.parse(workflowJson.value)
  } catch {
    alert('工作流 JSON 格式错误')
    return
  }

  isRunning.value = true
  progressValue.value = 0
  progressMax.value = 0
  progressNode.value = ''
  generatedImages.value = []

  try {
    const res = await api.post('/api/comfyui/run', { workflow: wfData })
    promptId.value = res.data.data?.prompt_id || ''
  } catch (err) {
    isRunning.value = false
    alert('提交失败: ' + (err as Error).message)
  }
}

function handleComfyEvent(type: string, data: Record<string, unknown>) {
  switch (type) {
    case 'progress': {
      const d = data as { value?: number; max?: number; node?: string }
      progressValue.value = d.value || 0
      progressMax.value = d.max || 0
      if (d.node) progressNode.value = String(d.node)
      break
    }
    case 'executed': {
      // 提取输出图片
      const output = data?.output as Record<string, unknown> | undefined
      if (output?.images) {
        const imgs = output.images as { filename: string; subfolder?: string; type?: string }[]
        for (const img of imgs) {
          const url = `/api/comfyui/image/${img.filename}?subfolder=${img.subfolder || ''}&type=${img.type || 'output'}`
          generatedImages.value.push(url)
        }
      }
      break
    }
    case 'execution_error':
    case 'execution_interrupted':
      isRunning.value = false
      break
    case 'execution_start':
      generatedImages.value = []
      break
  }

  // 所有节点执行完毕
  if (type === 'executed' && !data?.node) {
    isRunning.value = false
  }
}

async function selectWorkflow(id: string) {
  selectedWorkflowId.value = id
  try {
    const res = await api.get(`/api/comfyui/workflows/${id}`)
    const wf = res.data.data
    workflowJson.value = JSON.stringify(wf?.workflow || {}, null, 2)
  } catch {
    // ignore
  }
}

const statusColor = computed(() => {
  switch (processStatus.value) {
    case 'running': return 'bg-green-500'
    case 'starting': return 'bg-yellow-500'
    case 'error': return 'bg-orange-500'
    case 'stopped': return 'bg-red-500'
    default: return 'bg-gray-400'
  }
})

const statusText = computed(() => {
  switch (processStatus.value) {
    case 'running': return '运行中'
    case 'starting': return '启动中'
    case 'stopping': return '停止中'
    case 'error': return '错误'
    case 'stopped': return '已停止'
    default: return '未知'
  }
})

const isProcessRunning = computed(() => processStatus.value === 'running')
const progressPercent = computed(() => progressMax.value > 0 ? Math.round((progressValue.value / progressMax.value) * 100) : 0)
</script>

<template>
  <div class="flex flex-col h-full">
    <!-- 顶部进程控制栏 -->
    <div class="h-14 border-b border-gray-200 bg-white flex items-center px-4 gap-4 shrink-0">
      <!-- 状态 -->
      <div class="flex items-center gap-2">
        <div :class="['w-2.5 h-2.5 rounded-full', statusColor]"></div>
        <span class="text-sm font-medium text-gray-700">ComfyUI</span>
        <span class="text-xs text-gray-500">{{ statusText }}</span>
        <span v-if="processPid && isProcessRunning" class="text-xs text-gray-400">PID: {{ processPid }}</span>
        <span v-if="processUptime && isProcessRunning" class="text-xs text-gray-400">{{ processUptime }}</span>
      </div>

      <div class="flex-1"></div>

      <!-- 控制按钮 -->
      <div class="flex items-center gap-2">
        <button
          v-if="!isProcessRunning"
          @click="startProcess"
          :disabled="processLoading"
          class="px-3 py-1.5 text-xs bg-green-500 text-white rounded-lg hover:bg-green-600 disabled:opacity-50"
        >启动</button>
        <button
          v-if="isProcessRunning"
          @click="stopProcess"
          :disabled="processLoading"
          class="px-3 py-1.5 text-xs bg-red-500 text-white rounded-lg hover:bg-red-600 disabled:opacity-50"
        >停止</button>
        <button
          v-if="isProcessRunning"
          @click="restartProcess"
          :disabled="processLoading"
          class="px-3 py-1.5 text-xs bg-yellow-500 text-white rounded-lg hover:bg-yellow-600 disabled:opacity-50"
        >重启</button>
        <button
          @click="loadLogs"
          class="px-3 py-1.5 text-xs bg-gray-100 text-gray-700 rounded-lg hover:bg-gray-200"
        >日志</button>
      </div>
    </div>

    <!-- 主内容 -->
    <div class="flex-1 overflow-y-auto p-6">
      <!-- 未运行提示 -->
      <div v-if="!comfyHealthy && !isProcessRunning" class="flex flex-col items-center justify-center h-full text-gray-400">
        <span class="text-6xl mb-4">🎨</span>
        <h2 class="text-xl font-semibold text-gray-600 mb-2">ComfyUI 未运行</h2>
        <p class="text-sm mb-6">请先启动 ComfyUI 进程，或在 Settings 中配置 endpoint</p>
        <button
          @click="startProcess"
          :disabled="processLoading"
          class="px-6 py-3 bg-indigo-500 text-white rounded-xl hover:bg-indigo-600 disabled:opacity-50 font-medium"
        >启动 ComfyUI</button>
      </div>

      <!-- 工作区 -->
      <div v-else class="max-w-5xl mx-auto space-y-6">
        <!-- 工作流选择 -->
        <div class="bg-white rounded-xl border border-gray-200 p-5">
          <h3 class="font-semibold text-gray-800 mb-3">工作流</h3>
          <div class="flex gap-3 mb-4 flex-wrap">
            <button
              v-for="wf in workflows"
              :key="wf.id"
              @click="selectWorkflow(wf.id)"
              :class="[
                'px-3 py-1.5 text-sm rounded-lg border transition-colors',
                selectedWorkflowId === wf.id
                  ? 'border-indigo-500 bg-indigo-50 text-indigo-700'
                  : 'border-gray-200 hover:bg-gray-50'
              ]"
            >{{ wf.name }}</button>
            <span v-if="workflows.length === 0" class="text-sm text-gray-400">暂无工作流模板，请通过 API 添加</span>
          </div>

          <!-- JSON 编辑器 -->
          <textarea
            v-model="workflowJson"
            placeholder="在此粘贴 ComfyUI 工作流 JSON..."
            rows="10"
            class="w-full border border-gray-300 rounded-lg p-3 text-xs font-mono focus:outline-none focus:ring-2 focus:ring-indigo-500 resize-y"
          ></textarea>

          <div class="mt-3 flex items-center gap-3">
            <button
              @click="runWorkflow"
              :disabled="!workflowJson.trim() || isRunning"
              class="px-5 py-2 bg-indigo-500 text-white rounded-lg hover:bg-indigo-600 disabled:opacity-50 font-medium text-sm"
            >
              {{ isRunning ? '执行中...' : '运行' }}
            </button>
            <span v-if="promptId" class="text-xs text-gray-400">Prompt ID: {{ promptId }}</span>
          </div>
        </div>

        <!-- 进度条 -->
        <div v-if="isRunning || progressPercent > 0" class="bg-white rounded-xl border border-gray-200 p-5">
          <h3 class="font-semibold text-gray-800 mb-3">执行进度</h3>
          <div class="w-full bg-gray-200 rounded-full h-3 mb-2">
            <div
              class="bg-indigo-500 h-3 rounded-full transition-all duration-300"
              :style="{ width: progressPercent + '%' }"
            ></div>
          </div>
          <div class="flex justify-between text-xs text-gray-500">
            <span>{{ progressNode ? `节点: ${progressNode}` : '' }}</span>
            <span>{{ progressValue }} / {{ progressMax }} ({{ progressPercent }}%)</span>
          </div>
        </div>

        <!-- 图片画廊 -->
        <div v-if="generatedImages.length > 0" class="bg-white rounded-xl border border-gray-200 p-5">
          <h3 class="font-semibold text-gray-800 mb-3">生成结果</h3>
          <div class="grid grid-cols-2 md:grid-cols-3 gap-4">
            <div
              v-for="(img, idx) in generatedImages"
              :key="idx"
              class="rounded-lg overflow-hidden border border-gray-200 bg-gray-50"
            >
              <img :src="img" alt="Generated" class="w-full h-auto" loading="lazy" />
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- 日志抽屉 -->
    <div v-if="showLogs" class="fixed inset-0 z-50 flex">
      <div class="absolute inset-0 bg-black/30" @click="showLogs = false"></div>
      <div class="absolute right-0 top-0 bottom-0 w-[600px] bg-white shadow-xl flex flex-col">
        <div class="h-12 border-b flex items-center justify-between px-4">
          <span class="font-semibold text-sm">ComfyUI 日志</span>
          <button @click="showLogs = false" class="text-gray-400 hover:text-gray-600">✕</button>
        </div>
        <div class="flex-1 overflow-y-auto p-4 bg-gray-900 text-gray-100 font-mono text-xs leading-relaxed">
          <div v-for="(line, idx) in processLogs" :key="idx" class="whitespace-pre-wrap">{{ line }}</div>
          <div v-if="processLogs.length === 0" class="text-gray-500">暂无日志</div>
        </div>
      </div>
    </div>
  </div>
</template>
