<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'
import { api } from '@/api/request'
import { useWSStore } from '@/stores/websocket'

const version = ref('')
const serverStatus = ref('')

// 进程状态
interface ProcessInfo {
  name: string
  status: string
  pid?: number
  uptime?: string
  enabled: boolean
  error?: string
}
const processes = ref<ProcessInfo[]>([])

// 插件 widgets
interface PluginWidget {
  pluginName: string
  title: string
  entry: string
  width: string
  height: number
}
const widgets = ref<PluginWidget[]>([])

// WebSocket (全局单例)
const wsStore = useWSStore()
let unsubProcess: (() => void) | null = null

onMounted(async () => {
  unsubProcess = wsStore.subscribe('process_status', (data: unknown) => {
    const d = data as { name: string; status: string; pid?: number; error?: string }
    const proc = processes.value.find(p => p.name === d.name)
    if (proc) {
      proc.status = d.status
      if (d.pid) proc.pid = d.pid
      proc.error = d.error || ''
    }
  })

  await Promise.all([loadVersion(), loadProcesses(), loadPluginWidgets()])
})

onUnmounted(() => { unsubProcess?.() })

async function loadVersion() {
  try {
    const res = await api.get('/api/version')
    version.value = res.data.data?.version || 'unknown'
    serverStatus.value = 'connected'
  } catch {
    serverStatus.value = 'disconnected'
  }
}

async function loadProcesses() {
  try {
    const res = await api.get('/api/processes')
    processes.value = res.data.data || []
  } catch { /* ignore */ }
}

async function loadPluginWidgets() {
  try {
    const res = await api.get('/api/plugins')
    const plugins = res.data.data || []
    const w: PluginWidget[] = []
    for (const p of plugins) {
      if (p.enabled && p.status === 'loaded' && p.ui?.widgets) {
        for (const widget of p.ui.widgets) {
          w.push({
            pluginName: p.name,
            title: widget.title,
            entry: `/api/ext/${p.name}/ui/${widget.entry.replace('ui/', '')}`,
            width: widget.width || 'half',
            height: widget.height || 200,
          })
        }
      }
    }
    widgets.value = w
  } catch { /* ignore */ }
}

async function startProcess(name: string) {
  try { await api.post(`/api/processes/${name}/start`) } catch { /* ignore */ }
}
async function stopProcess(name: string) {
  try { await api.post(`/api/processes/${name}/stop`) } catch { /* ignore */ }
}
async function startAll() {
  for (const p of processes.value) {
    if (p.enabled && p.status === 'stopped') await startProcess(p.name)
  }
}
async function stopAll() {
  for (const p of processes.value) {
    if (p.status === 'running') await stopProcess(p.name)
  }
}

function statusColor(status: string) {
  switch (status) {
    case 'running': return 'bg-green-500'
    case 'starting': return 'bg-yellow-500'
    case 'error': return 'bg-red-500'
    default: return 'bg-gray-400'
  }
}

interface FeatureCard { icon: string; title: string; description: string; path: string }
const featureCards: FeatureCard[] = [
  { icon: '💬', title: 'Chat', description: 'LLM 对话', path: '/chat' },
  { icon: '🎨', title: 'ComfyUI', description: '图像生成', path: '/comfyui' },
  { icon: '🔌', title: 'MCP', description: 'MCP 工具', path: '/mcp' },
  { icon: '⚡', title: 'Skills', description: '技能编排', path: '/skills' },
  { icon: '🧩', title: 'Plugins', description: '插件管理', path: '/plugins' },
  { icon: '🦞', title: 'OpenClaw', description: 'Agent 任务', path: '/openclaw' },
]
</script>

