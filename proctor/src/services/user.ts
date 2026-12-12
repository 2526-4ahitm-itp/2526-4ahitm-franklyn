import { computed, type ComputedRef } from 'vue'
import {
  useMutation,
  useQuery,
  useQueryCache,
  type UseMutationReturn,
  type UseQueryReturn,
} from '@pinia/colada'
import type { MessageInitShape } from '@bufbuild/protobuf'
import { UserService } from '@/proto/franklyn/user/v1/user_pb'
import {
  SettingsService,
  type SetSettingsRequestSchema,
} from '@/proto/franklyn/settings/v1/settings_pb'
import type { Settings, User } from '@/proto/franklyn/common/v1/common_pb'
import { required, rpcClient } from './rpc'
import { useKeycloakStore } from '@/stores/KeycloakStore'

const USER_KEY = ['user'] as const
const SETTINGS_KEY = ['settings'] as const

const userClient = rpcClient(UserService)
const settingsClient = rpcClient(SettingsService)

export type UpdateSettingsInput = MessageInitShape<typeof SetSettingsRequestSchema>

export function useCurrentUser(): UseQueryReturn<User> {
  return useQuery({
    key: USER_KEY,
    query: async () => required((await userClient.getMe({})).user, 'user'),
  })
}

export function useSettings(): UseQueryReturn<Settings> {
  return useQuery({
    key: SETTINGS_KEY,
    query: async () => required((await settingsClient.getSettings({})).settings, 'settings'),
  })
}

export function useUpdateSettings(): UseMutationReturn<Settings, UpdateSettingsInput, Error> {
  const queryCache = useQueryCache()
  return useMutation({
    mutation: async (input: UpdateSettingsInput) =>
      required((await settingsClient.setSettings(input)).settings, 'settings'),
    onSuccess: (settings) => queryCache.setQueryData(SETTINGS_KEY, settings),
  })
}

export interface Roles {
  isAdmin: ComputedRef<boolean>
  isTeacher: ComputedRef<boolean>
}

export function useRoles(): Roles {
  const kc = useKeycloakStore()
  const isAdmin = computed(() => kc.keycloak.realmAccess?.roles.includes('franklyn-admin') ?? false)
  const isTeacher = computed(
    () => kc.keycloak.tokenParsed?.distinguished_name?.includes('OU=Teacher') ?? false,
  )
  return {
    isAdmin,
    isTeacher,
  }
}
