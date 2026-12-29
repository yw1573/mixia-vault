<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { t } from '../i18n'

const props = withDefaults(defineProps<{
  open: boolean
  mode: 'prompt' | 'confirm'
  title: string
  message?: string
  fieldLabel?: string
  defaultValue?: string
  confirmText?: string
  cancelText?: string
  danger?: boolean
}>(), {
  confirmText: '',
  cancelText: '',
  danger: false,
})

const emit = defineEmits<{ confirm: [value: string]; cancel: [] }>()
const value = ref('')
const inputEl = ref<HTMLInputElement>()
const cardEl = ref<HTMLElement>()

async function focusDialog() {
  value.value = props.defaultValue ?? ''
  await nextTick()
  if (props.mode === 'prompt') {
    inputEl.value?.focus()
    inputEl.value?.select()
  } else {
    cardEl.value?.focus()
  }
}

watch(() => props.open, (open) => { if (open) void focusDialog() }, { immediate: true })

function onConfirm() {
  emit('confirm', props.mode === 'prompt' ? value.value : '')
}

function onCancel() {
  emit('cancel')
}
</script>

<template>
  <div v-if="open" class="dialog-overlay" @keydown.esc="onCancel">
    <div
      ref="cardEl"
      class="dialog-card"
      role="dialog"
      aria-modal="true"
      aria-labelledby="app-dialog-title"
      tabindex="-1"
    >
      <h2 id="app-dialog-title" class="dialog-title">{{ title }}</h2>
      <p v-if="message" class="dialog-message">{{ message }}</p>
      <div v-if="mode === 'prompt'" class="field dialog-field">
        <label v-if="fieldLabel" for="app-dialog-input">{{ fieldLabel }}</label>
        <input
          id="app-dialog-input"
          ref="inputEl"
          v-model="value"
          data-testid="dialog-input"
          type="text"
          @keydown.enter.prevent="onConfirm"
        />
      </div>
      <div class="dialog-actions">
        <button type="button" data-testid="dialog-cancel" @click="onCancel">{{ cancelText || t('common.cancel') }}</button>
        <button
          type="button"
          class="btn-primary"
          :class="{ danger }"
          data-testid="dialog-confirm"
          @click="onConfirm"
        >
          {{ confirmText || t('common.confirm') }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.dialog-overlay {
  position: fixed;
  inset: 0;
  z-index: 1000;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  background: rgba(16, 24, 40, 0.35);
}

.dialog-card {
  width: 400px;
  max-width: 100%;
  padding: 20px;
  background: var(--panel);
  border-radius: 10px;
  box-shadow: var(--shadow-lg);
  outline: none;
}

.dialog-title {
  font-size: 15px;
  font-weight: 600;
}

.dialog-message {
  margin-top: 8px;
  color: var(--muted);
  font-size: 13px;
}

.dialog-field {
  margin-top: 14px;
  margin-bottom: 0;
}

.dialog-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 20px;
}

.btn-primary.danger {
  border-color: var(--danger);
  background: var(--danger);
}

.btn-primary.danger:hover:not(:disabled) {
  border-color: #b91c1c;
  background: #b91c1c;
}
</style>