<template>
  <div class="p-6 overflow-y-auto">
    <!-- 欢迎卡片 -->
    <div class="bg-gradient-to-br from-indigo-500 to-purple-600 rounded-2xl p-6 text-white mb-6">
      <h2 class="text-2xl font-bold mb-1">LLM Web Tools</h2>
      <p class="text-indigo-100 mb-3">跨平台 AI 工具平台</p>
      <div class="flex items-center gap-4 text-sm">
        <div class="flex items-center gap-1.5">
          <div :class="['w-2 h-2 rounded-full', serverStatus === 'connected' ? 'bg-green-400' : 'bg-red-400']"></div>
          <span>{{ serverStatus === 'connected' ? '服务运行中' : '连接失败' }}</span>
        </div>
        <div v-if="version" class="bg-white/20 px-2 py-0.5 rounded">v{{ version }}</div>
      </div>
    </div>

    <!-- 进程控制面板 -->
    <div v-if="processes.length > 0" class="mb-6">
      <div class="flex items-center justify-between mb-3">
        <h3 class="font-semibold text-gray-800">进程管理</h3>
        <div class="flex gap-2">
          <button @click="startAll" class="text-xs px-3 py-1 bg-green-100 text-green-700 rounded hover:bg-green-200">全部启动</button>
          <button @click="stopAll" class="text-xs px-3 py-1 bg-red-100 text-red-700 rounded hover:bg-red-200">全部停止</button>
        </div>
      </div>
      <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
        <div v-for="p in processes" :key="p.name"
          class="bg-white rounded-xl border border-gray-200 p-4 flex items-center gap-3"
        >
          <div :class="['w-3 h-3 rounded-full shrink-0', statusColor(p.status)]"></div>
          <div class="flex-1 min-w-0">
            <div class="font-medium text-sm text-gray-800">{{ p.name }}</div>
            <div class="text-xs text-gray-400">
              {{ p.status }}
              <span v-if="p.pid && p.status === 'running'"> · PID {{ p.pid }}</span>
              <span v-if="p.uptime && p.status === 'running'"> · {{ p.uptime }}</span>
            </div>
            <div v-if="p.error" class="text-xs text-red-500 mt-0.5">{{ p.error }}</div>
          </div>
          <div class="flex gap-1 shrink-0">
            <button v-if="p.status !== 'running'" @click="startProcess(p.name)"
              class="px-2 py-1 text-xs bg-green-500 text-white rounded hover:bg-green-600">启动</button>
            <button v-if="p.status === 'running'" @click="stopProcess(p.name)"
              class="px-2 py-1 text-xs bg-red-500 text-white rounded hover:bg-red-600">停止</button>
          </div>
        </div>
      </div>
    </div>

    <!-- 快捷导航 -->
    <div class="mb-6">
      <h3 class="font-semibold text-gray-800 mb-3">快捷导航</h3>
      <div class="grid grid-cols-2 md:grid-cols-3 lg:grid-cols-6 gap-3">
        <router-link v-for="card in featureCards" :key="card.title" :to="card.path"
          class="bg-white rounded-xl border border-gray-200 p-4 text-center hover:shadow-md transition-shadow"
        >
          <span class="text-2xl block mb-1">{{ card.icon }}</span>
          <div class="font-medium text-sm text-gray-800">{{ card.title }}</div>
          <div class="text-xs text-gray-400">{{ card.description }}</div>
        </router-link>
      </div>
    </div>

    <!-- 插件小部件区域 -->
    <div v-if="widgets.length > 0" class="mb-6">
      <h3 class="font-semibold text-gray-800 mb-3">插件</h3>
      <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
        <div v-for="(w, idx) in widgets" :key="idx"
          :class="['bg-white rounded-xl border border-gray-200 overflow-hidden', w.width === 'full' ? 'md:col-span-2' : '']"
        >
          <div class="px-3 py-2 border-b border-gray-100 text-xs font-medium text-gray-600">
            🧩 {{ w.title }}
          </div>
          <iframe :src="w.entry" :style="{ height: w.height + 'px' }" class="w-full border-0" sandbox="allow-scripts"></iframe>
        </div>
      </div>
    </div>
  </div>
</template>
