<script setup lang="ts">
import { onMounted, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import UiButton from '@/components/ui/Button.vue'

const props = defineProps<{ checking: boolean }>()
const emit = defineEmits<{ retry: [] }>()

const { t } = useI18n()

// A failing server often answers instantly; keep the pending state visible long enough
// to read instead of flashing the button.
const MIN_PENDING_MS = 600

const retrying = ref(false)
const stillDown = ref(false)
let retryStartedAt = 0

function retry() {
  retrying.value = true
  retryStartedAt = Date.now()
  emit('retry')
}

watch(
  () => props.checking,
  (checking) => {
    if (checking || !retrying.value) return
    setTimeout(
      () => {
        retrying.value = false
        stillDown.value = true
      },
      Math.max(0, MIN_PENDING_MS - (Date.now() - retryStartedAt)),
    )
  },
)

// Modal pattern: focus moves into the dialog when it opens.
const retryButton = useTemplateRef('retryButton')
onMounted(() => retryButton.value?.$el.focus())
</script>

<template>
  <div
    class="wrapper"
    role="alertdialog"
    aria-modal="true"
    aria-labelledby="server-down-title"
    aria-describedby="server-down-info"
  >
    <div class="content">
      <i class="bi bi-cloud-slash code" aria-hidden="true"></i>
      <div class="divider"></div>
      <div class="text">
        <h1 id="server-down-title" class="title">{{ t('server_down.title') }}</h1>
        <span id="server-down-info" class="message">{{ t('server_down.info') }}</span>
        <span class="message">{{ t('server_down.reconnecting') }}</span>
        <div class="actions">
          <UiButton
            ref="retryButton"
            variant="secondary"
            icon="bi-arrow-clockwise"
            :loading="retrying"
            @click="retry"
          >
            {{ t('server_down.retry') }}
          </UiButton>
          <span v-if="stillDown && !retrying" class="still-down" role="alert">
            {{ t('server_down.still_down') }}
          </span>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.wrapper {
  position: fixed;
  inset: 0;
  z-index: calc(var(--z-modal) + 1);
  display: grid;
  place-items: center;
  background: var(--bg-body);
}

.content {
  display: flex;
  align-items: center;
  gap: var(--space-10);
}

.code {
  font-size: 4.5rem;
  line-height: 1;
  color: var(--text-primary);
}

.divider {
  width: 1px;
  height: 4rem;
  background: var(--border-default);
  flex-shrink: 0;
}

.text {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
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
  line-height: 1.2;
}

.actions {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  margin-top: var(--space-3);
}

.still-down {
  font-size: 0.8rem;
  color: var(--error);
}
</style>
