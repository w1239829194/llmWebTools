<script setup lang="ts">
import { computed, onMounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import Sidebar from '@/components/Sidebar.vue'
import { useWSStore } from '@/stores/websocket'

const route = useRoute()
const wsStore = useWSStore()

// 登录/设置页面不显示侧边栏, 也不连接 WebSocket
const isAuthPage = computed(() => route.meta.public === true)

onMounted(() => {
  if (!isAuthPage.value) {
    wsStore.connect()
  }
})

// 从登录/设置页跳转到主页时连接 WebSocket
watch(isAuthPage, (isAuth) => {
  if (!isAuth) {
    wsStore.connect()
  }
})
</script>

<template>
  <!-- 登录/设置页面: 全屏布局, 无侧边栏 -->
  <router-view v-if="isAuthPage" />

  <!-- 主应用: 带侧边栏 -->
  <div v-else class="flex h-screen overflow-hidden">
    <Sidebar />
    <main class="flex-1 overflow-auto">
      <router-view />
    </main>
  </div>
</template>
