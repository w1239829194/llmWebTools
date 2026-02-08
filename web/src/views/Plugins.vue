<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { api } from '@/api/request'

interface PluginPage { title: string; icon: string; entry: string }
interface PluginWidget { title: string; entry: string; width: string; height: number }
interface PluginInfo {
  name: string
  version: string
  description: string
  author: string
  permissions: string[]
  enabled: boolean
  status: string
  error?: string
  events?: string[]
  routes?: string[]
  schedules?: number
  dir: string
  ui?: { pages?: PluginPage[]; widgets?: PluginWidget[] }
}

const plugins = ref<PluginInfo[]>([])
const selectedName = ref<string>('')
const selectedLogs = ref<string[]>([])
const showLogs = ref(false)

onMounted(loadPlugins)

async function loadPlugins() {
  try {
    const res = await api.get('/api/plugins')
    plugins.value = res.data.data || []
  } catch { /* ignore */ }
}

async function togglePlugin(p: PluginInfo) {
  try {
    if (p.enabled && p.status !== 'disabled') {
      await api.post(`/api/plugins/${p.name}/disable`)
    } else {
      await api.post(`/api/plugins/${p.name}/enable`)
    }
    await loadPlugins()
  } catch { /* ignore */ }
}

async function reloadPlugin(name: string) {
  try {
    await api.post(`/api/plugins/${name}/reload`)
    await loadPlugins()
  } catch { /* ignore */ }
}

async function viewLogs(name: string) {
  selectedName.value = name
  try {
    const res = await api.get(`/api/plugins/${name}/logs`)
    selectedLogs.value = res.data.data || []
    showLogs.value = true
  } catch {
    selectedLogs.value = []
    showLogs.value = true
  }
}

function statusColor(p: PluginInfo) {
  if (!p.enabled || p.status === 'disabled') return 'bg-gray-400'
  if (p.status === 'loaded') return 'bg-green-500'
  if (p.status === 'error') return 'bg-red-500'
  return 'bg-yellow-500'
}

function statusText(p: PluginInfo) {
  if (!p.enabled || p.status === 'disabled') return '已禁用'
  if (p.status === 'loaded') return '运行中'
  if (p.status === 'error') return '错误'
  return p.status
}
</script>

<template>
  <div class="p-6 max-w-5xl mx-auto">
    <div class="mb-6">
      <h1 class="text-2xl font-bold text-gray-900">Plugins</h1>
      <p class="text-gray-500 mt-1">JavaScript 插件管理</p>
    </div>

    <!-- 插件卡片列表 -->
    <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
      <div v-for="p in plugins" :key="p.name"
        class="bg-white rounded-xl border border-gray-200 p-5 hover:shadow-md transition-shadow"
      >
        <!-- 头部 -->
        <div class="flex items-start justify-between mb-3">
          <div class="flex items-center gap-2">
            <div :class="['w-2.5 h-2.5 rounded-full', statusColor(p)]"></div>
            <h3 class="font-semibold text-gray-900">{{ p.name }}</h3>
            <span class="text-xs text-gray-400">v{{ p.version }}</span>
          </div>
          <!-- 开关 -->
          <button @click="togglePlugin(p)"
            :class="['relative w-10 h-5 rounded-full transition-colors',
              p.enabled && p.status !== 'disabled' ? 'bg-indigo-500' : 'bg-gray-300']"
          >
            <span :class="['absolute top-0.5 w-4 h-4 bg-white rounded-full shadow transition-transform',
              p.enabled && p.status !== 'disabled' ? 'translate-x-5' : 'translate-x-0.5']"></span>
          </button>
        </div>

        <p class="text-sm text-gray-500 mb-3">{{ p.description }}</p>

        <!-- 错误信息 -->
        <div v-if="p.error" class="text-xs text-red-500 bg-red-50 rounded p-2 mb-3">{{ p.error }}</div>

        <!-- 详情 -->
        <div class="text-xs text-gray-400 space-y-1">
          <div v-if="p.permissions?.length">
            <span class="text-gray-500">权限:</span>
            <span v-for="perm in p.permissions" :key="perm" class="ml-1 bg-gray-100 px-1.5 py-0.5 rounded">{{ perm }}</span>
          </div>
          <div v-if="p.events?.length">事件: {{ p.events.join(', ') }}</div>
          <div v-if="p.routes?.length">路由: {{ p.routes.join(', ') }}</div>
          <div v-if="p.schedules">定时任务: {{ p.schedules }} 个</div>
          <div>状态: {{ statusText(p) }}</div>
        </div>

        <!-- 操作按钮 -->
        <div class="mt-3 flex gap-2">
          <button @click="reloadPlugin(p.name)"
            class="px-3 py-1 text-xs bg-gray-100 text-gray-700 rounded hover:bg-gray-200">重载</button>
          <button @click="viewLogs(p.name)"
            class="px-3 py-1 text-xs bg-gray-100 text-gray-700 rounded hover:bg-gray-200">日志</button>
        </div>
      </div>
    </div>

    <div v-if="plugins.length === 0"
      class="text-center text-gray-400 py-16">
      <span class="text-5xl block mb-3">🧩</span>
      <p>暂无插件</p>
      <p class="text-sm mt-1">在 plugins/ 目录下创建含 plugin.json 和 index.js 的文件夹</p>
    </div>

    <!-- 日志抽屉 -->
    <div v-if="showLogs" class="fixed inset-0 z-50 flex">
      <div class="absolute inset-0 bg-black/30" @click="showLogs = false"></div>
      <div class="absolute right-0 top-0 bottom-0 w-[600px] bg-white shadow-xl flex flex-col">
        <div class="h-12 border-b flex items-center justify-between px-4">
          <span class="font-semibold text-sm">{{ selectedName }} 日志</span>
          <button @click="showLogs = false" class="text-gray-400 hover:text-gray-600">✕</button>
        </div>
        <div class="flex-1 overflow-y-auto p-4 bg-gray-900 text-gray-100 font-mono text-xs leading-relaxed">
          <div v-for="(line, idx) in selectedLogs" :key="idx" class="whitespace-pre-wrap">{{ line }}</div>
          <div v-if="selectedLogs.length === 0" class="text-gray-500">暂无日志</div>
        </div>
      </div>
    </div>
  </div>
</template>
