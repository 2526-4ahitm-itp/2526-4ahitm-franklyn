import type { MaybeRefOrGetter } from 'vue'
import { useQuery, type UseQueryReturn } from '@pinia/colada'
import { executeQuery, type NormalizedError } from './graphql'

export interface ServerInfo {
  version: string
  minApiVersion: string
  apiVersion: string
}

const SERVER_INFO_QUERY = /* GraphQL */ `
  query ServerInfo {
    serverInfo {
      version
      minApiVersion
      apiVersion
    }
  }
`

export async function fetchServerInfo(): Promise<ServerInfo> {
  const data = await executeQuery<{ serverInfo: ServerInfo }>(SERVER_INFO_QUERY)
  return data.serverInfo
}

export function useServerInfo(
  enabled: MaybeRefOrGetter<boolean> = true,
): UseQueryReturn<ServerInfo, NormalizedError> {
  return useQuery<ServerInfo, NormalizedError>({
    key: ['serverInfo'],
    enabled,
    query: fetchServerInfo,
  })
}
