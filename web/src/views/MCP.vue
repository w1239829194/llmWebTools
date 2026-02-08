<script setup lang="ts">
import { ref, onMounted, computed } from 'vue'
import { api } from '@/api/request'

// --- 类型 ---
interface MCPServer {
  id: string
  name: string
  transport: string
  status: string
  error?: string
}
interface MCPTool {
  name: string
  description?: string
  inputSchema?: Record<string, unknown>
}
interface MCPResource {
  uri: string
  name?: string
  description?: string
  mimeType?: string
}
interface MCPPrompt {
  name: string
  description?: string
  arguments?: { name: string; description?: string; required?: boolean }[]
}

// --- 状态 ---
const servers = ref<MCPServer[]>([])
const selectedServerId = ref<string>('')
const activeTab = ref<'tools' | 'resources' | 'prompts'>('tools')

const tools = ref<MCPTool[]>([])
const resources = ref<MCPResource[]>([])
const prompts = ref<MCPPrompt[]>([])

// Tool 调用
const selectedTool = ref<MCPTool | null>(null)
const toolArgs = ref<string>('{}')
const toolResult = ref<string>('')
const toolLoading = ref(false)

// Resource 读取
const resourceResult = ref<string>('')

// Prompt 获取
const selectedPrompt = ref<MCPPrompt | null>(null)
const promptArgs = ref<Record<string, string>>({})
const promptResult = ref<string>('')

// 添加 Server
const showAddForm = ref(false)
const newServer = ref({
  id: '',
  name: '',
  transport: 'stdio',
  command: '',
  args: '',
  url: '',
  auto_start: true,
})

const selectedServer = computed(() => servers.value.find(s => s.id === selectedServerId.value))

onMounted(loadServers)

async function loadServers() {
  try {
    const res = await api.get('/api/mcp/servers')
    servers.value = res.data.data || []
  } catch { /* ignore */ }
}

async function selectServer(id: string) {
  selectedServerId.value = id
  tools.value = []
  resources.value = []
  prompts.value = []
  selectedTool.value = null
  toolResult.value = ''
  resourceResult.value = ''
  promptResult.value = ''

  if (activeTab.value === 'tools') await loadTools()
  else if (activeTab.value === 'resources') await loadResources()
  else if (activeTab.value === 'prompts') await loadPrompts()
}

async function switchTab(tab: 'tools' | 'resources' | 'prompts') {
  activeTab.value = tab
  if (!selectedServerId.value) return
  if (tab === 'tools') await loadTools()
  else if (tab === 'resources') await loadResources()
  else if (tab === 'prompts') await loadPrompts()
}

function enc(s: string) { return encodeURIComponent(s) }

async function loadTools() {
  try {
    const res = await api.get(`/api/mcp/servers/${enc(selectedServerId.value)}/tools`)
    tools.value = res.data.data || []
  } catch { tools.value = [] }
}

async function loadResources() {
  try {
    const res = await api.get(`/api/mcp/servers/${enc(selectedServerId.value)}/resources`)
    resources.value = res.data.data || []
  } catch { resources.value = [] }
}

async function loadPrompts() {
  try {
    const res = await api.get(`/api/mcp/servers/${enc(selectedServerId.value)}/prompts`)
    prompts.value = res.data.data || []
  } catch { prompts.value = [] }
}

function openTool(tool: MCPTool) {
  selectedTool.value = tool
  toolArgs.value = JSON.stringify({}, null, 2)
  toolResult.value = ''
}

async function callTool() {
  if (!selectedTool.value || !selectedServerId.value) return
  toolLoading.value = true
  toolResult.value = ''
  try {
    let args = {}
    try { args = JSON.parse(toolArgs.value) } catch { /* empty */ }
    const res = await api.post(
      `/api/mcp/servers/${enc(selectedServerId.value)}/tools/${enc(selectedTool.value.name)}/call`,
      args
    )
    toolResult.value = JSON.stringify(res.data.data, null, 2)
  } catch (err) {
    toolResult.value = 'Error: ' + (err as Error).message
  } finally {
    toolLoading.value = false
  }
}

async function readResource(uri: string) {
  resourceResult.value = ''
  try {
    const res = await api.post(`/api/mcp/servers/${selectedServerId.value}/resources/read`, { uri })
    resourceResult.value = JSON.stringify(res.data.data, null, 2)
  } catch (err) {
    resourceResult.value = 'Error: ' + (err as Error).message
  }
}

