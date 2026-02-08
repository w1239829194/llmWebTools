import { createRouter, createWebHistory } from 'vue-router'
import { api } from '@/api/request'

// 缓存认证状态, 避免每次路由跳转都请求后端
let authStatusCache: { setupRequired: boolean; checkedAt: number } | null = null
const AUTH_CACHE_TTL = 5 * 60 * 1000 // 5 分钟

async function checkAuthStatus(): Promise<{ setupRequired: boolean }> {
  const now = Date.now()
  if (authStatusCache && now - authStatusCache.checkedAt < AUTH_CACHE_TTL) {
    return { setupRequired: authStatusCache.setupRequired }
  }
  try {
    const res = await api.get('/api/auth/status')
    const setupRequired = res.data.data.setup_required as boolean
    authStatusCache = { setupRequired, checkedAt: now }
    return { setupRequired }
  } catch {
    // 网络错误时放行, 让页面自行处理
    return { setupRequired: false }
  }
}

// 清除缓存 (供外部调用, 如 setup 完成后)
export function clearAuthCache() {
  authStatusCache = null
}

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/login',
      name: 'login',
      component: () => import('@/views/Login.vue'),
      meta: { title: '登录', public: true },
    },
    {
      path: '/setup',
      name: 'setup',
      component: () => import('@/views/Setup.vue'),
      meta: { title: '初始设置', public: true },
    },
    {
      path: '/',
      name: 'dashboard',
      component: () => import('@/views/Dashboard.vue'),
      meta: { title: 'Dashboard', icon: 'home' },
    },
    {
      path: '/chat',
      name: 'chat',
      component: () => import('@/views/Chat.vue'),
      meta: { title: 'Chat', icon: 'chat' },
    },
    {
      path: '/comfyui',
      name: 'comfyui',
      component: () => import('@/views/ComfyUI.vue'),
      meta: { title: 'ComfyUI', icon: 'image' },
    },
    {
      path: '/mcp',
      name: 'mcp',
      component: () => import('@/views/MCP.vue'),
      meta: { title: 'MCP', icon: 'plug' },
    },
    {
      path: '/skills',
      name: 'skills',
      component: () => import('@/views/Skills.vue'),
      meta: { title: 'Skills', icon: 'bolt' },
    },
    {
      path: '/plugins',
      name: 'plugins',
      component: () => import('@/views/Plugins.vue'),
      meta: { title: 'Plugins', icon: 'puzzle' },
    },
    {
      path: '/openclaw',
      name: 'openclaw',
      component: () => import('@/views/OpenClaw.vue'),
      meta: { title: 'OpenClaw', icon: 'claw' },
    },
    {
      path: '/settings',
      name: 'settings',
      component: () => import('@/views/Settings.vue'),
      meta: { title: 'Settings', icon: 'settings' },
    },
  ],
})

router.beforeEach(async (to, _from, next) => {
  // 设置页面标题
  const title = to.meta.title as string
  document.title = title ? `${title} - LLM Web Tools` : 'LLM Web Tools'

  // 检查后端认证状态
  const { setupRequired } = await checkAuthStatus()

  // --- 公开页面的反向保护 ---
  if (to.name === 'setup') {
    // 已完成设置后, 不允许再进入 /setup
    if (!setupRequired) {
      next({ name: 'dashboard' })
      return
    }
    next()
    return
  }

  if (to.name === 'login') {
    // 需要设置时, 跳转 /setup 而不是 /login
    if (setupRequired) {
      next({ name: 'setup' })
      return
    }
    // 已登录时, 跳转首页
    const token = localStorage.getItem('auth_token')
    if (token) {
      next({ name: 'dashboard' })
      return
    }
    next()
    return
  }

  // --- 需要认证的页面 ---

  // 需要首次设置
  if (setupRequired) {
    next({ name: 'setup' })
    return
  }

  // 检查本地是否有 token
  const token = localStorage.getItem('auth_token')
  if (!token) {
    next({ name: 'login', query: { redirect: to.fullPath } })
    return
  }

  next()
})

export default router
