import { encodeSegment, request } from '../../shared/api/index.ts'
import type { Admin } from '../../shared/session/index.ts'

export const adminsKey = ['admins'] as const

export async function listAdmins(): Promise<Admin[]> {
  return (await request<Admin[] | null>('/admins')) ?? []
}

export const createAdmin = (email: string, password: string) =>
  request<Admin>('/admins', { method: 'POST', body: { email, password } })

export const deleteAdmin = (id: string) => request<void>(`/admins/${encodeSegment(id)}`, { method: 'DELETE' })
