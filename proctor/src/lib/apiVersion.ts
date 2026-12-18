interface ApiVersion {
  stack: number
  level: number
}

export const MIN_API_VERSION: ApiVersion = { stack: 0, level: 0 }
export const CURRENT_API_VERSION: ApiVersion = { stack: 0, level: 1 }
export const LEGACY_API_VERSION: ApiVersion = { stack: 0, level: 0 }

const API_VERSION_PATTERN = /^(?<stack>\d+)\.(?<level>\d+)$/

function parseApiVersion(raw: string): ApiVersion | null {
  const groups = API_VERSION_PATTERN.exec(raw)?.groups
  if (!groups?.stack || !groups.level) return null
  return { stack: Number(groups.stack), level: Number(groups.level) }
}

export function formatApiVersion({ stack, level }: ApiVersion): string {
  return `${stack}.${level}`
}

export function isCompatibleWithServer(serverMinRaw: string, serverCurrentRaw: string): boolean {
  const serverMin = parseApiVersion(serverMinRaw)
  const serverCurrent = parseApiVersion(serverCurrentRaw)
  if (!serverMin || !serverCurrent) return false
  const sharesStack =
    serverMin.stack === CURRENT_API_VERSION.stack &&
    serverCurrent.stack === CURRENT_API_VERSION.stack
  const highestSharedLevel = Math.min(CURRENT_API_VERSION.level, serverCurrent.level)
  const lowestSharedLevel = Math.max(MIN_API_VERSION.level, serverMin.level)
  return sharesStack && lowestSharedLevel <= highestSharedLevel
}
