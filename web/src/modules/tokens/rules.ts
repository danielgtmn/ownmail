import { formatDateTime } from '../../shared/format/index.ts'
import type { NewToken, Token, TokenAccess } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

/** How long a new token works: a number of days, or never. */
export type TokenExpiry = '30' | '90' | '365' | 'never'

export const EXPIRY_OPTIONS = (): Array<{ value: TokenExpiry; label: string }> => ([
  { value: '30', label: t({ defaultMessage: '{count, plural, one {# day} other {# days}}' }, { count: 30 }) },
  { value: '90', label: t({ defaultMessage: '{count, plural, one {# day} other {# days}}' }, { count: 90 }) },
  { value: '365', label: t({ defaultMessage: '{count, plural, one {# year} other {# years}}' }, { count: 1 }) },
  { value: 'never', label: t({ defaultMessage: 'Never' }) },
])

export const DEFAULT_EXPIRY: TokenExpiry = '90'

/** Where AI programs connect: the administration's address for them on this server. */
export function aiAddress(origin: string): string {
  return `${origin}/api/mcp`
}

export function accessLabel(access: TokenAccess): string {
  return access === 'write' ? t({ defaultMessage: 'Read and change' }) : t({ defaultMessage: 'Read only' })
}

export function lastUsedLabel(token: Pick<Token, 'last_used_at'>): string {
  return token.last_used_at ? t({ defaultMessage: 'Last used {when}' }, { when: formatDateTime(token.last_used_at) }) : t({ defaultMessage: 'Never used' })
}

export function expiryLabel(token: Pick<Token, 'expires_at' | 'expired'>): string {
  if (!token.expires_at) return t({ defaultMessage: 'Never expires' })
  const when = formatDateTime(token.expires_at)
  return token.expired ? t({ defaultMessage: 'Expired {when}' }, { when }) : t({ defaultMessage: 'Expires {when}' }, { when })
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
  if (!name) return { name: t({ defaultMessage: 'Give the token a name so you can recognise it later.' }) }
  if ([...name].length > 64) return { name: t({ defaultMessage: 'Use at most 64 characters.' }) }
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
  return token.may_forward_outside ? t({ defaultMessage: 'May forward mail to outside addresses' }) : t({ defaultMessage: 'Forwards only within this server' })
}