function openPrompt(prompt: MCPPrompt) {
  selectedPrompt.value = prompt
  promptArgs.value = {}
  if (prompt.arguments) {
    for (const arg of prompt.arguments) {
      promptArgs.value[arg.name] = ''
    }
  }
  promptResult.value = ''
}

async function getPrompt() {
  if (!selectedPrompt.value || !selectedServerId.value) return
  try {
    const res = await api.post(
      `/api/mcp/servers/${selectedServerId.value}/prompts/${selectedPrompt.value.name}/get`,
      promptArgs.value
    )
    promptResult.value = JSON.stringify(res.data.data, null, 2)
  } catch (err) {
    promptResult.value = 'Error: ' + (err as Error).message
  }
}

async function addServer() {
  const payload: Record<string, unknown> = {
    id: newServer.value.id,
    name: newServer.value.name,
    transport: newServer.value.transport,
    auto_start: newServer.value.auto_start,
  }
  if (newServer.value.transport === 'stdio') {
    payload.command = newServer.value.command
    payload.args = newServer.value.args.split(' ').filter(Boolean)
  } else {
    payload.url = newServer.value.url
  }

  try {
    await api.post('/api/mcp/servers', payload)
    showAddForm.value = false
    newServer.value = { id: '', name: '', transport: 'stdio', command: '', args: '', url: '', auto_start: true }
    await loadServers()
  } catch (err) {
    alert('添加失败: ' + (err as Error).message)
  }
}

async function removeServer(id: string) {
  if (!confirm('确定删除此 MCP Server?')) return
  try {
    await api.delete(`/api/mcp/servers/${id}`)
    if (selectedServerId.value === id) selectedServerId.value = ''
    await loadServers()
  } catch { /* ignore */ }
}

async function reconnectServer(id: string) {
  try {
    await api.post(`/api/mcp/servers/${id}/reconnect`)
    setTimeout(loadServers, 2000)
  } catch { /* ignore */ }
}

function statusColor(status: string) {
  switch (status) {
    case 'connected': return 'bg-green-500'
    case 'connecting': return 'bg-yellow-500'
    case 'error': return 'bg-red-500'
    default: return 'bg-gray-400'
  }
}
</script>

