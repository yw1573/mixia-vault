<script setup lang="ts">
import { reactive, ref } from 'vue'
import { api } from '../api/client'

const emit = defineEmits<{ use: [password: string] }>()
const opts = reactive({ length: 20, lower: true, upper: true, digits: true, symbols: true, avoidRepeats: false, excludeAmbiguous: false })
const password = ref('')
const error = ref('')

async function generate() {
  error.value = ''
  try {
    const res = await api<{ password: string }>('/password/generate', { method: 'POST', body: JSON.stringify(opts) })
    password.value = res.password
  } catch (e: any) { error.value = e.message }
}
</script>

<template>
  <section class="generator">
    <h2>密码生成器</h2>
    <label>长度 <input v-model.number="opts.length" type="number" min="8" max="128" /></label>
    <label><input v-model="opts.lower" type="checkbox" /> 小写</label>
    <label><input v-model="opts.upper" type="checkbox" /> 大写</label>
    <label><input v-model="opts.digits" type="checkbox" /> 数字</label>
    <label><input v-model="opts.symbols" type="checkbox" /> 符号</label>
    <label><input v-model="opts.avoidRepeats" type="checkbox" /> 避免重复字符</label>
    <label><input v-model="opts.excludeAmbiguous" type="checkbox" /> 排除易混淆字符</label>
    <button type="button" @click="generate">生成</button>
    <p v-if="password"><code>{{ password }}</code></p>
    <button v-if="password" type="button" @click="emit('use', password)">使用</button>
    <p v-if="error" role="alert">{{ error }}</p>
  </section>
</template>
