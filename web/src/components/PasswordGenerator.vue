<script setup lang="ts">
// 占位：Task 4 替换为真实密码生成器
import { ref } from 'vue'
import { api } from '../api/client'

const emit = defineEmits<{ use: [password: string] }>()
const busy = ref(false)

async function generate() {
  busy.value = true
  try {
    const res = await api<{ password: string }>('/password/generate', { method: 'POST', body: JSON.stringify({}) })
    emit('use', res.password)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="password-generator">
    <span>生成器（Task 4）</span>
    <button type="button" :disabled="busy" @click="generate">生成</button>
  </div>
</template>
