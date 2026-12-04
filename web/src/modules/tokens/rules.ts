import { formatDateTime } from '../../shared/format/index.ts'
import type { NewToken, Token, TokenAccess } from './types.ts'

/** How long a new token works: a number of days, or never. */
export type TokenExpiry = '30' | '90' | '365' | 'never'

export const EXPIRY_OPTIONS: Array<{ value: TokenExpiry; label: string }> = [
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
  { value: '365', label: '1 year' },
  { value: 'never', label: 'Never' },
]

export const DEFAULT_EXPIRY: TokenExpiry = '90'

/** Where AI programs connect: the administration's address for them on this server. */
export function aiAddress(origin: string): string {
  return `${origin}/api/mcp`
}

export function accessLabel(access: TokenAccess): string {
  return access === 'write' ? 'Read and change' : 'Read only'
}

export function lastUsedLabel(token: Pick<Token, 'last_used_at'>): string {
  return token.last_used_at ? `Last used ${formatDateTime(token.last_used_at)}` : 'Never used'
}

export function expiryLabel(token: Pick<Token, 'expires_at' | 'expired'>): string {
  if (!token.expires_at) return 'Never expires'
  const when = formatDateTime(token.expires_at)
  return token.expired ? `Expired ${when}` : `Expires ${when}`
}

export type TokenDraft = {
  name: string
  access: TokenAccess
  expiry: TokenExpiry
  // Only counts with write access.
  forwardOutside?: boolean
}

export type TokenDraftErrors = { name?: string }

export function validateTokenDraft(draft: TokenDraft): TokenDraftErrors {
  const name = draft.name.trim()
  if (!name) return { name: 'Give the token a name so you can recognise it later.' }
  if ([...name].length > 64) return { name: 'Use at most 64 characters.' }
  return {}
}

export function toNewToken(draft: TokenDraft): NewToken {
  return {
    name: draft.name.trim(),
    access: draft.access,
    expires_in_days: draft.expiry === 'never' ? null : Number(draft.expiry),
    may_forward_outside: draft.access === 'write' && draft.forwardOutside === true,
  }
}

/** Whether a token with write access may send mail on to outside addresses; nothing for read-only tokens. */
export function forwardingLabel(token: Pick<Token, 'access' | 'may_forward_outside'>): string | null {
  if (token.access !== 'write') return null
  return token.may_forward_outside ? 'May forward mail to outside addresses' : 'Forwards only within this server'
}
