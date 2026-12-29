<script setup lang="ts">
import { reactive, ref } from 'vue'
import { api } from '../api/client'
import { t } from '../i18n'

const emit = defineEmits<{ use: [password: string] }>()
const opts = reactive({ length: 20, lower: true, upper: true, digits: true, symbols: true, avoidRepeats: false, excludeAmbiguous: false })
const password = ref('')
const error = ref('')
const expanded = ref(false)

async function generate() {
  error.value = ''
  try {
    const res = await api<{ password: string }>('/password/generate', { method: 'POST', body: JSON.stringify(opts) })
    password.value = res.password
  } catch (e: any) { error.value = e.message }
}
</script>

<template>
  <div class="generator" :class="{ open: expanded }">
    <button
      type="button"
      class="gen-toggle"
      data-testid="toggle-generator"
      :aria-expanded="expanded"
      @click="expanded = !expanded"
    >
      <svg class="chev" :class="{ open: expanded }" viewBox="0 0 24 24" width="12" height="12" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M9 6l6 6-6 6" />
      </svg>
      {{ expanded ? t('generator.collapse') : t('generator.expand') }}
    </button>

    <section v-if="expanded" class="gen-panel">
      <header class="gen-head">
        <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M12 3v3m0 12v3M3 12h3m12 0h3M5.6 5.6l2.1 2.1m8.6 8.6 2.1 2.1m0-12.8-2.1 2.1M7.7 16.3l-2.1 2.1" />
          <circle cx="12" cy="12" r="3.4" />
        </svg>
        <h2>{{ t('generator.title') }}</h2>
      </header>

      <div class="gen-grid">
        <label class="gen-length">{{ t('generator.length') }}
          <input v-model.number="opts.length" type="number" min="8" max="128" />
        </label>
        <label><input v-model="opts.lower" type="checkbox" /> {{ t('generator.lower') }}</label>
        <label><input v-model="opts.upper" type="checkbox" /> {{ t('generator.upper') }}</label>
        <label><input v-model="opts.digits" type="checkbox" /> {{ t('generator.digits') }}</label>
        <label><input v-model="opts.symbols" type="checkbox" /> {{ t('generator.symbols') }}</label>
        <label><input v-model="opts.avoidRepeats" type="checkbox" /> {{ t('generator.avoidRepeats') }}</label>
        <label><input v-model="opts.excludeAmbiguous" type="checkbox" /> {{ t('generator.excludeAmbiguous') }}</label>
      </div>

      <div class="gen-output">
        <code v-if="password">{{ password }}</code>
        <span v-else class="gen-placeholder">{{ t('generator.placeholder') }}</span>
        <button type="button" class="btn-sm" @click="generate">{{ t('generator.generate') }}</button>
        <button v-if="password" type="button" class="btn-sm btn-primary" @click="emit('use', password)">{{ t('generator.use') }}</button>
      </div>

      <p v-if="error" role="alert" class="error">{{ error }}</p>
    </section>
  </div>
</template>

<style scoped>
.generator {
  min-width: 0;
}

/* 折叠时与控件列对齐（64px 标签列 + 8px 间距），展开时铺满整行 */
.generator:not(.open) {
  padding-left: 72px;
}

.gen-toggle {
  height: auto;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--primary-text);
  font-size: 12px;
}

.gen-toggle:hover:not(:disabled) {
  background: transparent;
  text-decoration: underline;
}

.chev {
  transition: transform 0.12s ease;
}

.chev.open {
  transform: rotate(90deg);
}

.gen-panel {
  margin-top: 8px;
  padding: 12px;
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  background: #fafbfc;
}

.gen-head {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 10px;
  color: var(--muted);
}

.gen-head h2 {
  font-size: 12px;
  font-weight: 600;
}

.gen-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px 12px;
  margin-bottom: 10px;
}

.gen-grid label {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  color: #374151;
}

.gen-grid input[type="checkbox"] {
  height: auto;
  margin: 0;
}

.gen-length {
  grid-column: span 2;
}

.gen-length input {
  width: 72px;
  margin-left: auto;
  height: 26px;
}

.gen-length {
  justify-content: space-between;
}

.gen-output {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 6px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel);
}

.gen-output code {
  flex: 1;
  min-width: 0;
  overflow-x: auto;
  white-space: nowrap;
  font-size: 12px;
  color: var(--text);
}

.gen-placeholder {
  flex: 1;
  color: var(--muted);
  font-size: 12px;
}
</style>
