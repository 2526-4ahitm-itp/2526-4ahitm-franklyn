<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Button from '@/components/ui/Button.vue'

defineProps<{ checking: boolean }>()
const emit = defineEmits<{ retry: [] }>()

const { t } = useI18n()
</script>

<template>
  <div class="server-down" role="alertdialog" aria-modal="true" aria-labelledby="server-down-title">
    <div class="content">
      <span class="code">503</span>
      <div class="divider"></div>
      <div class="text">
        <h1 id="server-down-title" class="title">{{ t('server_down.title') }}</h1>
        <span class="message">{{ t('server_down.info') }}</span>
        <span class="message">{{ t('server_down.contact_admin') }}</span>
        <div class="actions">
          <Button
            variant="secondary"
            icon="arrow-clockwise"
            :loading="checking"
            @click="emit('retry')"
          >
            {{ checking ? t('server_down.retrying') : t('server_down.retry') }}
          </Button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.server-down {
  position: fixed;
  inset: 0;
  z-index: calc(var(--z-modal) + 1);
  display: grid;
  place-items: center;
  padding: var(--space-6);
  background: var(--bg-body);
}

.content {
  display: flex;
  align-items: center;
  gap: var(--space-10);
}

.code {
  font-family: var(--font-mono);
  font-size: 4.5rem;
  font-weight: 500;
  line-height: 1;
  color: var(--status-live);
}

.divider {
  width: 1px;
  align-self: stretch;
  background: var(--border-default);
  flex-shrink: 0;
}

.text {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  max-width: 28rem;
}

.title {
  font-size: 1.4rem;
  font-weight: 600;
  margin: 0 0 0.25rem;
  color: var(--text-primary);
}

.message {
  font-size: 0.8rem;
  color: var(--text-secondary);
  line-height: 1.3;
}

.actions {
  margin-top: var(--space-3);
}
</style>
