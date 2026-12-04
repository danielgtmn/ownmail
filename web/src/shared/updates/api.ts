import { request } from '../api/index.ts'
import { t } from '../i18n/index.ts'

export type UpdateMethod = 'container' | 'hook' | 'manual'

export type ReleaseInfo = { version: string; notes: string; url: string; published_at: string }

export type UpdateResult = {
  version: string
  from?: string
  // requested: handed over, not started yet; running; done; failed (nothing changed); rolled_back (the old version
  // runs again).
  state: 'requested' | 'running' | 'done' | 'failed' | 'rolled_back'
  message: string
  started_at: string
  finished_at?: string | null
  method: UpdateMethod
}

// What GET /api/updates says.
export type UpdateInfo = {
  version: string
  development: boolean
  check_enabled: boolean
  check_locked: boolean
  checked_at: string | null
  check_error: string
  latest: ReleaseInfo | null
  available: boolean
  method: UpdateMethod
  methods: UpdateMethod[]
  updater_seen: string | null
  updater_running: boolean
  hook_url: string
  hook_token: boolean
  last: UpdateResult | null
  in_progress: boolean
}

export type UpdateSettingsChange = {
  check?: boolean
  method?: UpdateMethod
  hook_url?: string
  // "" removes the token; left out keeps it.
  hook_token?: string
}

function normalize(info: UpdateInfo): UpdateInfo {
  return {
    ...info,
    check_error: info.check_error ?? '',
    methods: info.methods ?? [],
    hook_url: info.hook_url ?? '',
    latest: info.latest ?? null,
    last: info.last ?? null,
  }
}

export async function getUpdates(): Promise<UpdateInfo> {
  return normalize(await request<UpdateInfo>('/updates'))
}

export async function checkForUpdates(): Promise<UpdateInfo> {
  return normalize(await request<UpdateInfo>('/updates/check', { method: 'POST' }))
}

export async function saveUpdateSettings(change: UpdateSettingsChange): Promise<UpdateInfo> {
  return normalize(await request<UpdateInfo>('/updates/settings', { method: 'PUT', body: change }))
}

export async function startUpdate(version: string): Promise<UpdateInfo> {
  return normalize(await request<UpdateInfo>('/updates', { method: 'POST', body: { version } }))
}

/** `getUpdates()`: the version, the newest release and how updates work. */
export const updatesKey = ['updates'] as const

// While an update is under way the page asks every few seconds; otherwise now and then, so the notice appears
// without a reload.
export const updatesQuery = {
  queryKey: updatesKey,
  queryFn: getUpdates,
  refetchInterval: (query: { state: { data?: UpdateInfo } }) => (query.state.data?.in_progress ? 3_000 : 10 * 60_000),
}

export function methodLabel(method: UpdateMethod): string {
  switch (method) {
    case 'container':
      return t({ defaultMessage: 'Update container' })
    case 'hook':
      return t({ defaultMessage: 'Deploy hook' })
  }
  return t({ defaultMessage: 'By hand', description: 'How updates are installed' })
}
