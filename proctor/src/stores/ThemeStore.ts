import { defineStore } from 'pinia'
import { ref } from 'vue'
import { SettingsTheme } from '@/proto/franklyn/common/v1/common_pb'

export const useThemeStore = defineStore(
  'theme',
  () => {
    const theme = ref<SettingsTheme>(SettingsTheme.SYSTEM_UNSPECIFIED)

    function setTheme(newTheme: SettingsTheme) {
      theme.value = newTheme
    }

    return { theme, setTheme }
  },
  {
    persist: true,
  },
)
