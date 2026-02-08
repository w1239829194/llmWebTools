import axios from 'axios'
import type { AxiosInstance, AxiosResponse, InternalAxiosRequestConfig } from 'axios'
import router from '@/router'
import { clearAuthCache } from '@/router'

// 开发模式下 Vite proxy 处理, 生产模式下同源, 均使用空 baseURL
const baseURL = ''

export const api: AxiosInstance = axios.create({
  baseURL,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
})

// 请求拦截器: 添加 auth token
api.interceptors.request.use(
  (config: InternalAxiosRequestConfig) => {
    const token = localStorage.getItem('auth_token')
    if (token) {
      config.headers.Authorization = `Bearer ${token}`
    }
    return config
  },
  (error) => Promise.reject(error)
)

// 响应拦截器: 统一错误处理
api.interceptors.response.use(
  (response: AxiosResponse) => response,
  (error) => {
    if (error.response) {
      const { status, data } = error.response
      const message = data?.message || '请求失败'

      switch (status) {
        case 401:
          console.warn('认证失败:', message)
          // 清除过期 token, 跳转登录页
          // 排除 /api/auth/ 路径的请求 (登录/设置本身的错误不跳转)
          if (!error.config?.url?.startsWith('/api/auth/')) {
            localStorage.removeItem('auth_token')
            clearAuthCache()
            const currentPath = window.location.pathname
            if (currentPath !== '/login' && currentPath !== '/setup') {
              router.replace({ name: 'login', query: { redirect: currentPath } })
            }
          }
          break
        case 429:
          console.warn('请求频率超限:', message)
          break
        case 500:
          console.error('服务器错误:', message)
          break
      }
    } else if (error.request) {
      console.error('网络错误: 无法连接到服务器')
    }

    return Promise.reject(error)
  }
)

// 统一响应类型
export interface APIResponse<T = unknown> {
  code: number
  data: T
  message: string
}
