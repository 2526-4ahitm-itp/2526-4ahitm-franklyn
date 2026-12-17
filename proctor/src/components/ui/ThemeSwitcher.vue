<script setup lang="ts">
import { computed } from 'vue'
import { storeToRefs } from 'pinia'
import { useThemeStore } from '@/stores/ThemeStore'
import { SettingsTheme } from '@/proto/franklyn/common/v1/common_pb'
import DropdownSelect, { type DropdownItem } from './DropdownSelect.vue'
import { useI18n } from 'vue-i18n'

const themeStore = useThemeStore()
const { theme } = storeToRefs(themeStore)
const { setTheme } = themeStore
const { t } = useI18n()

const emit = defineEmits<{
  (e: 'change', theme: SettingsTheme): void
}>()

const themeItems = computed<DropdownItem<SettingsTheme>[]>(() => [
  { value: SettingsTheme.LIGHT, label: t('settings.light'), icon: 'bi bi-sun' },
  { value: SettingsTheme.DARK, label: t('settings.dark'), icon: 'bi bi-moon' },
  { value: SettingsTheme.SYSTEM_UNSPECIFIED, label: t('settings.system'), icon: 'bi bi-display' },
])

const selectedTheme = computed<SettingsTheme>({
  get: () => theme.value,
  set: (newTheme) => {
    setTheme(newTheme)
    emit('change', newTheme)
  },
})
</script>

<template>
  <DropdownSelect
    v-model="selectedTheme"
    :items="themeItems"
    :aria-label="t('settings.appearance')"
  />
</template>
