/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_KCLK_URL: string
  readonly VITE_KCLK_REALM: string
  readonly VITE_KCLK_CLIENT_ID: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}

type ChangelogComponent = 'sentinel' | 'proctor' | 'server'

type ChangelogEntry = string | { description: string; pr?: number }

type ChangelogSection = {
  summary?: string,
} & Record<string, ChangelogEntry[] | string | undefined>
type Changelog = Record<string, { lts?: boolean; article?: boolean } & Partial<Record<ChangelogComponent, ChangelogSection>>>

// Injected at build time by Vite's `define` (see vite.config.ts).
// eslint-disable-next-line @typescript-eslint/naming-convention
declare const __APP_VERSION__: string
// eslint-disable-next-line @typescript-eslint/naming-convention
declare const __APP_CHANGELOG__: Changelog
