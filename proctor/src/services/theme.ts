import { computed, watch, onMounted, onUnmounted, type ComputedRef } from 'vue'
import { storeToRefs } from 'pinia'
import { useThemeStore } from '@/stores/ThemeStore'
import { useSettings } from '@/services/user'
import { SettingsTheme } from '@/proto/franklyn/common/v1/common_pb'

function applyTheme(theme: SettingsTheme): void {
  const isDark =
    theme === SettingsTheme.DARK ||
    (theme === SettingsTheme.SYSTEM_UNSPECIFIED &&
      window.matchMedia('(prefers-color-scheme: dark)').matches)
  document.documentElement.setAttribute('data-theme', isDark ? 'dark' : 'light')
}

function isSettingsTheme(value: unknown): value is SettingsTheme {
  return typeof value === 'number' && value in SettingsTheme
}

export function initTheme(): void {
  try {
    const persisted = localStorage.getItem('theme')
    const parsed: unknown = persisted ? JSON.parse(persisted) : null
    const theme =
      typeof parsed === 'object' &&
      parsed !== null &&
      'theme' in parsed &&
      isSettingsTheme(parsed.theme)
        ? parsed.theme
        : SettingsTheme.SYSTEM_UNSPECIFIED
    applyTheme(theme)
  } catch (e) {
    console.error('Failed to initialize theme from localStorage:', e)
  }
}

export function useResolvedTheme(): ComputedRef<SettingsTheme> {
  const themeStore = useThemeStore()
  const { theme: localTheme } = storeToRefs(themeStore)
  const { data: settings } = useSettings()

  const resolvedTheme = computed(() => settings.value?.theme ?? localTheme.value)

  watch(resolvedTheme, applyTheme, { immediate: true })

  onMounted(() => {
    const media = window.matchMedia('(prefers-color-scheme: dark)')
    const listener = () => {
      if (resolvedTheme.value === SettingsTheme.SYSTEM_UNSPECIFIED) {
        applyTheme(SettingsTheme.SYSTEM_UNSPECIFIED)
      }
    }
    media.addEventListener('change', listener)
    onUnmounted(() => {
      media.removeEventListener('change', listener)
    })
  })

  return resolvedTheme
}
