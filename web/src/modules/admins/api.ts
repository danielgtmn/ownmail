import { encodeSegment, request } from '../../shared/api/index.ts'
import type { Admin } from '../../shared/session/index.ts'

export const adminsKey = ['admins'] as const

export async function listAdmins(): Promise<Admin[]> {
  return (await request<Admin[] | null>('/admins')) ?? []
}

// What an administrator manages: the whole server, or only the domains listed.
export type AdminAccess = { all_domains: boolean; domains: string[] }

export const createAdmin = (email: string, password: string, access: AdminAccess) =>
  request<Admin>('/admins', { method: 'POST', body: { email, password, ...access } })

export const setAdminAccess = (id: string, access: AdminAccess) =>
  request<Admin>(`/admins/${encodeSegment(id)}/access`, { method: 'PUT', body: access })

// Turns the mails about problems on or off for the signed-in administrator.
export const setNotices = (on: boolean) => request<Admin>('/session/notices', { method: 'PUT', body: { on } })

export const deleteAdmin = (id: string) => request<void>(`/admins/${encodeSegment(id)}`, { method: 'DELETE' })

// The domains to choose from, loaded here: modules never import from each other.
export const domainChoicesKey = ['admins', 'domain-choices'] as const

export async function listDomainNames(): Promise<string[]> {
  const list = (await request<{ domain: string }[] | null>('/mail/domains')) ?? []
  return list.map((domain) => domain.domain)
}
