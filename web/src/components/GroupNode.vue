<script setup lang="ts">
import { computed } from 'vue'
import type { Group } from '../stores/vault'
import { t } from '../i18n'

defineOptions({ name: 'GroupNode' })

const props = defineProps<{
  group: Group
  childrenOf: (uuid: string) => Group[]
  selected?: string
  readonly?: boolean
  depth?: number
}>()
const emit = defineEmits<{ select: [uuid: string]; remove: [uuid: string] }>()
const children = computed(() => props.childrenOf(props.group.uuid))
const active = computed(() => props.selected === props.group.uuid)
// 根分组统一显示为小写 root（兼容旧库里存量的 "Root"）
const displayName = computed(() => (props.readonly ? props.group.name.toLowerCase() : props.group.name))
</script>

<template>
  <li class="node">
    <div class="row" :class="{ active }" :style="{ paddingLeft: `${8 + (depth ?? 0) * 16}px` }">
      <button type="button" class="label" @click="emit('select', group.uuid)">
        <svg class="chev" v-if="children.length" viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="m9 6 6 6-6 6" />
        </svg>
        <span v-else class="chev-space" aria-hidden="true"></span>
        <svg class="folder" viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z" />
        </svg>
        <span class="name">{{ displayName }}</span>
      </button>
      <button v-if="!readonly" type="button" class="remove" :title="t('vault.deleteGroupTitle')" @click.stop="emit('remove', group.uuid)">
        <svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M6 6l12 12M18 6 6 18" />
        </svg>
      </button>
    </div>
    <ul v-if="children.length" class="children">
      <GroupNode
        v-for="child in children"
        :key="child.uuid"
        :group="child"
        :children-of="childrenOf"
        :selected="selected"
        :depth="(depth ?? 0) + 1"
        @select="emit('select', $event)"
        @remove="emit('remove', $event)"
      />
    </ul>
  </li>
</template>

<style scoped>
.children {
  margin: 0;
  padding: 0;
  list-style: none;
}

.row {
  position: relative;
  display: flex;
  align-items: center;
  height: 28px;
  padding-right: 4px;
  border-radius: var(--radius);
  color: var(--text);
}

.row:hover {
  background: #f3f4f6;
}

.row.active {
  background: var(--primary-soft);
  color: var(--primary-text);
}

.row.active::before {
  content: "";
  position: absolute;
  left: 0;
  top: 4px;
  bottom: 4px;
  width: 3px;
  border-radius: 2px;
  background: var(--primary);
}

.label {
  flex: 1;
  min-width: 0;
  height: 28px;
  padding: 0 4px;
  border: none;
  background: transparent;
  color: inherit;
  justify-content: flex-start;
  gap: 4px;
  font-size: 13px;
  text-align: left;
}

.label:hover:not(:disabled),
.label:focus-visible {
  background: transparent;
}

.chev {
  color: var(--muted);
  flex: none;
}

.chev-space {
  display: block;
  width: 14px;
  height: 14px;
  flex: none;
}

.folder {
  color: #8a94a3;
  flex: none;
}

.row.active .folder,
.row.active .chev {
  color: var(--primary);
}

.name {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.remove {
  width: 22px;
  height: 22px;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--muted);
  opacity: 0.35;
  flex: none;
}

.row:hover .remove,
.remove:focus-visible {
  opacity: 1;
}

.remove:hover {
  background: #e5e7eb;
  color: var(--danger);
}
</style>