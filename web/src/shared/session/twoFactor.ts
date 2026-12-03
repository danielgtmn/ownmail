import { ApiError, request } from '../api/index.ts'
import { endSession, updateOwnAdmin } from './store.ts'

// Two-factor sign-in of the signed-in admin: after the password, a code from an authenticator app or one of
// the backup codes.

export type TwoFactorStatus = {
  enabled: boolean
  backup_codes_left: number
}

export type TwoFactorSetup = {
  // The key to type into the app by hand.
  secret: string
  // The link the app reads from the QR code.
  uri: string
  // The QR code, one string per row, "1" for a dark square.
  qr: string[]
}

export const twoFactorKey = ['session', 'two-factor'] as const

// A wrong code is answered with 401 like an ended session; only the latter signs the admin out here.
async function call<T>(path: string, method = 'GET', body?: unknown): Promise<T> {
  try {
    return await request<T>('/session/two-factor' + path, { method, body, silentUnauthorized: true })
  } catch (error) {
    if (error instanceof ApiError && error.status === 401 && error.code !== 'invalid_code') endSession()
    throw error
  }
}

export function twoFactorStatus(): Promise<TwoFactorStatus> {
  return call<TwoFactorStatus>('')
}

export function startTwoFactor(): Promise<TwoFactorSetup> {
  return call<TwoFactorSetup>('/setup', 'POST')
}

export async function enableTwoFactor(code: string): Promise<string[]> {
  const { backup_codes } = await call<{ backup_codes: string[] }>('/enable', 'POST', { code })
  updateOwnAdmin({ two_factor: true })
  return backup_codes
}

export async function disableTwoFactor(code: string): Promise<void> {
  await call<void>('/disable', 'POST', { code })
  updateOwnAdmin({ two_factor: false })
}

export async function newBackupCodes(code: string): Promise<string[]> {
  const { backup_codes } = await call<{ backup_codes: string[] }>('/backup-codes', 'POST', { code })
  return backup_codes
}
