<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { api } from '@/api/request'
import { useChatStore, type ProviderInfo } from '@/stores/chat'

const chatStore = useChatStore()

// --- 账户管理 ---
const currentPassword = ref('')
const newUsername = ref('')
const newPassword = ref('')
const confirmNewPassword = ref('')
const profileSaving = ref(false)
const profileMessage = ref('')
const profileMessageType = ref<'success' | 'error'>('success')

async function saveProfile() {
  profileMessage.value = ''

  if (!currentPassword.value) {
    profileMessage.value = '请输入当前密码'
    profileMessageType.value = 'error'
    return
  }
  if (!newUsername.value.trim() && !newPassword.value) {
    profileMessage.value = '请输入新用户名或新密码'
    profileMessageType.value = 'error'
    return
  }
  if (newPassword.value && newPassword.value.length < 6) {
    profileMessage.value = '新密码至少 6 个字符'
    profileMessageType.value = 'error'
    return
  }
  if (newPassword.value && newPassword.value !== confirmNewPassword.value) {
    profileMessage.value = '两次新密码输入不一致'
    profileMessageType.value = 'error'
    return
  }

  profileSaving.value = true
  try {
    const payload: Record<string, string> = {
      current_password: currentPassword.value,
    }
    if (newUsername.value.trim()) payload.new_username = newUsername.value.trim()
    if (newPassword.value) payload.new_password = newPassword.value

    const res = await api.put('/api/auth/profile', payload)
    const { token } = res.data.data
    if (token) {
      localStorage.setItem('auth_token', token)
    }
    profileMessage.value = '账户信息已更新'
    profileMessageType.value = 'success'
    // 清空表单
    currentPassword.value = ''
    newUsername.value = ''
    newPassword.value = ''
    confirmNewPassword.value = ''
    setTimeout(() => profileMessage.value = '', 3000)
  } catch (err: any) {
    profileMessage.value = err.response?.data?.message || '修改失败'
    profileMessageType.value = 'error'
  } finally {
    profileSaving.value = false
  }
}

// --- 配置 ---
const serverHost = ref('')
const serverPort = ref(8080)
const logLevel = ref('info')
const comfyEndpoint = ref('')
const comfyApiKey = ref('')
const comfyApiKeyMasked = ref('')
const comfyAuthHeader = ref('')
const openclawEndpoint = ref('')
const openclawApiKey = ref('')
const openclawApiKeyMasked = ref('')
const autostartSupported = ref(false)
const autostartEnabled = ref(false)
const saving = ref(false)
const saveMessage = ref('')

// --- LLM 提供商 ---
const showProviderForm = ref(false)
const editingProviderId = ref<string | null>(null)  // null=新建, string=编辑
const providerForm = reactive({
  id: '',
  type: 'openai_compatible' as string,
  name: '',
  endpoint: '',
  api_key: '',
  default_model: '',
})
const providerSaving = ref(false)
const providerMessage = ref('')
const healthStatus = ref<Record<string, { healthy: boolean; error?: string; checking: boolean }>>({})
const deletingId = ref<string | null>(null)

// --- 进程管理 ---
interface ProcessInfo {
  name: string
  enabled: boolean
  executable: string
  args: string[]
  work_dir: string
  auto_start: boolean
  auto_restart: boolean
  health_check_url: string
  health_check_interval: number
  stop_timeout: number
}
const processes = ref<ProcessInfo[]>([])
const showProcessForm = ref(false)
const editingProcessName = ref<string | null>(null)  // null=新建, string=编辑
const processForm = reactive({
  name: '',
  enabled: true,
  executable: '',
  args: '',  // 用逗号分隔的字符串方便编辑
  work_dir: '',
  auto_start: false,
  auto_restart: true,
  health_check_url: '',
  health_check_interval: 5,
  stop_timeout: 10,
})
const processSaving = ref(false)
const processMessage = ref('')
const deletingProcessName = ref<string | null>(null)

// --- API Key 管理 ---
interface APIKeyInfo {
  id: string
  name: string
  key: string
  created_at: string
}
const apiKeys = ref<APIKeyInfo[]>([])
const newKeyName = ref('')
const creatingKey = ref(false)
const newlyCreatedKey = ref<string | null>(null)  // 刚创建的完整 Key, 仅显示一次
const deletingKeyId = ref<string | null>(null)

async function loadAPIKeys() {
  try {
    const res = await api.get('/api/settings/api-keys')
    apiKeys.value = res.data.data || []
  } catch { /* ignore */ }
}

async function createAPIKey() {
  creatingKey.value = true
  newlyCreatedKey.value = null
  try {
    const res = await api.post('/api/settings/api-keys', { name: newKeyName.value || 'Untitled' })
    newlyCreatedKey.value = res.data.data?.key || null
    newKeyName.value = ''
    await loadAPIKeys()
  } catch { /* ignore */ }
  finally { creatingKey.value = false }
}

