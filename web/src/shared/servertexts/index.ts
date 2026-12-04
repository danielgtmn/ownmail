import type { MessageDescriptor } from 'react-intl'
import { t } from '../i18n/index.ts'

export { API_ERRORS } from './api.ts'
export { ACCOUNT_ERRORS } from './account.ts'

// Texts the server sends carry a stable code and named values besides their English text (internal/textcode). The
// web words a code it knows in the person's language; for one it doesn't know (a newer server), the English text
// stays.

/** The named values of an answer, only those that are strings (the answer is untrusted). */
export function paramsOf(value: unknown): Record<string, string> {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return {}
  return Object.fromEntries(Object.entries(value).filter((e): e is [string, string] => typeof e[1] === 'string'))
}

/**
 * serverText words code with params from messages, or returns fallback (the server's English text) for a code that
 * isn't there. A code with variants (backup_target with its "problem") is looked up as "code.variant".
 */
export function serverText(
  messages: Record<string, MessageDescriptor>,
  code: string,
  params: Record<string, string>,
  fallback: string,
): string {
  const variant = params.problem ? `${code}.${params.problem}` : ''
  const key = variant && Object.hasOwn(messages, variant) ? variant : code
  if (!code || !Object.hasOwn(messages, key)) return fallback
  return t(messages[key], params)
}