<template>
  <div class="flex h-full">
    <!-- 左侧 Server 列表 -->
    <div class="w-72 border-r border-gray-200 bg-white flex flex-col shrink-0">
      <div class="p-3 border-b border-gray-200 flex items-center justify-between">
        <span class="font-semibold text-sm text-gray-800">MCP Servers</span>
        <button @click="showAddForm = true" class="text-xs bg-indigo-500 text-white px-2 py-1 rounded hover:bg-indigo-600">+ 添加</button>
      </div>

      <div class="flex-1 overflow-y-auto p-2 space-y-1">
        <div
          v-for="s in servers" :key="s.id"
          @click="selectServer(s.id)"
          :class="['group flex items-center gap-2 px-3 py-2 rounded-lg cursor-pointer text-sm',
            selectedServerId === s.id ? 'bg-indigo-50 text-indigo-700' : 'hover:bg-gray-50']"
        >
          <div :class="['w-2 h-2 rounded-full shrink-0', statusColor(s.status)]"></div>
          <div class="flex-1 min-w-0">
            <div class="truncate font-medium">{{ s.name || s.id }}</div>
            <div class="text-xs text-gray-400">{{ s.transport }} · {{ s.status }}</div>
          </div>
          <div class="hidden group-hover:flex gap-1 shrink-0">
            <button @click.stop="reconnectServer(s.id)" class="text-xs text-gray-400 hover:text-indigo-500" title="重连">🔄</button>
            <button @click.stop="removeServer(s.id)" class="text-xs text-gray-400 hover:text-red-500" title="删除">🗑️</button>
          </div>
        </div>
        <div v-if="servers.length === 0" class="text-center text-gray-400 text-xs py-8">暂无 MCP Server</div>
      </div>
    </div>

    <!-- 右侧内容 -->
    <div class="flex-1 flex flex-col overflow-hidden">
      <!-- 未选择 -->
      <div v-if="!selectedServerId" class="flex items-center justify-center h-full text-gray-400">
        <div class="text-center">
          <span class="text-5xl block mb-3">🔌</span>
          <p>选择一个 MCP Server 查看其 Tools / Resources / Prompts</p>
        </div>
      </div>

      <template v-else>
        <!-- Tab 栏 -->
        <div class="h-12 border-b border-gray-200 bg-white flex items-center px-4 gap-1 shrink-0">
          <button v-for="tab in (['tools','resources','prompts'] as const)" :key="tab"
            @click="switchTab(tab)"
            :class="['px-4 py-2 text-sm rounded-t-lg', activeTab === tab ? 'bg-indigo-50 text-indigo-700 font-medium border-b-2 border-indigo-500' : 'text-gray-500 hover:text-gray-700']"
          >{{ tab === 'tools' ? 'Tools' : tab === 'resources' ? 'Resources' : 'Prompts' }}</button>
          <div class="flex-1"></div>
          <span v-if="selectedServer?.error" class="text-xs text-red-500">{{ selectedServer.error }}</span>
        </div>

        <!-- Tools -->
        <div v-if="activeTab === 'tools'" class="flex-1 overflow-y-auto p-4">
          <div class="grid grid-cols-1 lg:grid-cols-2 gap-4">
            <!-- Tool 列表 -->
            <div class="space-y-2">
              <div v-for="t in tools" :key="t.name"
                @click="openTool(t)"
                :class="['p-3 rounded-lg border cursor-pointer transition-colors',
                  selectedTool?.name === t.name ? 'border-indigo-500 bg-indigo-50' : 'border-gray-200 hover:bg-gray-50']"
              >
                <div class="font-medium text-sm">{{ t.name }}</div>
                <div v-if="t.description" class="text-xs text-gray-500 mt-1">{{ t.description }}</div>
              </div>
              <div v-if="tools.length === 0" class="text-sm text-gray-400 py-4 text-center">无 tools</div>
            </div>

            <!-- Tool 调用面板 -->
            <div v-if="selectedTool" class="border border-gray-200 rounded-lg p-4">
              <h4 class="font-semibold text-sm mb-2">{{ selectedTool.name }}</h4>
              <p v-if="selectedTool.description" class="text-xs text-gray-500 mb-3">{{ selectedTool.description }}</p>
              <textarea v-model="toolArgs" rows="6" placeholder="参数 JSON"
                class="w-full border rounded-lg p-2 text-xs font-mono focus:outline-none focus:ring-2 focus:ring-indigo-500 mb-2"></textarea>
              <button @click="callTool" :disabled="toolLoading"
                class="px-4 py-1.5 bg-indigo-500 text-white text-sm rounded-lg hover:bg-indigo-600 disabled:opacity-50">
                {{ toolLoading ? '调用中...' : '调用' }}
              </button>
              <pre v-if="toolResult" class="mt-3 bg-gray-900 text-gray-100 rounded-lg p-3 text-xs overflow-x-auto max-h-60 overflow-y-auto">{{ toolResult }}</pre>
            </div>
          </div>
        </div>

        <!-- Resources -->
        <div v-if="activeTab === 'resources'" class="flex-1 overflow-y-auto p-4 space-y-2">
          <div v-for="r in resources" :key="r.uri"
            class="p-3 rounded-lg border border-gray-200 hover:bg-gray-50">
            <div class="flex items-center justify-between">
              <div>
                <div class="font-medium text-sm">{{ r.name || r.uri }}</div>
                <div class="text-xs text-gray-400">{{ r.uri }}</div>
                <div v-if="r.description" class="text-xs text-gray-500 mt-1">{{ r.description }}</div>
              </div>
              <button @click="readResource(r.uri)" class="px-3 py-1 text-xs bg-gray-100 rounded hover:bg-gray-200">读取</button>
            </div>
          </div>
          <div v-if="resources.length === 0" class="text-sm text-gray-400 py-4 text-center">无 resources</div>
          <pre v-if="resourceResult" class="bg-gray-900 text-gray-100 rounded-lg p-3 text-xs overflow-x-auto max-h-60 overflow-y-auto">{{ resourceResult }}</pre>
        </div>

        <!-- Prompts -->
        <div v-if="activeTab === 'prompts'" class="flex-1 overflow-y-auto p-4">
          <div class="grid grid-cols-1 lg:grid-cols-2 gap-4">
            <div class="space-y-2">
              <div v-for="p in prompts" :key="p.name"
                @click="openPrompt(p)"
                :class="['p-3 rounded-lg border cursor-pointer',
                  selectedPrompt?.name === p.name ? 'border-indigo-500 bg-indigo-50' : 'border-gray-200 hover:bg-gray-50']"
              >
                <div class="font-medium text-sm">{{ p.name }}</div>
                <div v-if="p.description" class="text-xs text-gray-500 mt-1">{{ p.description }}</div>
              </div>
              <div v-if="prompts.length === 0" class="text-sm text-gray-400 py-4 text-center">无 prompts</div>
            </div>

            <div v-if="selectedPrompt" class="border border-gray-200 rounded-lg p-4">
              <h4 class="font-semibold text-sm mb-2">{{ selectedPrompt.name }}</h4>
              <div v-if="selectedPrompt.arguments?.length" class="space-y-2 mb-3">
                <div v-for="arg in selectedPrompt.arguments" :key="arg.name">
                  <label class="text-xs text-gray-600 block mb-1">{{ arg.name }} <span v-if="arg.required" class="text-red-500">*</span></label>
                  <input v-model="promptArgs[arg.name]" :placeholder="arg.description || arg.name"
                    class="w-full border rounded px-2 py-1 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
                </div>
              </div>
              <button @click="getPrompt" class="px-4 py-1.5 bg-indigo-500 text-white text-sm rounded-lg hover:bg-indigo-600">获取</button>
              <pre v-if="promptResult" class="mt-3 bg-gray-900 text-gray-100 rounded-lg p-3 text-xs overflow-x-auto max-h-60 overflow-y-auto">{{ promptResult }}</pre>
            </div>
          </div>
        </div>
      </template>
    </div>

    <!-- 添加 Server 对话框 -->
    <div v-if="showAddForm" class="fixed inset-0 z-50 flex items-center justify-center">
      <div class="absolute inset-0 bg-black/30" @click="showAddForm = false"></div>
      <div class="relative bg-white rounded-xl shadow-xl w-[480px] p-6">
        <h3 class="font-semibold text-lg mb-4">添加 MCP Server</h3>
        <div class="space-y-3">
          <div>
            <label class="text-sm text-gray-600 block mb-1">ID</label>
            <input v-model="newServer.id" placeholder="my-server" class="w-full border rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
          </div>
          <div>
            <label class="text-sm text-gray-600 block mb-1">名称</label>
            <input v-model="newServer.name" placeholder="My MCP Server" class="w-full border rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
          </div>
          <div>
            <label class="text-sm text-gray-600 block mb-1">传输方式</label>
            <select v-model="newServer.transport" class="w-full border rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500">
              <option value="stdio">stdio (本地子进程)</option>
              <option value="http">Streamable HTTP (远程)</option>
              <option value="sse">SSE (远程)</option>
            </select>
          </div>
          <template v-if="newServer.transport === 'stdio'">
            <div>
              <label class="text-sm text-gray-600 block mb-1">命令</label>
              <input v-model="newServer.command" placeholder="npx" class="w-full border rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
            </div>
            <div>
              <label class="text-sm text-gray-600 block mb-1">参数 (空格分隔)</label>
              <input v-model="newServer.args" placeholder="-y @modelcontextprotocol/server-filesystem /tmp" class="w-full border rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
            </div>
          </template>
          <template v-else>
            <div>
              <label class="text-sm text-gray-600 block mb-1">URL</label>
              <input v-model="newServer.url" placeholder="http://localhost:3000/mcp" class="w-full border rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
            </div>
          </template>
          <label class="flex items-center gap-2 text-sm">
            <input type="checkbox" v-model="newServer.auto_start" class="rounded" />
            自动连接
          </label>
        </div>
        <div class="mt-5 flex justify-end gap-2">
          <button @click="showAddForm = false" class="px-4 py-2 text-sm text-gray-600 hover:bg-gray-100 rounded-lg">取消</button>
          <button @click="addServer" class="px-4 py-2 text-sm bg-indigo-500 text-white rounded-lg hover:bg-indigo-600">添加</button>
        </div>
      </div>
    </div>
  </div>
</template>