async function doDeleteAPIKey() {
  if (!deletingKeyId.value) return
  try {
    await api.delete(`/api/settings/api-keys/${deletingKeyId.value}`)
    await loadAPIKeys()
  } catch { /* ignore */ }
  deletingKeyId.value = null
}

function copyToClipboard(text: string) {
  navigator.clipboard.writeText(text)
}

function loadProcesses(cfg: Record<string, unknown>) {
  const procs = cfg?.processes as Record<string, Record<string, unknown>> | undefined
  if (!procs) {
    processes.value = []
    return
  }
  processes.value = Object.entries(procs).map(([name, p]) => ({
    name,
    enabled: p.enabled as boolean || false,
    executable: p.executable as string || '',
    args: (p.args as string[]) || [],
    work_dir: p.work_dir as string || '',
    auto_start: p.auto_start as boolean || false,
    auto_restart: p.auto_restart as boolean || false,
    health_check_url: p.health_check_url as string || '',
    health_check_interval: p.health_check_interval as number || 5,
    stop_timeout: p.stop_timeout as number || 10,
  }))
}

function openAddProcess() {
  editingProcessName.value = null
  processForm.name = ''
  processForm.enabled = true
  processForm.executable = ''
  processForm.args = ''
  processForm.work_dir = ''
  processForm.auto_start = false
  processForm.auto_restart = true
  processForm.health_check_url = ''
  processForm.health_check_interval = 5
  processForm.stop_timeout = 10
  processMessage.value = ''
  showProcessForm.value = true
}

function openEditProcess(p: ProcessInfo) {
  editingProcessName.value = p.name
  processForm.name = p.name
  processForm.enabled = p.enabled
  processForm.executable = p.executable
  processForm.args = p.args.join(', ')
  processForm.work_dir = p.work_dir
  processForm.auto_start = p.auto_start
  processForm.auto_restart = p.auto_restart
  processForm.health_check_url = p.health_check_url
  processForm.health_check_interval = p.health_check_interval
  processForm.stop_timeout = p.stop_timeout
  processMessage.value = ''
  showProcessForm.value = true
}

function cancelProcessForm() {
  showProcessForm.value = false
  processMessage.value = ''
}

function parseArgs(argsStr: string): string[] {
  if (!argsStr.trim()) return []
  // 支持逗号分隔, 去除前后空格
  return argsStr.split(',').map(s => s.trim()).filter(Boolean)
}

async function saveProcess() {
  const name = editingProcessName.value || processForm.name.trim()
  if (!name) {
    processMessage.value = '进程名称不能为空'
    return
  }
  if (!processForm.executable.trim()) {
    processMessage.value = '可执行文件路径不能为空'
    return
  }

  processSaving.value = true
  processMessage.value = ''
  try {
    const payload: Record<string, unknown> = {
      processes: {
        [name]: {
          enabled: processForm.enabled,
          executable: processForm.executable,
          args: parseArgs(processForm.args),
          work_dir: processForm.work_dir,
          auto_start: processForm.auto_start,
          auto_restart: processForm.auto_restart,
          health_check_url: processForm.health_check_url,
          health_check_interval: processForm.health_check_interval,
          stop_timeout: processForm.stop_timeout,
        },
      },
    }
    await api.put('/api/settings/config', payload)
    await loadConfig()
    showProcessForm.value = false
  } catch (err) {
    processMessage.value = '保存失败: ' + ((err as Error).message || '未知错误')
  } finally {
    processSaving.value = false
  }
}

async function doDeleteProcess() {
  if (!deletingProcessName.value) return
  try {
    await api.put('/api/settings/config', {
      processes: { [deletingProcessName.value]: { _delete: true } },
    })
    await loadConfig()
  } catch { /* ignore */ }
  deletingProcessName.value = null
}

function openAddProvider() {
  editingProviderId.value = null
  providerForm.id = ''
  providerForm.type = 'openai_compatible'
  providerForm.name = ''
  providerForm.endpoint = ''
  providerForm.api_key = ''
  providerForm.default_model = ''
  providerMessage.value = ''
  showProviderForm.value = true
}

function openEditProvider(p: ProviderInfo) {
  editingProviderId.value = p.id
  providerForm.id = p.id
  providerForm.type = p.type
  providerForm.name = p.name
  providerForm.endpoint = p.endpoint
  providerForm.api_key = ''  // API Key 不回显, 空值表示不修改
  providerForm.default_model = p.default_model
  providerMessage.value = ''
  showProviderForm.value = true
}

function cancelProviderForm() {
  showProviderForm.value = false
  providerMessage.value = ''
}

