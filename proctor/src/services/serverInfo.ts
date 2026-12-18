import { readonly, ref, type MaybeRefOrGetter } from 'vue'
import { useQuery, type UseQueryReturn } from '@pinia/colada'
import { CombinedError } from 'villus'
import { executeQuery, isNormalizedError, type NormalizedError } from './graphql'
import { LEGACY_API_VERSION, formatApiVersion } from '@/lib/apiVersion'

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

const LEGACY_SERVER_INFO_QUERY = /* GraphQL */ `
  query ServerInfo {
    serverInfo {
      version
    }
  }
`

const legacyServer = ref(false)

export const isLegacyServer = readonly(legacyServer)

function isUndefinedFieldError(err: unknown): boolean {
  return (
    isNormalizedError(err) &&
    err.raw instanceof CombinedError &&
    (err.raw.graphqlErrors ?? []).some(
      (graphqlError) => graphqlError.extensions.validationErrorType === 'FieldUndefined',
    )
  )
}

async function fetchLegacyServerInfo(): Promise<ServerInfo> {
  const data = await executeQuery<{ serverInfo: Pick<ServerInfo, 'version'> }>(
    LEGACY_SERVER_INFO_QUERY,
  )
  const legacyApiVersion = formatApiVersion(LEGACY_API_VERSION)
  return { ...data.serverInfo, minApiVersion: legacyApiVersion, apiVersion: legacyApiVersion }
}

export async function fetchServerInfo(): Promise<ServerInfo> {
  if (legacyServer.value) return fetchLegacyServerInfo()
  try {
    const data = await executeQuery<{ serverInfo: ServerInfo }>(SERVER_INFO_QUERY)
    return data.serverInfo
  } catch (err) {
    if (!isUndefinedFieldError(err)) throw err
    legacyServer.value = true
    return fetchLegacyServerInfo()
  }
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
