<script setup lang="ts">
import { ref } from 'vue'
import { t } from '../i18n'

// 自绘文件选择控件：原生 <input type="file"> 的按钮与提示文字跟随浏览器 UI 语言，
// 无法随应用语言切换，因此隐藏原生控件并用翻译后的按钮与文件名文案展示。
const props = withDefaults(defineProps<{
  id: string
  testid?: string
  accept?: string
  disabled?: boolean
}>(), {
  testid: '',
  accept: '',
  disabled: false,
})

const emit = defineEmits<{ change: [event: Event] }>()

const input = ref<HTMLInputElement | null>(null)
const fileName = ref('')

function openDialog() {
  if (props.disabled) return
  input.value?.click()
}

function onChange(e: Event) {
  const file = (e.target as HTMLInputElement).files?.[0]
  fileName.value = file?.name ?? ''
  emit('change', e)
}
</script>

<template>
  <div class="file-picker" :class="{ disabled }">
    <input
      :id="id"
      ref="input"
      :data-testid="testid || undefined"
      class="file-native"
      type="file"
      :accept="accept"
      :disabled="disabled"
      @change="onChange"
    />
    <button type="button" class="file-choose" :disabled="disabled" @click="openDialog">{{ t('common.chooseFile') }}</button>
    <span class="file-name" :title="fileName || undefined">{{ fileName || t('common.noFileChosen') }}</span>
  </div>
</template>

<style scoped>
.file-picker {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-width: 0;
  height: var(--control-h);
  padding: 3px 9px;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius);
  background: var(--panel);
  color: var(--text);
  font-size: 13px;
}

.file-picker.disabled {
  opacity: 0.6;
}

.file-native {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  opacity: 0;
  pointer-events: none;
}

.file-choose {
  flex: none;
  height: 22px;
  padding: 0 10px;
  border: 1px solid var(--border-strong);
  border-radius: 4px;
  background: var(--panel);
  color: var(--text);
  font-size: 12px;
}

.file-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text);
}
</style>
