<script setup lang="ts">
import { ref, onMounted, onUnmounted, computed } from 'vue'
import { api } from '@/api/request'

interface SkillInput {
  name: string
  type: string
  description: string
  default?: string
}

interface SkillSummary {
  name: string
  description: string
  inputs: SkillInput[]
  step_count: number
}

interface SkillDetail {
  name: string
  description: string
  inputs: SkillInput[]
  steps: { id: string; action: string; params: Record<string, unknown> }[]
}

interface StepResult {
  id: string
  action: string
  status: string
  result?: unknown
  error?: string
}

interface RunStatus {
  id: string
  skill_name: string
  status: string
  steps: StepResult[]
  error?: string
}

// --- 状态 ---
const skillsList = ref<SkillSummary[]>([])
const selectedSkill = ref<SkillDetail | null>(null)
const inputValues = ref<Record<string, string>>({})
const runId = ref<string>('')
const runStatus = ref<RunStatus | null>(null)
const isRunning = ref(false)
let pollTimer: ReturnType<typeof setTimeout> | null = null

const steps = computed(() => selectedSkill.value?.steps || [])

onMounted(loadSkills)
onUnmounted(() => {
  if (pollTimer) {
    clearTimeout(pollTimer)
    pollTimer = null
  }
})

async function loadSkills() {
  try {
    const res = await api.get('/api/skills')
    skillsList.value = res.data.data || []
  } catch { /* ignore */ }
}

async function selectSkill(name: string) {
  try {
    const res = await api.get(`/api/skills/${name}`)
    selectedSkill.value = res.data.data
    inputValues.value = {}
    runStatus.value = null
    runId.value = ''
    // 设置默认值
    if (selectedSkill.value?.inputs) {
      for (const inp of selectedSkill.value.inputs) {
        inputValues.value[inp.name] = inp.default || ''
      }
    }
  } catch { /* ignore */ }
}

async function runSkill() {
  if (!selectedSkill.value || isRunning.value) return
  isRunning.value = true
  runStatus.value = null

  try {
    const res = await api.post(`/api/skills/${selectedSkill.value.name}/run`, {
      inputs: inputValues.value,
    })
    runId.value = res.data.data?.run_id || ''
    // 轮询状态
    pollRunStatus()
  } catch (err) {
    isRunning.value = false
    alert('启动失败: ' + (err as Error).message)
  }
}

async function pollRunStatus() {
  if (!runId.value || !selectedSkill.value) return

  const poll = async () => {
    try {
      const res = await api.get(`/api/skills/${selectedSkill.value!.name}/runs/${runId.value}`)
      runStatus.value = res.data.data
      if (runStatus.value?.status === 'running' || runStatus.value?.status === 'pending') {
        pollTimer = setTimeout(poll, 1000)
      } else {
        isRunning.value = false
        pollTimer = null
      }
    } catch {
      isRunning.value = false
      pollTimer = null
    }
  }
  poll()
}

function stepStatusIcon(status: string) {
  switch (status) {
    case 'completed': return '✅'
    case 'running': return '⏳'
    case 'failed': return '❌'
    case 'skipped': return '⏭️'
    default: return '⬜'
  }
}

function formatResult(result: unknown): string {
  if (typeof result === 'string') {
    return result.length > 500 ? result.slice(0, 500) + '...' : result
  }
  return JSON.stringify(result, null, 2)
}
</script>

