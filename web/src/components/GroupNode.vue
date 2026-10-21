<script setup lang="ts">
import { computed } from 'vue'
import type { Group } from '../stores/vault'

defineOptions({ name: 'GroupNode' })

const props = defineProps<{
  group: Group
  childrenOf: (uuid: string) => Group[]
  selected?: string
  readonly?: boolean
}>()
const emit = defineEmits<{ select: [uuid: string]; remove: [uuid: string] }>()
const children = computed(() => props.childrenOf(props.group.uuid))
</script>

<template>
  <li>
    <button :class="{ active: selected === group.uuid }" @click="emit('select', group.uuid)">{{ group.name }}</button>
    <button v-if="!readonly" title="删除分组" @click="emit('remove', group.uuid)">×</button>
    <ul v-if="children.length">
      <GroupNode
        v-for="child in children"
        :key="child.uuid"
        :group="child"
        :children-of="childrenOf"
        :selected="selected"
        @select="emit('select', $event)"
        @remove="emit('remove', $event)"
      />
    </ul>
  </li>
</template>
