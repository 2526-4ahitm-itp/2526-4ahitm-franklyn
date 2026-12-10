import type { MaybeRefOrGetter } from 'vue'
import { useQuery, type UseQueryReturn } from '@pinia/colada'
import { executeQuery, type NormalizedError } from './graphql'

export interface ServerInfo {
  version: string
}

const SERVER_INFO_QUERY = /* GraphQL */ `
  query ServerInfo {
    serverInfo {
      version
    }
  }
`

export function useServerInfo(
  enabled: MaybeRefOrGetter<boolean> = true,
): UseQueryReturn<ServerInfo, NormalizedError> {
  return useQuery<ServerInfo, NormalizedError>({
    key: ['serverInfo'],
    enabled,
    query: async () => {
      const data = await executeQuery<{ serverInfo: ServerInfo }>(SERVER_INFO_QUERY)
      return data.serverInfo
    },
  })
}
