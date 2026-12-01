<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ExamState } from '@/proto/franklyn/common/v1/common_pb'
import { examStateColor, examStateTranslated } from '@/lib/examState'

defineOptions({
  name: 'ExamStateFilter',
})

const filter = defineModel<'all' | ExamState>({ required: true })

const { t } = useI18n()

const states = [ExamState.SCHEDULED, ExamState.OPEN, ExamState.LIVE, ExamState.ENDED]
</script>

<template>
  <div class="filter-pills" role="tablist">
    <button
      class="filter-pill"
      :class="{ active: filter === 'all' }"
      @click="filter = 'all'"
      @keydown.enter="filter = 'all'"
      @keydown.space.prevent="filter = 'all'"
      tabindex="0"
      role="tab"
      :aria-selected="filter === 'all'"
    >
      {{ t('exams.all') }}
    </button>
    <button
      v-for="state in states"
      :key="state"
      class="filter-pill"
      :class="{ active: filter === state }"
      :style="{ '--pill-color': examStateColor(state) }"
      @click="filter = state"
      @keydown.enter="filter = state"
      @keydown.space.prevent="filter = state"
      tabindex="0"
      role="tab"
      :aria-selected="filter === state"
    >
      {{ examStateTranslated(state) }}
    </button>
  </div>
</template>

<style scoped>
.filter-pills {
  display: flex;
  gap: var(--space-2);
  margin-bottom: var(--space-6);
}

.filter-pill {
  padding: var(--space-2) var(--space-4);
  border-radius: var(--radius-pill);
  font-size: 0.85rem;
  font-weight: 600;
  border: none;
  background: var(--bg-card);
  color: var(--text-secondary);
  cursor: pointer;
  box-shadow: inset 0 0 0 2px transparent;
  transition:
    color 0.2s ease,
    background-color 0.2s ease,
    box-shadow 0.2s ease;
}

.filter-pill:hover {
  background: var(--border-default);
  color: var(--text-primary);
}

.filter-pill:focus-visible {
  outline: 2px solid var(--primary);
  outline-offset: 2px;
}

.filter-pill.active {
  box-shadow: inset 0 0 0 2px var(--pill-color, var(--primary));
  color: var(--pill-color, var(--primary));
  background: transparent;
}
</style>
