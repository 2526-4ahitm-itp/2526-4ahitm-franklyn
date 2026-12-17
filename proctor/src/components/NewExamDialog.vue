<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import UiDialog from './ui/Dialog.vue'
import UiButton from './ui/Button.vue'
import UiTextField from './ui/TextField.vue'
import type { FieldErrors } from '@/services/rpc'

defineOptions({
  name: 'NewExamDialog',
})

interface Props {
  error?: string
  fieldErrors?: FieldErrors
}

const props = withDefaults(defineProps<Props>(), {
  error: '',
  fieldErrors: () => ({}),
})

const scheduleErrors = computed(() =>
  [props.fieldErrors.start_time, props.fieldErrors.end_time].filter(Boolean),
)

const open = defineModel<boolean>('open', { required: true })

const emit = defineEmits<{
  (e: 'submit', payload: { title: string; date: string; startTime: string; endTime: string }): void
}>()

const { t } = useI18n()

const titleVal = ref('')
const dateVal = ref('')
const startTimeVal = ref('')
const endTimeVal = ref('')

watch(
  open,
  (isOpen) => {
    if (isOpen) {
      titleVal.value = ''
      dateVal.value = ''
      startTimeVal.value = ''
      endTimeVal.value = ''
    }
  },
  { immediate: true },
)

function handleSubmit() {
  if (!titleVal.value.trim() || !dateVal.value || !startTimeVal.value || !endTimeVal.value) {
    return
  }

  emit('submit', {
    title: titleVal.value,
    date: dateVal.value,
    startTime: startTimeVal.value,
    endTime: endTimeVal.value,
  })
}
</script>

<template>
  <UiDialog v-model:open="open" :title="t('exams.wizard.new')">
    <form class="form-body" @submit.prevent="handleSubmit">
      <UiTextField
        id="examTitle"
        v-model="titleVal"
        :label="t('exams.wizard.title')"
        :error="fieldErrors.title"
        required
      />
      <UiTextField
        id="examDate"
        v-model="dateVal"
        type="date"
        :label="t('exams.wizard.date')"
        :invalid="scheduleErrors.length > 0"
        required
      />
      <div class="form-row">
        <UiTextField
          id="examStartTime"
          v-model="startTimeVal"
          type="time"
          :label="t('exams.wizard.start_time')"
          :invalid="scheduleErrors.length > 0"
          required
        />
        <UiTextField
          id="examEndTime"
          v-model="endTimeVal"
          type="time"
          :label="t('exams.wizard.end_time')"
          :invalid="scheduleErrors.length > 0"
          required
        />
      </div>
      <p v-for="scheduleError in scheduleErrors" :key="scheduleError" class="form-error">
        {{ scheduleError }}
      </p>
      <p v-if="error" class="form-error">{{ error }}</p>
      <div class="modal-actions">
        <UiButton variant="secondary" @click="open = false">
          {{ t('exams.wizard.cancel') }}
        </UiButton>
        <UiButton
          variant="primary"
          type="submit"
          :disabled="!titleVal.trim() || !dateVal || !startTimeVal || !endTimeVal"
        >
          {{ t('exams.wizard.create') }}
        </UiButton>
      </div>
    </form>
  </UiDialog>
</template>

<style scoped>
.form-body {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.form-row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--space-3);
}

.form-error {
  margin: 0;
  white-space: pre-line;
  font-size: 0.85rem;
  color: var(--error);
}

.modal-actions {
  display: flex;
  gap: var(--space-2);
  justify-content: flex-end;
}
</style>
