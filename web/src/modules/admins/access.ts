import type { Admin } from '../../shared/session/index.ts'
import type { AdminAccess } from './api.ts'
import { currentIntl, t } from '../../shared/i18n/index.ts'

// What the row of an administrator says they manage.
export function accessText(admin: Pick<Admin, 'all_domains' | 'domains'>): string {
  if (admin.all_domains) return t({ defaultMessage: 'Manages the whole server' })
  if (admin.domains.length === 0) return t({ defaultMessage: 'Manages no domain at the moment' })
  return t({ defaultMessage: 'Manages {domains}' }, { domains: currentIntl().formatList(admin.domains, { type: 'conjunction' }) })
}

// What is wrong with the choice, or null.
export function accessProblem(access: AdminAccess): string | null {
  if (!access.all_domains && access.domains.length === 0) return t({ defaultMessage: 'Choose at least one domain, or let them manage the whole server.' })
  return null
}

export function toggleDomain(domains: string[], domain: string, on: boolean): string[] {
  const rest = domains.filter((name) => name !== domain)
  return on ? [...rest, domain].sort() : rest
}
