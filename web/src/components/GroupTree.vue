<script setup lang="ts">
import { computed } from 'vue'
import type { Group } from '../stores/vault'
import { t } from '../i18n'
import GroupNode from './GroupNode.vue'

const props = defineProps<{ groups: Group[]; selected?: string }>()
const emit = defineEmits<{ select: [uuid: string]; remove: [uuid: string] }>()
const roots = computed(() => props.groups.filter((g) => !g.parentUuid))
// 裁决：列表中第一个无 parentUuid 的节点即 KDBX Root，只读
const rootUuid = computed(() => roots.value[0]?.uuid)
function childrenOf(uuid: string) { return props.groups.filter((g) => g.parentUuid === uuid) }
</script>

<template>
  <nav class="group-tree" :aria-label="t('common.groups')">
    <div class="tree-head">
      <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z" />
      </svg>
      <span>{{ t('common.groups') }}</span>
    </div>
    <ul class="tree-list">
      <GroupNode
        v-for="g in roots"
        :key="g.uuid"
        :group="g"
        :children-of="childrenOf"
        :selected="selected"
        :readonly="g.uuid === rootUuid"
        :depth="0"
        @select="emit('select', $event)"
        @remove="emit('remove', $event)"
      />
    </ul>
  </nav>
</template>

<style scoped>
.group-tree {
  display: flex;
  flex-direction: column;
  min-height: 0;
  background: var(--panel);
}

.tree-head {
  display: flex;
  align-items: center;
  gap: 6px;
  height: 34px;
  padding: 0 12px;
  color: var(--muted);
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.04em;
  border-bottom: 1px solid var(--border);
  flex: none;
}

.tree-list {
  flex: 1;
  overflow-y: auto;
  margin: 0;
  padding: 6px 6px 12px;
  list-style: none;
}
</style>