async function saveProvider() {
  // 校验
  if (!editingProviderId.value && !providerForm.id.trim()) {
    providerMessage.value = 'ID 不能为空'
    return
  }
  if (!providerForm.type) {
    providerMessage.value = '请选择提供商类型'
    return
  }
  if (!providerForm.endpoint.trim()) {
    providerMessage.value = 'Endpoint 不能为空'
    return
  }

  providerSaving.value = true
  providerMessage.value = ''
  try {
    if (editingProviderId.value) {
      // 编辑
      const payload: Record<string, unknown> = {
        type: providerForm.type,
        name: providerForm.name,
        endpoint: providerForm.endpoint,
        default_model: providerForm.default_model,
      }
      // 仅在用户填写了新 API Key 时才发送
      if (providerForm.api_key) {
        payload.api_key = providerForm.api_key
      }
      await chatStore.updateProvider(editingProviderId.value, payload as Partial<ProviderInfo>)
    } else {
      // 新建
      await chatStore.addProvider({
        id: providerForm.id.trim(),
        type: providerForm.type,
        name: providerForm.name,
        endpoint: providerForm.endpoint,
        api_key: providerForm.api_key,
        default_model: providerForm.default_model,
      })
    }
    showProviderForm.value = false
    providerMessage.value = ''
  } catch (err) {
    providerMessage.value = '保存失败: ' + ((err as Error).message || '未知错误')
  } finally {
    providerSaving.value = false
  }
}

async function confirmDeleteProvider(id: string) {
  deletingId.value = id
}

async function doDeleteProvider() {
  if (!deletingId.value) return
  try {
    await chatStore.deleteProvider(deletingId.value)
  } catch { /* ignore */ }
  deletingId.value = null
}

async function checkHealth(id: string) {
  healthStatus.value[id] = { healthy: false, checking: true }
  const result = await chatStore.checkProviderHealth(id)
  healthStatus.value[id] = { ...result, checking: false }
  // 5 秒后清除状态
  setTimeout(() => {
    delete healthStatus.value[id]
  }, 5000)
}

onMounted(async () => {
  await Promise.all([loadConfig(), loadAutostart(), chatStore.loadProviders(), loadAPIKeys()])
})

async function loadConfig() {
  try {
    const res = await api.get('/api/settings/config')
    const cfg = res.data.data
    serverHost.value = cfg?.server?.host || '127.0.0.1'
    serverPort.value = cfg?.server?.port || 8080
    logLevel.value = cfg?.log?.level || 'info'
    comfyEndpoint.value = cfg?.comfyui?.endpoint || ''
    comfyApiKeyMasked.value = cfg?.comfyui?.api_key || ''
    comfyApiKey.value = ''
    comfyAuthHeader.value = cfg?.comfyui?.auth_header || ''
    openclawEndpoint.value = cfg?.openclaw?.endpoint || ''
    openclawApiKeyMasked.value = cfg?.openclaw?.api_key || ''
    openclawApiKey.value = ''  // 不回显真实值
    loadProcesses(cfg)
  } catch { /* ignore */ }
}

async function loadAutostart() {
  try {
    const res = await api.get('/api/settings/autostart')
    autostartSupported.value = res.data.data?.supported === true
    autostartEnabled.value = res.data.data?.enabled === true
  } catch { /* ignore */ }
}

async function saveConfig() {
  // 校验端口范围 (包括 NaN 检测)
  const port = Number(serverPort.value)
  if (!Number.isFinite(port) || port < 1 || port > 65535 || port !== Math.floor(port)) {
    saveMessage.value = '端口号必须是 1-65535 之间的整数'
    return
  }

  saving.value = true
  saveMessage.value = ''
  try {
    const comfyPayload: Record<string, string> = {
      endpoint: comfyEndpoint.value,
      auth_header: comfyAuthHeader.value,
    }
    if (comfyApiKey.value) {
      comfyPayload.api_key = comfyApiKey.value
    }
    const openclawPayload: Record<string, string> = { endpoint: openclawEndpoint.value }
    if (openclawApiKey.value) {
      openclawPayload.api_key = openclawApiKey.value
    }
    await api.put('/api/settings/config', {
      server: { host: serverHost.value, port: serverPort.value },
      log: { level: logLevel.value },
      comfyui: comfyPayload,
      openclaw: openclawPayload,
    })
    saveMessage.value = '配置已保存 (部分设置需重启生效)'
    setTimeout(() => saveMessage.value = '', 3000)
  } catch (err) {
    saveMessage.value = '保存失败: ' + (err as Error).message
  } finally {
    saving.value = false
  }
}

async function toggleAutostart() {
  try {
    await api.post('/api/settings/autostart', { enabled: !autostartEnabled.value })
    autostartEnabled.value = !autostartEnabled.value
  } catch { /* ignore */ }
}
</script>

