import { formatBytes } from './rules.ts'
import type { MailboxBackup, MailRestore } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

export const RESTORE_FOLDER_MAX = 100
// Folders from the backup go below the new folder, within 255 bytes in all.
const RESTORE_FOLDER_MAX_BYTES = 200

// The new folder is named after today's date in the person's own time zone.
export function defaultRestoreFolder(now: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0')
  return t(
    {
      defaultMessage: 'Restored {date}',
      description: 'Name of a new folder; date is like 2026-12-24',
    },
    {
      date: `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`,
    },
  )
}

export function validateRestoreFolder(name: string): string | null {
  const value = name.trim()
  if (!value) return t({ defaultMessage: 'Enter a name for the new folder.' })
  if (value.includes('/')) return t({ defaultMessage: 'The name can’t contain “/”.' })
  if (/[*%]/.test(value) || [...value].some((c) => c.charCodeAt(0) < 0x20 || c.charCodeAt(0) === 0x7f)) {
    return t({ defaultMessage: 'The name can’t contain “*”, “%” or control characters.' })
  }
  if (value.toUpperCase() === 'INBOX') return t({ defaultMessage: 'Choose another name than INBOX.' })
  if ([...value].length > RESTORE_FOLDER_MAX) return t({ defaultMessage: 'Use at most {RESTORE_FOLDER_MAX} characters.' }, { RESTORE_FOLDER_MAX })
  if (new TextEncoder().encode(value).length > RESTORE_FOLDER_MAX_BYTES) return t({ defaultMessage: 'Use a shorter name.' })

  return null
}

export function restoreActive(restore: Pick<MailRestore, 'finished_at'> | null): boolean {
  return restore !== null && !restore.finished_at
}

type Tone = 'positive' | 'neutral' | 'warning'

export function restoreState(restore: Pick<MailRestore, 'state' | 'folder'>): {
  label: string
  tone: Tone
} {
  switch (restore.state) {
    case 'fetching':
      return { label: t({ defaultMessage: 'Fetching from the backup' }), tone: 'neutral' }
    case 'handover':
      return { label: t({ defaultMessage: 'Handing over to the mail server' }), tone: 'neutral' }
    case 'importing':
      return { label: t({ defaultMessage: 'Putting the mail back' }), tone: 'neutral' }
    case 'done':
      return { label: t({ defaultMessage: 'Restored' }), tone: 'positive' }
    case 'failed':
      return { label: t({ defaultMessage: 'Failed' }), tone: 'warning' }
    case 'cancelled':
      return { label: t({ defaultMessage: 'Cancelled' }), tone: 'neutral' }
  }
  return { label: restore.state, tone: 'neutral' }
}

export function restoreSentence(r: MailRestore): string {
  switch (r.state) {
    case 'fetching':
      return r.fetched
        ? t({ defaultMessage: '{count, plural, one {# message} other {# messages}} fetched ({size}).' }, { count: r.fetched, size: formatBytes(r.fetched_bytes) })
        : t({ defaultMessage: 'Reading the backup…' })
    case 'handover':
      return t({ defaultMessage: '{done} of {size} handed over.' }, { done: formatBytes(r.sent), size: formatBytes(r.size) })
    case 'importing':
      return r.messages
        ? t({ defaultMessage: '{done, number} of {count, plural, one {# message} other {# messages}} put into “{folder}”.' }, { done: r.copied + r.skipped + r.failed, count: r.messages, folder: r.folder })
        : t({ defaultMessage: 'The mail server is reading the mail.' })
  }
  const parts: string[] = []
  if (r.copied || r.state === 'done') parts.push(t({ defaultMessage: '{count, plural, one {# message} other {# messages}} put into “{folder}”' }, { count: r.copied, folder: r.folder }))
  if (r.skipped) parts.push(t({ defaultMessage: '{count, number} already there' }, { count: r.skipped }))
  if (r.failed) parts.push(t({ defaultMessage: '{count, number} could not be restored' }, { count: r.failed }))
  return parts.length ? `${parts.join(' · ')}.` : ''
}

// restoreShare is how far a restore got (0 to 100), or null while unknown.
export function restoreShare(r: MailRestore): number | null {
  if (r.state === 'handover' && r.size > 0) return Math.min(100, Math.round((r.sent / r.size) * 100))
  if (r.state === 'importing' && r.messages > 0) {
    return Math.min(100, Math.round(((r.copied + r.skipped + r.failed) / r.messages) * 100))
  }
  return null
}

// Where a backup comes from, under its date: the place when there are several, and whether
// another server made it.
export function backupSource(backup: MailboxBackup, several: boolean): string {
  const parts: string[] = []
  if (several) parts.push(backup.target_name)
  if (backup.other_server) parts.push(t({ defaultMessage: "From another server's backups" }))
  return parts.join(' · ')
}
