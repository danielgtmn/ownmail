import { request } from '../../shared/api/index.ts'
import { t } from '../../shared/i18n/index.ts'

export type Listener = { name: string; address: string; listening: boolean; error: string }

// What GET /api/mail/status says about the mail service (the settings for mail programs are left out here).
export type ServiceStatus = {
  mail_host: string
  service_set_up: boolean
  reachable: boolean
  in_sync: boolean
  problem: string
  listeners: Listener[]
  certificate_expires: string | null
  queue_length: number
}

export const serviceStatusKey = ['status', 'service'] as const

export async function getServiceStatus(): Promise<ServiceStatus> {
  const data = await request<ServiceStatus>('/mail/status')
  return { ...data, listeners: data.listeners ?? [], problem: data.problem ?? '', queue_length: data.queue_length ?? 0 }
}

const LISTENER_NAMES = (): Record<string, string> => ({
  smtp: t({ defaultMessage: 'Receiving mail from other servers' }),
  submission: t({ defaultMessage: 'Sending from mail programs' }),
  submissions: t({ defaultMessage: 'Sending from mail programs (encrypted)' }),
  imaps: t({ defaultMessage: 'Reading mail in mail programs' }),
  imap: t({ defaultMessage: 'Reading mail in mail programs' }),
  managesieve: t({ defaultMessage: 'Filters from mail programs' }),
  sieve: t({ defaultMessage: 'Filters from mail programs' }),
})

// What a listener is for, in words; its port stays in the address next to it.
export function listenerName(name: string): string {
  return LISTENER_NAMES()[name.toLowerCase()] ?? name
}