<template>
  <div class="p-6 max-w-3xl mx-auto">
    <div class="mb-6">
      <h1 class="text-2xl font-bold text-gray-900">Settings</h1>
      <p class="text-gray-500 mt-1">系统配置管理</p>
    </div>

    <div class="space-y-6">
      <!-- 账户管理 -->
      <section class="bg-white rounded-xl border border-gray-200 p-5">
        <h3 class="font-semibold text-gray-800 mb-4">账户管理</h3>
        <div class="space-y-4">
          <div>
            <label class="text-sm text-gray-600 block mb-1">当前密码 <span class="text-red-400">*</span></label>
            <input v-model="currentPassword" type="password" autocomplete="current-password" placeholder="请输入当前密码"
              class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
          </div>
          <div>
            <label class="text-sm text-gray-600 block mb-1">新用户名 <span class="text-xs text-gray-400 font-normal">(留空则不修改)</span></label>
            <input v-model="newUsername" type="text" autocomplete="username" placeholder="留空则保持当前用户名"
              class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
          </div>
          <div>
            <label class="text-sm text-gray-600 block mb-1">新密码 <span class="text-xs text-gray-400 font-normal">(留空则不修改)</span></label>
            <input v-model="newPassword" type="password" autocomplete="new-password" placeholder="至少 6 个字符，留空则保持当前密码"
              class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
          </div>
          <div v-if="newPassword">
            <label class="text-sm text-gray-600 block mb-1">确认新密码</label>
            <input v-model="confirmNewPassword" type="password" autocomplete="new-password" placeholder="再次输入新密码"
              class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
          </div>
          <div class="flex items-center gap-3">
            <button @click="saveProfile" :disabled="profileSaving"
              class="px-4 py-2 text-sm bg-indigo-500 text-white rounded-lg hover:bg-indigo-600 disabled:opacity-50 font-medium">
              {{ profileSaving ? '保存中...' : '修改账户' }}
            </button>
            <span v-if="profileMessage" class="text-sm" :class="profileMessageType === 'error' ? 'text-red-500' : 'text-green-600'">
              {{ profileMessage }}
            </span>
          </div>
        </div>
      </section>

      <!-- 服务器设置 -->
      <section class="bg-white rounded-xl border border-gray-200 p-5">
        <h3 class="font-semibold text-gray-800 mb-4">服务器</h3>
        <div class="grid grid-cols-2 gap-4">
          <div>
            <label class="text-sm text-gray-600 block mb-1">绑定地址</label>
            <input v-model="serverHost" class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
          </div>
          <div>
            <label class="text-sm text-gray-600 block mb-1">端口</label>
            <input v-model.number="serverPort" type="number" class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
          </div>
        </div>
      </section>

      <!-- 日志设置 -->
      <section class="bg-white rounded-xl border border-gray-200 p-5">
        <h3 class="font-semibold text-gray-800 mb-4">日志</h3>
        <div>
          <label class="text-sm text-gray-600 block mb-1">日志级别</label>
          <select v-model="logLevel" class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500">
            <option value="debug">Debug</option>
            <option value="info">Info</option>
            <option value="warn">Warn</option>
            <option value="error">Error</option>
          </select>
        </div>
      </section>

      <!-- 外部服务 -->
      <section class="bg-white rounded-xl border border-gray-200 p-5">
        <h3 class="font-semibold text-gray-800 mb-4">外部服务</h3>
        <div class="space-y-4">
          <div>
            <label class="text-sm text-gray-600 block mb-1">ComfyUI Endpoint</label>
            <input v-model="comfyEndpoint" placeholder="http://localhost:8188" class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
          </div>
          <div class="grid grid-cols-3 gap-3">
            <div class="col-span-2">
              <label class="text-sm text-gray-600 block mb-1">ComfyUI API Key <span class="text-xs text-gray-400 font-normal">(可选)</span></label>
              <input v-model="comfyApiKey" type="password"
                :placeholder="comfyApiKeyMasked ? '已设置 (' + comfyApiKeyMasked + ')，留空保持不变' : '留空则不使用认证'"
                class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
            </div>
            <div>
              <label class="text-sm text-gray-600 block mb-1">Header 名称</label>
              <input v-model="comfyAuthHeader" placeholder="Authorization"
                class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
            </div>
          </div>
          <div>
            <label class="text-sm text-gray-600 block mb-1">OpenClaw Endpoint</label>
            <input v-model="openclawEndpoint" placeholder="http://localhost:9000" class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
          </div>
          <div>
            <label class="text-sm text-gray-600 block mb-1">OpenClaw API Key</label>
            <input v-model="openclawApiKey" type="password"
              :placeholder="openclawApiKeyMasked ? '已设置 (' + openclawApiKeyMasked + ')，留空保持不变' : '留空则不使用认证'"
              class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
          </div>
        </div>
      </section>

      <!-- LLM 提供商管理 -->
      <section class="bg-white rounded-xl border border-gray-200 p-5">
        <div class="flex items-center justify-between mb-4">
          <h3 class="font-semibold text-gray-800">LLM 提供商</h3>
          <button @click="openAddProvider"
            class="px-3 py-1.5 text-xs bg-indigo-500 text-white rounded-lg hover:bg-indigo-600 font-medium">
            + 添加提供商
          </button>
        </div>

        <!-- 提供商列表 -->
        <div v-if="chatStore.providers.length === 0" class="text-sm text-gray-400 text-center py-6">
          暂无提供商，点击上方按钮添加
        </div>
        <div v-else class="space-y-3">
          <div v-for="p in chatStore.providers" :key="p.id"
            class="border border-gray-100 rounded-lg p-4 hover:border-gray-200 transition-colors">
            <div class="flex items-start justify-between gap-3">
              <div class="flex-1 min-w-0">
                <div class="flex items-center gap-2 mb-1">
                  <span class="font-medium text-sm text-gray-800">{{ p.name || p.id }}</span>
                  <span class="text-xs px-1.5 py-0.5 rounded bg-gray-100 text-gray-500">{{ p.type }}</span>
                  <!-- 健康状态 -->
                  <span v-if="healthStatus[p.id]?.checking" class="text-xs text-gray-400">检测中...</span>
                  <span v-else-if="healthStatus[p.id]?.healthy === true" class="flex items-center gap-1 text-xs text-green-600">
                    <span class="w-1.5 h-1.5 rounded-full bg-green-500"></span>正常
                  </span>
                  <span v-else-if="healthStatus[p.id] && !healthStatus[p.id]?.healthy" class="flex items-center gap-1 text-xs text-red-500">
                    <span class="w-1.5 h-1.5 rounded-full bg-red-500"></span>异常
                  </span>
                </div>
                <div class="text-xs text-gray-400 space-y-0.5">
                  <div>Endpoint: <span class="text-gray-500">{{ p.endpoint }}</span></div>
                  <div>API Key: <span class="text-gray-500">{{ p.api_key || '(未设置)' }}</span></div>
                  <div v-if="p.default_model">默认模型: <span class="text-gray-500">{{ p.default_model }}</span></div>
                </div>
              </div>
              <div class="flex items-center gap-1.5 shrink-0">
                <button @click="checkHealth(p.id)" :disabled="healthStatus[p.id]?.checking"
                  class="px-2 py-1 text-xs border border-gray-200 text-gray-500 rounded hover:bg-gray-50 disabled:opacity-50"
                  title="健康检查">检测</button>
                <button @click="openEditProvider(p)"
                  class="px-2 py-1 text-xs border border-gray-200 text-gray-500 rounded hover:bg-gray-50">编辑</button>
                <button @click="confirmDeleteProvider(p.id)"
                  class="px-2 py-1 text-xs border border-red-200 text-red-500 rounded hover:bg-red-50">删除</button>
              </div>
            </div>
            <!-- 健康检查错误信息 -->
            <div v-if="healthStatus[p.id]?.error" class="mt-2 text-xs text-red-500 bg-red-50 rounded px-2 py-1">
              {{ healthStatus[p.id]?.error }}
            </div>
          </div>
        </div>

        <!-- 删除确认 -->
        <div v-if="deletingId" class="fixed inset-0 bg-black/30 flex items-center justify-center z-50" @click.self="deletingId = null">
          <div class="bg-white rounded-xl shadow-xl p-6 max-w-sm mx-4">
            <h4 class="font-semibold text-gray-800 mb-2">确认删除</h4>
            <p class="text-sm text-gray-500 mb-4">确定要删除提供商 <strong>{{ deletingId }}</strong> 吗？此操作不可撤销。</p>
            <div class="flex justify-end gap-2">
              <button @click="deletingId = null" class="px-4 py-2 text-sm text-gray-600 border border-gray-200 rounded-lg hover:bg-gray-50">取消</button>
              <button @click="doDeleteProvider" class="px-4 py-2 text-sm text-white bg-red-500 rounded-lg hover:bg-red-600">删除</button>
            </div>
          </div>
        </div>

        <!-- 添加/编辑表单 (弹窗) -->
        <div v-if="showProviderForm" class="fixed inset-0 bg-black/30 flex items-center justify-center z-50" @click.self="cancelProviderForm">
          <div class="bg-white rounded-xl shadow-xl p-6 w-full max-w-lg mx-4 max-h-[90vh] overflow-y-auto">
            <h4 class="font-semibold text-gray-800 mb-4">{{ editingProviderId ? '编辑提供商' : '添加提供商' }}</h4>
            <div class="space-y-4">
              <!-- ID (仅新建时可编辑) -->
              <div v-if="!editingProviderId">
                <label class="text-sm text-gray-600 block mb-1">ID <span class="text-red-400">*</span></label>
                <input v-model="providerForm.id" placeholder="如: openai, deepseek, local-llama"
                  class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
                <p class="text-xs text-gray-400 mt-1">唯一标识符，创建后不可修改</p>
              </div>

              <!-- 类型 -->
              <div>
                <label class="text-sm text-gray-600 block mb-1">类型 <span class="text-red-400">*</span></label>
                <select v-model="providerForm.type"
                  class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500">
                  <option value="openai_compatible">OpenAI Compatible (OpenAI / DeepSeek / Groq / llama.cpp 等)</option>
                  <option value="anthropic">Anthropic Claude</option>
                </select>
              </div>

              <!-- 名称 -->
              <div>
                <label class="text-sm text-gray-600 block mb-1">显示名称</label>
                <input v-model="providerForm.name" placeholder="如: OpenAI, DeepSeek, 本地模型"
                  class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
              </div>

              <!-- Endpoint -->
              <div>
                <label class="text-sm text-gray-600 block mb-1">Endpoint <span class="text-red-400">*</span></label>
                <input v-model="providerForm.endpoint"
                  :placeholder="providerForm.type === 'anthropic' ? 'https://api.anthropic.com' : 'https://api.openai.com'"
                  class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
              </div>

              <!-- API Key -->
              <div>
                <label class="text-sm text-gray-600 block mb-1">API Key</label>
                <input v-model="providerForm.api_key" type="password"
                  :placeholder="editingProviderId ? '留空则保持不变' : '输入 API Key 或 ${ENV_VAR}'"
                  class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
                <p class="text-xs text-gray-400 mt-1">支持环境变量引用，如 ${OPENAI_API_KEY}</p>
              </div>

              <!-- 默认模型 -->
              <div>
                <label class="text-sm text-gray-600 block mb-1">默认模型</label>
                <input v-model="providerForm.default_model"
                  :placeholder="providerForm.type === 'anthropic' ? 'claude-sonnet-4-20250514' : 'gpt-4o'"
                  class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
              </div>

              <!-- 错误消息 -->
              <div v-if="providerMessage" class="text-sm text-red-500">{{ providerMessage }}</div>

              <!-- 操作按钮 -->
              <div class="flex justify-end gap-2 pt-2">
                <button @click="cancelProviderForm"
                  class="px-4 py-2 text-sm text-gray-600 border border-gray-200 rounded-lg hover:bg-gray-50">取消</button>
                <button @click="saveProvider" :disabled="providerSaving"
                  class="px-4 py-2 text-sm text-white bg-indigo-500 rounded-lg hover:bg-indigo-600 disabled:opacity-50">
                  {{ providerSaving ? '保存中...' : '保存' }}
                </button>
              </div>
            </div>
          </div>
        </div>
      </section>

      <!-- 进程管理 -->
      <section class="bg-white rounded-xl border border-gray-200 p-5">
        <div class="flex items-center justify-between mb-4">
          <div>
            <h3 class="font-semibold text-gray-800">进程管理</h3>
            <p class="text-xs text-gray-400 mt-0.5">配置 llama.cpp / ComfyUI 等外部进程，重启服务后生效</p>
          </div>
          <button @click="openAddProcess"
            class="px-3 py-1.5 text-xs bg-indigo-500 text-white rounded-lg hover:bg-indigo-600 font-medium">
            + 添加进程
          </button>
        </div>

        <!-- 进程列表 -->
        <div v-if="processes.length === 0" class="text-sm text-gray-400 text-center py-6">
          暂无已配置的进程
        </div>
        <div v-else class="space-y-3">
          <div v-for="p in processes" :key="p.name"
            class="border border-gray-100 rounded-lg p-4 hover:border-gray-200 transition-colors">
            <div class="flex items-start justify-between gap-3">
              <div class="flex-1 min-w-0">
                <div class="flex items-center gap-2 mb-1">
                  <span class="font-medium text-sm text-gray-800">{{ p.name }}</span>
                  <span :class="['text-xs px-1.5 py-0.5 rounded', p.enabled ? 'bg-green-100 text-green-600' : 'bg-gray-100 text-gray-400']">
                    {{ p.enabled ? '已启用' : '未启用' }}
                  </span>
                  <span v-if="p.auto_start" class="text-xs px-1.5 py-0.5 rounded bg-blue-50 text-blue-500">自动启动</span>
                </div>
                <div class="text-xs text-gray-400 space-y-0.5">
                  <div>Executable: <span class="text-gray-500 break-all">{{ p.executable || '(未设置)' }}</span></div>
                  <div v-if="p.args.length">Args: <span class="text-gray-500">{{ p.args.join(' ') }}</span></div>
                  <div v-if="p.work_dir">Work Dir: <span class="text-gray-500">{{ p.work_dir }}</span></div>
                  <div v-if="p.health_check_url">Health Check: <span class="text-gray-500">{{ p.health_check_url }}</span></div>
                </div>
              </div>
              <div class="flex items-center gap-1.5 shrink-0">
                <button @click="openEditProcess(p)"
                  class="px-2 py-1 text-xs border border-gray-200 text-gray-500 rounded hover:bg-gray-50">编辑</button>
                <button @click="deletingProcessName = p.name"
                  class="px-2 py-1 text-xs border border-red-200 text-red-500 rounded hover:bg-red-50">删除</button>
              </div>
            </div>
          </div>
        </div>

        <!-- 删除确认 -->
        <div v-if="deletingProcessName" class="fixed inset-0 bg-black/30 flex items-center justify-center z-50" @click.self="deletingProcessName = null">
          <div class="bg-white rounded-xl shadow-xl p-6 max-w-sm mx-4">
            <h4 class="font-semibold text-gray-800 mb-2">确认删除</h4>
            <p class="text-sm text-gray-500 mb-4">确定要删除进程 <strong>{{ deletingProcessName }}</strong> 的配置吗？</p>
            <div class="flex justify-end gap-2">
              <button @click="deletingProcessName = null" class="px-4 py-2 text-sm text-gray-600 border border-gray-200 rounded-lg hover:bg-gray-50">取消</button>
              <button @click="doDeleteProcess" class="px-4 py-2 text-sm text-white bg-red-500 rounded-lg hover:bg-red-600">删除</button>
            </div>
          </div>
        </div>

        <!-- 添加/编辑表单 (弹窗) -->
        <div v-if="showProcessForm" class="fixed inset-0 bg-black/30 flex items-center justify-center z-50" @click.self="cancelProcessForm">
          <div class="bg-white rounded-xl shadow-xl p-6 w-full max-w-lg mx-4 max-h-[90vh] overflow-y-auto">
            <h4 class="font-semibold text-gray-800 mb-4">{{ editingProcessName ? '编辑进程' : '添加进程' }}</h4>
            <div class="space-y-4">
              <!-- 名称 (仅新建时可编辑) -->
              <div v-if="!editingProcessName">
                <label class="text-sm text-gray-600 block mb-1">进程名称 <span class="text-red-400">*</span></label>
                <input v-model="processForm.name" placeholder="如: llama_cpp, comfyui, my_server"
                  class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
                <p class="text-xs text-gray-400 mt-1">唯一标识符，用于 API 调用和日志</p>
              </div>

              <!-- 可执行文件路径 -->
              <div>
                <label class="text-sm text-gray-600 block mb-1">可执行文件 <span class="text-red-400">*</span></label>
                <input v-model="processForm.executable" placeholder="如: E:/llama.cpp/llama-server.exe 或 python"
                  class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
              </div>

              <!-- 启动参数 -->
              <div>
                <label class="text-sm text-gray-600 block mb-1">启动参数</label>
                <input v-model="processForm.args" placeholder="如: -m, model.gguf, --port, 8081"
                  class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
                <p class="text-xs text-gray-400 mt-1">多个参数用英文逗号分隔</p>
              </div>

              <!-- 工作目录 -->
              <div>
                <label class="text-sm text-gray-600 block mb-1">工作目录</label>
                <input v-model="processForm.work_dir" placeholder="留空则使用默认目录"
                  class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
              </div>

              <!-- 健康检查 URL -->
              <div>
                <label class="text-sm text-gray-600 block mb-1">健康检查 URL</label>
                <input v-model="processForm.health_check_url" placeholder="如: http://localhost:8081/health"
                  class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500" />
              </div>

              <!-- 开关选项 -->
              <div class="grid grid-cols-3 gap-4">
                <label class="flex items-center gap-2 text-sm text-gray-600 cursor-pointer">
                  <input v-model="processForm.enabled" type="checkbox" class="rounded border-gray-300 text-indigo-500 focus:ring-indigo-500" />
                  启用
                </label>
                <label class="flex items-center gap-2 text-sm text-gray-600 cursor-pointer">
                  <input v-model="processForm.auto_start" type="checkbox" class="rounded border-gray-300 text-indigo-500 focus:ring-indigo-500" />
                  自动启动
                </label>
                <label class="flex items-center gap-2 text-sm text-gray-600 cursor-pointer">
                  <input v-model="processForm.auto_restart" type="checkbox" class="rounded border-gray-300 text-indigo-500 focus:ring-indigo-500" />
                  自动重启
                </label>
              </div>

              <!-- 错误消息 -->
              <div v-if="processMessage" class="text-sm text-red-500">{{ processMessage }}</div>

              <!-- 操作按钮 -->
              <div class="flex justify-end gap-2 pt-2">
                <button @click="cancelProcessForm"
                  class="px-4 py-2 text-sm text-gray-600 border border-gray-200 rounded-lg hover:bg-gray-50">取消</button>
                <button @click="saveProcess" :disabled="processSaving"
                  class="px-4 py-2 text-sm text-white bg-indigo-500 rounded-lg hover:bg-indigo-600 disabled:opacity-50">
                  {{ processSaving ? '保存中...' : '保存' }}
                </button>
              </div>
            </div>
          </div>
        </div>
      </section>

      <!-- API Key 管理 -->
      <section class="bg-white rounded-xl border border-gray-200 p-5">
        <div class="mb-4">
          <h3 class="font-semibold text-gray-800">API Keys</h3>
          <p class="text-xs text-gray-400 mt-0.5">创建 API Key 供第三方应用调用本服务（绑定外部地址时生效）</p>
        </div>

        <!-- 创建新 Key -->
        <div class="flex gap-2 mb-4">
          <input v-model="newKeyName" placeholder="Key 名称（如：我的应用）"
            class="flex-1 border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500"
            @keydown.enter="createAPIKey" />
          <button @click="createAPIKey" :disabled="creatingKey"
            class="px-4 py-2 text-sm bg-indigo-500 text-white rounded-lg hover:bg-indigo-600 disabled:opacity-50 font-medium shrink-0">
            {{ creatingKey ? '生成中...' : '生成 Key' }}
          </button>
        </div>

        <!-- 新创建的 Key 提示 -->
        <div v-if="newlyCreatedKey" class="mb-4 bg-green-50 border border-green-200 rounded-lg p-4">
          <div class="text-sm font-medium text-green-800 mb-1">API Key 已创建，请立即复制保存：</div>
          <div class="flex items-center gap-2">
            <code class="flex-1 text-xs bg-white border border-green-300 rounded px-3 py-2 break-all select-all">{{ newlyCreatedKey }}</code>
            <button @click="copyToClipboard(newlyCreatedKey!)"
              class="px-3 py-2 text-xs bg-green-500 text-white rounded-lg hover:bg-green-600 shrink-0">复制</button>
          </div>
          <p class="text-xs text-green-600 mt-2">此 Key 仅显示一次，关闭后无法再查看完整内容。</p>
        </div>

        <!-- Key 列表 -->
        <div v-if="apiKeys.length === 0 && !newlyCreatedKey" class="text-sm text-gray-400 text-center py-4">
          暂无 API Key
        </div>
        <div v-else class="space-y-2">
          <div v-for="ak in apiKeys" :key="ak.id"
            class="flex items-center justify-between border border-gray-100 rounded-lg px-4 py-3 hover:border-gray-200 transition-colors">
            <div class="min-w-0">
              <div class="flex items-center gap-2">
                <span class="text-sm font-medium text-gray-800">{{ ak.name }}</span>
                <span class="text-xs text-gray-400">{{ ak.created_at?.split('T')[0] }}</span>
              </div>
              <div class="text-xs text-gray-400 font-mono mt-0.5">{{ ak.key }}</div>
            </div>
            <button @click="deletingKeyId = ak.id"
              class="px-2 py-1 text-xs border border-red-200 text-red-500 rounded hover:bg-red-50 shrink-0 ml-3">删除</button>
          </div>
        </div>

        <!-- 删除确认 -->
        <div v-if="deletingKeyId" class="fixed inset-0 bg-black/30 flex items-center justify-center z-50" @click.self="deletingKeyId = null">
          <div class="bg-white rounded-xl shadow-xl p-6 max-w-sm mx-4">
            <h4 class="font-semibold text-gray-800 mb-2">确认删除</h4>
            <p class="text-sm text-gray-500 mb-4">删除后使用此 Key 的应用将无法访问。确定删除吗？</p>
            <div class="flex justify-end gap-2">
              <button @click="deletingKeyId = null" class="px-4 py-2 text-sm text-gray-600 border border-gray-200 rounded-lg hover:bg-gray-50">取消</button>
              <button @click="doDeleteAPIKey" class="px-4 py-2 text-sm text-white bg-red-500 rounded-lg hover:bg-red-600">删除</button>
            </div>
          </div>
        </div>

        <!-- 使用说明 -->
        <div class="mt-4 bg-gray-50 rounded-lg p-3">
          <div class="text-xs text-gray-500">
            <div class="font-medium mb-1">调用方式：</div>
            <code class="text-xs bg-white border border-gray-200 rounded px-2 py-1 block">
              Authorization: Bearer sk-xxxx...
            </code>
          </div>
        </div>
      </section>

      <!-- 系统 (Windows) -->
      <section v-if="autostartSupported" class="bg-white rounded-xl border border-gray-200 p-5">
        <h3 class="font-semibold text-gray-800 mb-4">系统</h3>
        <div class="flex items-center justify-between">
          <div>
            <div class="text-sm font-medium text-gray-700">开机自动启动</div>
            <div class="text-xs text-gray-400">Windows 开机时自动运行 LLM Web Tools</div>
          </div>
          <button @click="toggleAutostart"
            :class="['relative w-10 h-5 rounded-full transition-colors',
              autostartEnabled ? 'bg-indigo-500' : 'bg-gray-300']"
          >
            <span :class="['absolute top-0.5 w-4 h-4 bg-white rounded-full shadow transition-transform',
              autostartEnabled ? 'translate-x-5' : 'translate-x-0.5']"></span>
          </button>
        </div>
      </section>

      <!-- 保存 -->
      <div class="flex items-center gap-3">
        <button @click="saveConfig" :disabled="saving"
          class="px-6 py-2.5 bg-indigo-500 text-white rounded-lg hover:bg-indigo-600 disabled:opacity-50 font-medium text-sm">
          {{ saving ? '保存中...' : '保存配置' }}
        </button>
        <span v-if="saveMessage" class="text-sm" :class="saveMessage.includes('失败') ? 'text-red-500' : 'text-green-600'">{{ saveMessage }}</span>
      </div>
    </div>
  </div>
</template>