<template>
  <div class="flex h-full">
    <!-- 左侧 Skill 列表 -->
    <div class="w-72 border-r border-gray-200 bg-white flex flex-col shrink-0">
      <div class="p-4 border-b border-gray-200">
        <h2 class="font-semibold text-sm text-gray-800">Skills</h2>
      </div>
      <div class="flex-1 overflow-y-auto p-2 space-y-1">
        <div
          v-for="s in skillsList" :key="s.name"
          @click="selectSkill(s.name)"
          :class="['p-3 rounded-lg cursor-pointer transition-colors',
            selectedSkill?.name === s.name ? 'bg-indigo-50 border border-indigo-200' : 'hover:bg-gray-50 border border-transparent']"
        >
          <div class="font-medium text-sm">{{ s.name }}</div>
          <div class="text-xs text-gray-500 mt-0.5">{{ s.description }}</div>
          <div class="text-xs text-gray-400 mt-1">{{ s.step_count }} 步骤 · {{ s.inputs?.length || 0 }} 输入</div>
        </div>
        <div v-if="skillsList.length === 0" class="text-center text-gray-400 text-xs py-8">
          暂无 Skills<br/>请在 skills/ 目录下添加 YAML 文件
        </div>
      </div>
    </div>

    <!-- 右侧详情 -->
    <div class="flex-1 overflow-y-auto">
      <!-- 未选择 -->
      <div v-if="!selectedSkill" class="flex items-center justify-center h-full text-gray-400">
        <div class="text-center">
          <span class="text-5xl block mb-3">⚡</span>
          <p>选择一个 Skill 查看详情并运行</p>
        </div>
      </div>

      <div v-else class="p-6 max-w-3xl mx-auto space-y-6">
        <!-- 标题 -->
        <div>
          <h1 class="text-xl font-bold text-gray-900">{{ selectedSkill.name }}</h1>
          <p class="text-gray-500 mt-1">{{ selectedSkill.description }}</p>
        </div>

        <!-- 步骤流程 -->
        <div class="bg-white rounded-xl border border-gray-200 p-4">
          <h3 class="font-semibold text-sm text-gray-700 mb-3">执行步骤</h3>
          <div class="space-y-2">
            <div v-for="(step, idx) in steps" :key="step.id"
              class="flex items-center gap-3 text-sm"
            >
              <span class="text-gray-400 w-5 text-right">{{ idx + 1 }}</span>
              <span v-if="runStatus" class="text-base">{{ stepStatusIcon(runStatus.steps[idx]?.status || 'pending') }}</span>
              <div class="flex-1">
                <span class="font-medium">{{ step.id }}</span>
                <span class="text-xs text-gray-400 ml-2 bg-gray-100 px-1.5 py-0.5 rounded">{{ step.action }}</span>
              </div>
            </div>
          </div>
        </div>

        <!-- 输入表单 -->
        <div class="bg-white rounded-xl border border-gray-200 p-4">
          <h3 class="font-semibold text-sm text-gray-700 mb-3">输入参数</h3>
          <div class="space-y-3">
            <div v-for="inp in selectedSkill.inputs" :key="inp.name">
              <label class="text-sm text-gray-600 block mb-1">
                {{ inp.name }}
                <span v-if="inp.description" class="text-xs text-gray-400 ml-1">({{ inp.description }})</span>
              </label>
              <input
                v-if="inp.type !== 'text'"
                v-model="inputValues[inp.name]"
                :placeholder="inp.default || inp.name"
                class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500"
              />
              <textarea
                v-else
                v-model="inputValues[inp.name]"
                :placeholder="inp.default || inp.name"
                rows="3"
                class="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500"
              ></textarea>
            </div>
            <div v-if="!selectedSkill.inputs?.length" class="text-sm text-gray-400">无需输入参数</div>
          </div>

          <button
            @click="runSkill"
            :disabled="isRunning"
            class="mt-4 px-5 py-2 bg-indigo-500 text-white rounded-lg hover:bg-indigo-600 disabled:opacity-50 font-medium text-sm"
          >
            {{ isRunning ? '运行中...' : '运行' }}
          </button>
        </div>

        <!-- 执行结果 -->
        <div v-if="runStatus" class="bg-white rounded-xl border border-gray-200 p-4">
          <h3 class="font-semibold text-sm text-gray-700 mb-3">
            执行结果
            <span :class="['ml-2 text-xs px-2 py-0.5 rounded-full',
              runStatus.status === 'completed' ? 'bg-green-100 text-green-700' :
              runStatus.status === 'failed' ? 'bg-red-100 text-red-700' :
              'bg-yellow-100 text-yellow-700']">
              {{ runStatus.status }}
            </span>
          </h3>

          <div v-if="runStatus.error" class="text-sm text-red-600 bg-red-50 rounded-lg p-3 mb-3">{{ runStatus.error }}</div>

          <div class="space-y-3">
            <div v-for="step in runStatus.steps" :key="step.id"
              class="border border-gray-100 rounded-lg p-3"
            >
              <div class="flex items-center gap-2 text-sm mb-1">
                <span>{{ stepStatusIcon(step.status) }}</span>
                <span class="font-medium">{{ step.id }}</span>
                <span class="text-xs text-gray-400">{{ step.action }}</span>
              </div>
              <div v-if="step.error" class="text-xs text-red-500 mt-1">{{ step.error }}</div>
              <pre v-if="step.result != null && step.status === 'completed'"
                class="mt-2 bg-gray-50 rounded p-2 text-xs overflow-x-auto max-h-40 overflow-y-auto whitespace-pre-wrap">{{ formatResult(step.result) }}</pre>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
