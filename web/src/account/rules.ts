import { validatePasswordPair } from '../shared/session/validation.ts'
import type { AppPassword, ClientSettings, Collection, ImportResult, MailboxAccess, Me } from './api.ts'
import { currentIntl, t } from '../shared/i18n/index.ts'

// The same limits as the mail server's (internal/mail/config, internal/passwd).
export const NAME_MAX = 64

const ADDRESS = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

export function validateAddress(value: string): string | null {
  const address = value.trim()
  if (!address) return t({ defaultMessage: 'Enter your e-mail address.' })
  if (!ADDRESS.test(address)) return t({ defaultMessage: 'Enter your whole e-mail address, like anna@example.com.' })
  return null
}

// One line, at most 64 characters, none of < > " (they would break the sender line). Empty removes the name.
export function validateDisplayName(value: string): string | null {
  const name = value.trim()
  if (/[\r\n]/.test(name)) return t({ defaultMessage: 'Use a single line.' })
  if ([...name].length > NAME_MAX) return t({ defaultMessage: 'Use at most {count} characters.' }, { count: NAME_MAX })
  if (/[<>"]/.test(name)) return t({ defaultMessage: 'Leave out < > and ".' })
  return null
}

export function validateAppPasswordName(value: string): string | null {
  const name = value.trim()
  if (!name) return t({ defaultMessage: 'Enter the device or program, for example "Phone".' })
  if ([...name].length > NAME_MAX) return t({ defaultMessage: 'Use at most {count} characters.' }, { count: NAME_MAX })
  if (/[<>"\r\n]/.test(name)) return t({ defaultMessage: 'Use a single line without < > and ".' })
  return null
}

// Passwords of the form of an app password would only ever be checked as one.
const APP_PASSWORD = /^op_[a-z2-7]{16}_[a-z2-7]{32}$/

export function looksLikeAppPassword(value: string): boolean {
  return APP_PASSWORD.test(value)
}

const GB = 1024 ** 3
const MB = 1024 ** 2

function trim(value: number, digits: number): string {
  return currentIntl().formatNumber(value, { maximumFractionDigits: digits })
}

export function formatBytes(bytes: number): string {
  if (bytes >= GB) return t({ defaultMessage: '{value} GB' }, { value: trim(bytes / GB, bytes >= 10 * GB ? 0 : 1) })
  if (bytes >= MB) return t({ defaultMessage: '{value} MB' }, { value: trim(bytes / MB, bytes >= 10 * MB ? 0 : 1) })
  if (bytes === 0) return t({ defaultMessage: '{value} MB' }, { value: '0' })
  if (bytes >= 1024) return t({ defaultMessage: '{value} KB' }, { value: trim(bytes / 1024, 0) })
  return t({ defaultMessage: '{count, plural, one {# byte} other {# bytes}}' }, { count: bytes })
}

export function usageText(me: Pick<Me, 'used_bytes' | 'quota_bytes'>): string {
  const used = formatBytes(me.used_bytes)
  return me.quota_bytes > 0 ? t({ defaultMessage: '{used} of {limit} used' }, { used, limit: formatBytes(me.quota_bytes) }) : t({ defaultMessage: '{used} used, no storage limit' }, { used })
}

// Share of the storage limit in use, 0 to 1; null without a limit.
export function usageShare(me: Pick<Me, 'used_bytes' | 'quota_bytes'>): number | null {
  if (me.quota_bytes <= 0) return null
  return Math.min(1, me.used_bytes / me.quota_bytes)
}

// What the person should know when their mailbox is full or nearly full (the server's mark, 90 % of the
// quota); null otherwise and without a quota.
export function storageNotice(me: Pick<Me, 'used_bytes' | 'quota_bytes' | 'nearly_full'>): string | null {
  if (me.quota_bytes <= 0) return null
  if (me.used_bytes >= me.quota_bytes)
    return t({ defaultMessage: 'Your mailbox is full. New mail to you is refused and goes back to the sender until you make room: delete mail you no longer need and empty the trash.' })
  if (me.nearly_full)
    return t({ defaultMessage: 'Your mailbox is nearly full. Once it is full, new mail to you is refused and goes back to the sender. Delete mail you no longer need and empty the trash to make room.' })
  return null
}

export function messagesText(count: number): string {
  return t({ defaultMessage: '{count, plural, one {# message} other {# messages}}' }, { count })
}

// "Last used 25 Nov 2026, 10:00 from 203.0.113.0/24", or when it wasn't used as far as the server remembers.
export function appPasswordUse(
  app: Pick<AppPassword, 'created_at' | 'last_used_at' | 'last_used_network'>,
  knownDays: number,
  formatDateTime: (value: string) => string,
  now: Date = new Date(),
): string {
  if (app.last_used_at) {
    const when = formatDateTime(app.last_used_at)
    return app.last_used_network
      ? t({ defaultMessage: 'Last used {when} from {network}' }, { when, network: app.last_used_network })
      : t({ defaultMessage: 'Last used {when}' }, { when })
  }
  const created = new Date(app.created_at).getTime()
  if (Number.isFinite(created) && now.getTime() - created > knownDays * 24 * 3600 * 1000) {
    return t({ defaultMessage: 'Not used in the last {count, plural, one {day} other {# days}}' }, { count: knownDays })
  }
  return t({ defaultMessage: 'Not used yet' })
}

export type ClientRow = { label: string; value: string; copy?: boolean }

export function clientRows(client: ClientSettings, address: string, appPasswordsOnly: boolean): ClientRow[] {
  return [
    { label: t({ defaultMessage: 'Server (incoming and outgoing)' }), value: client.server, copy: true },
    { label: t({ defaultMessage: 'User name' }), value: client.user_name_is_address ? address : t({ defaultMessage: 'The mailbox name' }), copy: true },
    {
      label: t({ defaultMessage: 'Password' }),
      value: appPasswordsOnly ? t({ defaultMessage: 'An app password' }) : t({ defaultMessage: 'Your mailbox password, or better an app password' }),
    },
    { label: t({ defaultMessage: 'Incoming mail (IMAP)' }), value: t({ defaultMessage: 'Port {port}, SSL/TLS' }, { port: client.imap_port }) },
    {
      label: t({ defaultMessage: 'Outgoing mail (SMTP)' }),
      value: t({ defaultMessage: 'Port {smtp_port}, SSL/TLS, or port {smtp_starttls_port}, STARTTLS' }, { smtp_port: client.smtp_port, smtp_starttls_port: client.smtp_starttls_port }),
    },
  ]
}

// The settings calendar and contacts programs need, if the server offers calendars and contacts.
export function calendarRows(client: ClientSettings, address: string, appPasswordsOnly: boolean): ClientRow[] {
  if (!client.dav_url) return []
  return [
    { label: t({ defaultMessage: 'Server address' }), value: client.dav_url, copy: true },
    { label: t({ defaultMessage: 'User name' }), value: address, copy: true },
    {
      label: t({ defaultMessage: 'Password' }),
      value: appPasswordsOnly ? t({ defaultMessage: 'An app password' }) : t({ defaultMessage: 'Your mailbox password, or better an app password' }),
    },
  ]
}

export function entriesText(collection: Pick<Collection, 'kind' | 'objects'>): string {
  const n = collection.objects
  if (collection.kind === 'calendar') return t({ defaultMessage: '{count, plural, one {# entry} other {# entries}}' }, { count: n })
  return t({ defaultMessage: '{count, plural, one {# contact} other {# contacts}}' }, { count: n })
}

// What the page says after a file was imported.
export function importedText(result: ImportResult, kind: Collection['kind']): string {
  const calendar = kind === 'calendar'
  const parts: string[] = []
  if (result.added > 0) {
    parts.push(
      calendar
        ? t({ defaultMessage: '{count, plural, one {# entry added} other {# entries added}}' }, { count: result.added })
        : t({ defaultMessage: '{count, plural, one {# contact added} other {# contacts added}}' }, { count: result.added }),
    )
  }
  if (result.replaced > 0) {
    parts.push(
      calendar
        ? t({ defaultMessage: '{count, plural, one {# entry updated} other {# entries updated}}' }, { count: result.replaced })
        : t({ defaultMessage: '{count, plural, one {# contact updated} other {# contacts updated}}' }, { count: result.replaced }),
    )
  }
  let text =
    parts.length > 0
      ? `${parts.join(', ')}.`
      : calendar
        ? t({ defaultMessage: 'No entries found in the file.' })
        : t({ defaultMessage: 'No contacts found in the file.' })
  if (result.skipped > 0) {
    text +=
      ' ' +
      (calendar
        ? t({ defaultMessage: "{count, plural, one {# entry couldn't be imported.} other {# entries couldn't be imported.}}" }, { count: result.skipped })
        : t({ defaultMessage: "{count, plural, one {# contact couldn't be imported.} other {# contacts couldn't be imported.}}" }, { count: result.skipped }))
  }
  return text[0].toUpperCase() + text.slice(1)
}

// Checks a chosen file before it is uploaded.
export function importFileError(file: Pick<File, 'name' | 'size'>, kind: Collection['kind'], maxBytes: number): string | null {
  const ext = kind === 'calendar' ? '.ics' : '.vcf'
  if (!file.name.toLowerCase().endsWith(ext)) {
    return kind === 'calendar' ? t({ defaultMessage: 'Choose a calendar file ending in .ics.' }) : t({ defaultMessage: 'Choose a contacts file ending in .vcf.' })
  }
  if (file.size > maxBytes) return t({ defaultMessage: 'The file is larger than {size}. Split it into smaller files.' }, { size: formatBytes(maxBytes) })
  if (file.size === 0) return t({ defaultMessage: 'The file is empty.' })
  return null
}

export type PasswordErrors = { current?: string; password?: string; repeat?: string }

// The checks of the password dialog before anything is sent: the same length rules as the administration's.
export function passwordErrors(current: string, password: string, repeat: string): PasswordErrors {
  const errors: PasswordErrors = { ...validatePasswordPair(password, repeat) }
  if (!current) errors.current = t({ defaultMessage: 'Enter your current password.' })
  if (!errors.password && looksLikeAppPassword(password)) {
    errors.password = t({ defaultMessage: 'This looks like an app password. Choose another password.' })
  }
  if (!errors.password && current && password === current) {
    errors.password = t({ defaultMessage: 'Choose a password different from the current one.' })
  }
  return errors
}

export type SignInErrors = { address?: string; password?: string; form?: string }

export function signInErrors(address: string, password: string): SignInErrors {
  const errors: SignInErrors = {}
  const addressError = validateAddress(address)
  if (addressError) errors.address = addressError
  if (!password) errors.password = t({ defaultMessage: 'Enter your password.' })
  return errors
}

// What the page says after the password was changed. A warning from the server (the password was changed, but
// some app passwords are still there) wins over the plain success.
export function passwordChangedNotice(
  revokeAppPasswords: boolean,
  warning: string | undefined,
): { kind: 'success' | 'warning'; text: string } {
  if (warning) return { kind: 'warning', text: warning }
  return {
    kind: 'success',
    text: revokeAppPasswords
      ? t({ defaultMessage: 'Your password was changed and all app passwords were deleted.' })
      : t({ defaultMessage: 'Your password was changed.' }),
  }
}

// Where a mailbox the person may use shows up in mail programs.
export function folderText(access: Pick<MailboxAccess, 'folder'>): string {
  return access.folder
    ? t({ defaultMessage: 'In your mail program: the folder {folder}' }, { folder: access.folder })
    : t({ defaultMessage: 'In your mail program, next to your own mail' })
}

export function accessKindText(access: Pick<MailboxAccess, 'shared'>): string {
  return access.shared ? t({ defaultMessage: 'Shared mailbox' }) : t({ defaultMessage: 'Someone’s own mailbox, shared with you' })
}
