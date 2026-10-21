<script setup lang="ts">
import { computed } from 'vue'
import type { Group } from '../stores/vault'
import GroupNode from './GroupNode.vue'

const props = defineProps<{ groups: Group[]; selected?: string }>()
const emit = defineEmits<{ select: [uuid: string]; remove: [uuid: string] }>()
const roots = computed(() => props.groups.filter((g) => !g.parentUuid))
// 裁决：列表中第一个无 parentUuid 的节点即 KDBX Root，只读
const rootUuid = computed(() => roots.value[0]?.uuid)
function childrenOf(uuid: string) { return props.groups.filter((g) => g.parentUuid === uuid) }
</script>

<template>
  <ul class="group-tree">
    <GroupNode
      v-for="g in roots"
      :key="g.uuid"
      :group="g"
      :children-of="childrenOf"
      :selected="selected"
      :readonly="g.uuid === rootUuid"
      @select="emit('select', $event)"
      @remove="emit('remove', $event)"
    />
  </ul>
</template>
