import type { Admin } from '../../shared/session/index.ts'
import type { AdminAccess } from './api.ts'

// What the row of an administrator says they manage.
export function accessText(admin: Pick<Admin, 'all_domains' | 'domains'>): string {
  if (admin.all_domains) return 'Manages the whole server'
  if (admin.domains.length === 0) return 'Manages no domain at the moment'
  return `Manages ${listText(admin.domains)}`
}

function listText(values: string[]): string {
  if (values.length <= 1) return values.join('')
  return `${values.slice(0, -1).join(', ')} and ${values[values.length - 1]}`
}

// What is wrong with the choice, or null.
export function accessProblem(access: AdminAccess): string | null {
  if (!access.all_domains && access.domains.length === 0) return 'Choose at least one domain, or let them manage the whole server.'
  return null
}

export function toggleDomain(domains: string[], domain: string, on: boolean): string[] {
  const rest = domains.filter((name) => name !== domain)
  return on ? [...rest, domain].sort() : rest
}
