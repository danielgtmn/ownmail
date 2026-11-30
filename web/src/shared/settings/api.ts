import { request } from '../api/index.ts'

export type DetectedAddress = { ip: string; public: boolean }

export type ServerSettings = {
  mail_host: string
  mail_host_locked: boolean
  postmaster_address: string
  // The public addresses the mail server's name should point to; detected_ips those the server found itself.
  server_ips: string[]
  server_ips_locked: boolean
  detected_ips: DetectedAddress[]
  acme_email: string
  acme_email_locked: boolean
  // How the mail server gets its certificate: acme (issued automatically), internal (its own) or files.
  tls_mode: string
  // Lists with a key come back hidden, like "••••.zen.dq.spamhaus.net"; sending them back unchanged keeps the key.
  mail_blocklists: string[]
  mail_blocklists_default: boolean
  mail_junk_score: number
  mail_greylisting: boolean
}

export type SettingsChange = {
  mail_host?: string
  postmaster_address?: string
  server_ips?: string[]
  acme_email?: string
  mail_blocklists?: string[]
  mail_blocklists_default?: boolean
  mail_junk_score?: number
  mail_greylisting?: boolean
}

function normalize(settings: ServerSettings): ServerSettings {
  return {
    ...settings,
    mail_host: settings.mail_host ?? '',
    mail_host_locked: settings.mail_host_locked ?? false,
    postmaster_address: settings.postmaster_address ?? '',
    server_ips: settings.server_ips ?? [],
    server_ips_locked: settings.server_ips_locked ?? false,
    detected_ips: settings.detected_ips ?? [],
    acme_email: settings.acme_email ?? '',
    acme_email_locked: settings.acme_email_locked ?? false,
    tls_mode: settings.tls_mode ?? '',
    mail_blocklists: settings.mail_blocklists ?? [],
    mail_blocklists_default: settings.mail_blocklists_default ?? true,
    mail_junk_score: settings.mail_junk_score ?? 5,
    mail_greylisting: settings.mail_greylisting ?? false,
  }
}

export async function getSettings(): Promise<ServerSettings> {
  return normalize(await request<ServerSettings>('/settings'))
}

export async function updateSettings(change: SettingsChange): Promise<ServerSettings> {
  return normalize(await request<ServerSettings>('/settings', { method: 'PUT', body: change }))
}
