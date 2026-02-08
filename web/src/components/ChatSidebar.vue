<script setup lang="ts">
import { ref } from 'vue'
import { useChatStore } from '@/stores/chat'

const store = useChatStore()
const editingId = ref<string | null>(null)
const editTitle = ref('')

async function handleNew() {
  await store.createConversation()
}

function startRename(id: string, title: string) {
  editingId.value = id
  editTitle.value = title
}

async function finishRename(id: string) {
  if (editingId.value !== id) return // 防止 Enter + Blur 双触发
  if (editTitle.value.trim()) {
    await store.renameConversation(id, editTitle.value.trim())
  }
  editingId.value = null
}

async function handleDelete(id: string) {
  if (!confirm('确定删除这个对话？')) return
  await store.deleteConversation(id)
}
</script>

<template>
  <div class="w-64 bg-gray-900 text-white flex flex-col h-full shrink-0">
    <!-- 新建对话按钮 -->
    <div class="p-3">
      <button
        @click="handleNew"
        class="w-full flex items-center gap-2 px-3 py-2.5 border border-gray-600 rounded-lg text-sm hover:bg-gray-800 transition-colors"
      >
        <span>+</span>
        <span>新建对话</span>
      </button>
    </div>

    <!-- 对话列表 -->
    <div class="flex-1 overflow-y-auto px-2 space-y-0.5">
      <div
        v-for="conv in store.conversations"
        :key="conv.id"
        @click="store.selectConversation(conv.id)"
        :class="[
          'group flex items-center gap-2 px-3 py-2 rounded-lg cursor-pointer text-sm transition-colors',
          store.currentConversationId === conv.id
            ? 'bg-gray-700'
            : 'hover:bg-gray-800'
        ]"
      >
        <!-- 标题 (编辑模式) -->
        <template v-if="editingId === conv.id">
          <input
            v-model="editTitle"
            @keydown.enter="finishRename(conv.id)"
            @blur="finishRename(conv.id)"
            @click.stop
            class="flex-1 bg-gray-800 text-white text-sm px-1 py-0.5 rounded border border-gray-600 outline-none"
            autofocus
          />
        </template>

        <!-- 标题 (显示模式) -->
        <template v-else>
          <span class="flex-1 truncate text-gray-300">{{ conv.title }}</span>

          <!-- 操作按钮 -->
          <div class="hidden group-hover:flex items-center gap-1 shrink-0">
            <button
              @click.stop="startRename(conv.id, conv.title)"
              class="text-gray-500 hover:text-gray-300 text-xs px-1"
              title="重命名"
            >
              ✏️
            </button>
            <button
              @click.stop="handleDelete(conv.id)"
              class="text-gray-500 hover:text-red-400 text-xs px-1"
              title="删除"
            >
              🗑️
            </button>
          </div>
        </template>
      </div>

      <!-- 空状态 -->
      <div v-if="store.conversations.length === 0" class="text-center text-gray-500 text-xs py-8">
        暂无对话
      </div>
    </div>
  </div>
</template>
