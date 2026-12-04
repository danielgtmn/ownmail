import type { MessageDescriptor } from 'react-intl'
import { currentIntl, t } from '../i18n/index.ts'
import { NOTES } from './notes.ts'

export { API_ERRORS } from './api.ts'
export { ACCOUNT_ERRORS } from './account.ts'
export { NOTES } from './notes.ts'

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

/** Day values (date: YYYY-MM-DD) are shown in the person's language; the rest stay as they came. */
function wordValues(params: Record<string, string>): Record<string, string> {
  const day = /^\d{4}-\d{2}-\d{2}$/.test(params.date ?? '') ? new Date(`${params.date}T00:00:00Z`) : null
  if (!day || Number.isNaN(day.getTime())) return params
  return { ...params, date: currentIntl().formatDate(day, { dateStyle: 'long', timeZone: 'UTC' }) }
}

/**
 * wordsText words a text the server sends in parts (a DNS record's note_words, a health check's detail_words):
 * each part a code with values, read one after the other. When a part is unknown (a newer server) or there are no
 * parts, the server's English text (fallback) stays whole, so a text is never half in one language.
 */
export function wordsText(words: unknown, fallback: string, messages: Record<string, MessageDescriptor> = NOTES): string {
  if (!Array.isArray(words) || words.length === 0) return fallback
  const parts: string[] = []
  for (const part of words as unknown[]) {
    if (!part || typeof part !== 'object' || !('code' in part) || typeof part.code !== 'string') return fallback
    if (!Object.hasOwn(messages, part.code)) return fallback
    parts.push(t(messages[part.code], wordValues(paramsOf('params' in part ? part.params : null))))
  }
  return parts.join(' ')
}
