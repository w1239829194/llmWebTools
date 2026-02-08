<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'

const route = useRoute()
const router = useRouter()

interface NavItem {
  name: string
  path: string
  icon: string
  enabled: boolean
}

const navItems: NavItem[] = [
  { name: 'Dashboard', path: '/', icon: '🏠', enabled: true },
  { name: 'Chat', path: '/chat', icon: '💬', enabled: true },
  { name: 'ComfyUI', path: '/comfyui', icon: '🎨', enabled: true },
  { name: 'MCP', path: '/mcp', icon: '🔌', enabled: true },
  { name: 'Skills', path: '/skills', icon: '⚡', enabled: true },
  { name: 'Plugins', path: '/plugins', icon: '🧩', enabled: true },
  { name: 'OpenClaw', path: '/openclaw', icon: '🦞', enabled: true },
]

const bottomItems: NavItem[] = [
  { name: 'Settings', path: '/settings', icon: '⚙️', enabled: true },
]

const currentPath = computed(() => route.path)

function navigate(item: NavItem) {
  if (!item.enabled) return
  router.push(item.path)
}
</script>

<template>
  <aside class="w-60 bg-white border-r border-gray-200 flex flex-col h-full shrink-0">
    <!-- Logo -->
    <div class="h-14 flex items-center px-5 border-b border-gray-200">
      <div class="flex items-center gap-2">
        <div class="w-8 h-8 bg-indigo-500 rounded-lg flex items-center justify-center">
          <span class="text-white font-bold text-sm">L</span>
        </div>
        <span class="font-semibold text-gray-800 text-sm">LLM Web Tools</span>
      </div>
    </div>

    <!-- 导航菜单 -->
    <nav class="flex-1 py-3 px-3 space-y-1 overflow-y-auto">
      <button
        v-for="item in navItems"
        :key="item.path"
        @click="navigate(item)"
        :class="[
          'w-full flex items-center gap-3 px-3 py-2 rounded-lg text-sm transition-colors',
          currentPath === item.path
            ? 'bg-indigo-50 text-indigo-700 font-medium'
            : item.enabled
              ? 'text-gray-700 hover:bg-gray-100'
              : 'text-gray-400 hover:bg-gray-50'
        ]"
      >
        <span class="text-base">{{ item.icon }}</span>
        <span>{{ item.name }}</span>
        <span
          v-if="!item.enabled"
          class="ml-auto text-xs bg-gray-100 text-gray-400 px-1.5 py-0.5 rounded"
        >
          Soon
        </span>
      </button>
    </nav>

    <!-- 底部菜单 -->
    <div class="border-t border-gray-200 py-3 px-3 space-y-1">
      <button
        v-for="item in bottomItems"
        :key="item.path"
        @click="navigate(item)"
        :class="[
          'w-full flex items-center gap-3 px-3 py-2 rounded-lg text-sm transition-colors',
          currentPath === item.path
            ? 'bg-indigo-50 text-indigo-700 font-medium'
            : 'text-gray-700 hover:bg-gray-100'
        ]"
      >
        <span class="text-base">{{ item.icon }}</span>
        <span>{{ item.name }}</span>
      </button>
    </div>
  </aside>
</template>
