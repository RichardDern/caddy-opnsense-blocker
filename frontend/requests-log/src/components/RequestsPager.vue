<script setup>
import { computed } from 'vue'

const props = defineProps({
  currentPage: { type: Number, required: true },
  lastPage: { type: Number, required: true },
  totalItems: { type: Number, required: true },
  pageSize: { type: Number, required: true },
})

const emit = defineEmits(['change-page'])

const rangeStart = computed(() => {
  if (props.totalItems === 0) return 0
  return (props.currentPage - 1) * props.pageSize + 1
})
const rangeEnd = computed(() => Math.min(props.currentPage * props.pageSize, props.totalItems))

function jump(page) {
  if (page < 1 || page > props.lastPage || page === props.currentPage) {
    return
  }
  emit('change-page', page)
}
</script>

<template>
  <div class="pager-row">
    <div class="muted pager-summary">Showing {{ rangeStart }}–{{ rangeEnd }} of {{ totalItems }}</div>
    <div class="pager-actions">
      <button type="button" class="secondary pager-button" :disabled="currentPage <= 1" @click="jump(1)">First</button>
      <button type="button" class="secondary pager-button" :disabled="currentPage <= 1" @click="jump(currentPage - 1)">Prev</button>
      <span class="pager-current mono">Page {{ currentPage }} / {{ lastPage }}</span>
      <button type="button" class="secondary pager-button" :disabled="currentPage >= lastPage" @click="jump(currentPage + 1)">Next</button>
      <button type="button" class="secondary pager-button" :disabled="currentPage >= lastPage" @click="jump(lastPage)">Last</button>
    </div>
  </div>
</template>
