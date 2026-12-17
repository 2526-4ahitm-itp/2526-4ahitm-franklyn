<script setup lang="ts">
defineOptions({
  name: 'UiBadge',
})

interface Props {
  color: string
}

defineProps<Props>()
</script>

<template>
  <span class="badge" :style="{ background: color }">
    <slot />
  </span>
</template>

<style scoped>
.badge {
  padding: var(--space-2) var(--space-4);
  border-radius: var(--radius-lg);
  font-size: 0.8rem;
  font-weight: 600;
  text-transform: capitalize;
  color: var(--color-on-status);
}
</style>
