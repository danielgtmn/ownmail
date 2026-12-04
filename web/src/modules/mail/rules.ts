import { addressList } from '../../shared/sharing/rights.ts'
import { uniqueSuggestions, type AddressSuggestion } from '../../shared/ui/addressPicker.ts'
import type {
  MailAlias,
  MailboxForwarding,
  MailboxOutOfOffice,
  MailClientSettings,
  MailDomain,
  Mailbox,
  MailDomainClientHost,
  MailRecord,
  MailTLSReports,
  MailCheckResult,
  MailDeliverability,
  SenderPolicy,
} from './types.ts'

export type Tone = 'positive' | 'neutral' | 'warning'

// ---- the domain ----

export type DomainState = { tone: Tone; label: string; sentence: string }

export function domainState(mail: Pick<MailDomain, 'domain' | 'active' | 'problem'>): DomainState {
  if (mail.active) {
    return { tone: 'positive', label: 'Receives mail', sentence: `Mail for addresses on ${mail.domain} arrives here.` }
  }
  return {
    tone: 'warning',
    label: 'Waiting for its mail records',
    sentence: `Mail for ${mail.domain} is received here once the domain's mail records point to this server. Until then its mailboxes can't send or receive.`,
  }
}

// ---- sizes and limits ----

const GB = 1024 ** 3
const MB = 1024 ** 2

function trimNumber(value: number, digits: number): string {
  return value.toLocaleString('en', { maximumFractionDigits: digits })
}

export function formatBytes(bytes: number): string {
  if (bytes >= GB) return `${trimNumber(bytes / GB, bytes >= 10 * GB ? 0 : 1)} GB`
  if (bytes >= MB) return `${trimNumber(bytes / MB, bytes >= 10 * MB ? 0 : 1)} MB`
  if (bytes === 0) return '0 MB'
  if (bytes >= 1024) return `${trimNumber(bytes / 1024, 0)} KB`
  return `${bytes} bytes`
}

export function usageText(mailbox: Pick<Mailbox, 'quota_bytes' | 'usage'>): string {
  const quota = mailbox.quota_bytes > 0 ? formatBytes(mailbox.quota_bytes) : null
  if (!mailbox.usage) return quota ? `Room for ${quota}` : 'No storage limit'
  const used = formatBytes(mailbox.usage.used_bytes)
  return quota ? `${used} of ${quota} used` : `${used} used, no storage limit`
}

// Share of the quota in use, 0 to 1; null without a quota or usage.
export function usageShare(mailbox: Pick<Mailbox, 'quota_bytes' | 'usage'>): number | null {
  if (!mailbox.usage || mailbox.quota_bytes <= 0) return null
  return Math.min(1, mailbox.usage.used_bytes / mailbox.quota_bytes)
}

export function sendLimitsText(mailbox: Pick<Mailbox, 'send_per_hour' | 'send_per_day'>): string {
  return `Sends up to ${mailbox.send_per_hour.toLocaleString('en')} messages an hour, ${mailbox.send_per_day.toLocaleString('en')} a day to other servers`
}

export function bytesToGb(bytes: number): string {
  return bytes > 0 ? trimNumber(bytes / GB, 3) : ''
}

export type LimitsDraft = { quotaGb: string; perHour: number | null; perDay: number | null }
export type LimitsErrors = { quota?: string; perHour?: string; perDay?: string }

// The fields that changed, or the errors. An empty quota means "no limit", which only admins may choose.
export function limitsChange(
  current: Pick<Mailbox, 'quota_bytes' | 'send_per_hour' | 'send_per_day'>,
  draft: LimitsDraft,
  isAdmin: boolean,
): { change: { quota_bytes?: number; send_per_hour?: number; send_per_day?: number }; errors: LimitsErrors } {
  const errors: LimitsErrors = {}
  const change: { quota_bytes?: number; send_per_hour?: number; send_per_day?: number } = {}
  const text = draft.quotaGb.trim().replace(',', '.')
  if (text === '') {
    if (!isAdmin) errors.quota = 'Enter the storage in GB.'
    else if (current.quota_bytes !== 0) change.quota_bytes = 0
  } else {
    const gb = Number(text)
    if (!Number.isFinite(gb) || gb <= 0) errors.quota = 'Enter a number of GB, for example 2 or 0.5.'
    else {
      const bytes = Math.round(gb * GB)
      if (bytes !== current.quota_bytes) change.quota_bytes = bytes
    }
  }
  if (draft.perHour === null || !Number.isInteger(draft.perHour) || draft.perHour < 1) {
    errors.perHour = 'Enter a whole number of at least 1.'
  } else if (draft.perHour !== current.send_per_hour) change.send_per_hour = draft.perHour
  if (draft.perDay === null || !Number.isInteger(draft.perDay) || draft.perDay < 1) {
    errors.perDay = 'Enter a whole number of at least 1.'
  } else if (draft.perDay !== current.send_per_day) change.send_per_day = draft.perDay
  return { change, errors }
}

// ---- addresses ----

const LOCAL_PART = /^[a-z0-9._+-]{1,64}$/

export function validateLocalPart(value: string): string | null {
  const local = value.trim().toLowerCase()
  if (!local) return 'Enter the part before the @.'
  if (local.includes('@')) return 'Enter only the part before the @.'
  if (local.length > 64) return 'Use at most 64 characters.'
  if (!LOCAL_PART.test(local)) return 'Use letters, digits and . - _ + only, without spaces.'
  if (local.startsWith('.') || local.endsWith('.') || local.includes('..')) {
    return "A dot can't come first, last or twice in a row."
  }
  return null
}

const ADDRESS = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

export const TARGETS_MAX = 50

export const PENDING_ADDRESS = 'Add the address you started typing, or remove it.'

// What's wrong with the addresses a forwarding delivers to, or null.
export function checkTargets(targets: readonly string[]): string | null {
  if (targets.length === 0) return 'Add at least one address to deliver to.'
  if (targets.length > TARGETS_MAX) return `Add at most ${TARGETS_MAX} addresses.`
  return null
}

// The addresses offered while typing where mail goes: every mailbox and every forwarding address (not the
// ones that catch all other addresses of a domain).
export function addressSuggestions(
  mailboxes: readonly Pick<Mailbox, 'address'>[],
  aliases: readonly Pick<MailAlias, 'address' | 'catch_all'>[],
): AddressSuggestion[] {
  return uniqueSuggestions([
    ...mailboxes.map((mailbox) => ({ address: mailbox.address, hint: 'Mailbox' })),
    ...aliases.filter((alias) => !alias.catch_all).map((alias) => ({ address: alias.address, hint: 'Forwarding' })),
  ])
}

// ---- rooms and equipment ----

export const BOOKERS_MAX = 100
export const WINDOW_DAYS_MAX = 730
export const BOOKING_MINUTES_MAX = 366 * 24 * 60
export const CAPACITY_MAX = 100000

// The addresses that may book; none means everyone of the organisation.
export function parseBookers(text: string): { bookers: string[]; error: string | null } {
  const bookers: string[] = []
  for (const part of text.split(/[\s,;]+/)) {
    const value = part.trim().toLowerCase()
    if (!value) continue
    if (!ADDRESS.test(value)) return { bookers, error: `${part.trim()} is not an e-mail address.` }
    if (!bookers.includes(value)) bookers.push(value)
  }
  if (bookers.length > BOOKERS_MAX) return { bookers, error: `Enter at most ${BOOKERS_MAX} addresses.` }
  return { bookers, error: null }
}

export type BookingNumbers = {
  windowDays: number | null
  maxMinutes: number | null
  maxBookedMinutes: number | null
  capacity: number | null
}
export type BookingErrors = { windowDays?: string; maxMinutes?: string; maxBookedMinutes?: string; capacity?: string }

function between(v: number | null, low: number, high: number): boolean {
  return v !== null && Number.isInteger(v) && v >= low && v <= high
}

export function validateBookingNumbers(n: BookingNumbers): BookingErrors {
  const errors: BookingErrors = {}
  if (!between(n.windowDays, 1, WINDOW_DAYS_MAX)) errors.windowDays = `Enter a number of days from 1 to ${WINDOW_DAYS_MAX}.`
  if (!between(n.maxMinutes, 1, BOOKING_MINUTES_MAX)) errors.maxMinutes = 'Enter a number of minutes, at least 1.'
  if (!between(n.maxBookedMinutes, 1, BOOKING_MINUTES_MAX)) errors.maxBookedMinutes = 'Enter a number of minutes, at least 1.'
  if (n.capacity !== null && !between(n.capacity, 0, CAPACITY_MAX))
    errors.capacity = `Enter a number of people from 0 to ${CAPACITY_MAX}, or leave it empty.`
  return errors
}

// A duration in minutes in words: 90 is "1 hour 30 minutes".
export function minutesText(minutes: number): string {
  const h = Math.floor(minutes / 60)
  const m = minutes % 60
  const parts: string[] = []
  if (h > 0) parts.push(h === 1 ? '1 hour' : `${h} hours`)
  if (m > 0 || h === 0) parts.push(m === 1 ? '1 minute' : `${m} minutes`)
  return parts.join(' ')
}

// The facts shown for a room or equipment.
export function bookingFacts(mailbox: Pick<Mailbox, 'kind' | 'booking'>): string[] {
  const b = mailbox.booking
  if (mailbox.kind !== 'resource' || !b) return []
  const facts = [
    b.auto === 'manual' ? 'Bookings wait for approval' : 'Free times are booked at once',
    b.bookers.length === 0
      ? 'Everyone of the organisation may book it'
      : `May be booked by ${addressList(b.bookers.map((x) => x.address))}`,
    `Up to ${b.window_days} days ahead, at most ${minutesText(b.max_minutes)} at a time`,
  ]
  if (b.capacity > 0) facts.push(b.capacity === 1 ? 'For 1 person' : `For ${b.capacity} people`)
  return facts
}

export function aliasTitle(alias: Pick<MailAlias, 'catch_all' | 'address' | 'domain'>): string {
  return alias.catch_all ? `All other addresses @${alias.domain}` : alias.address
}

// Catch-all last, the rest by address.
export function sortAliases<T extends Pick<MailAlias, 'catch_all' | 'address'>>(aliases: T[]): T[] {
  return [...aliases].sort((a, b) =>
    a.catch_all !== b.catch_all ? (a.catch_all ? 1 : -1) : a.address.localeCompare(b.address),
  )
}

// ---- settings for mail programs ----

// copy: what the Copy button copies, for screen readers ("the server name").
export type ClientRow = { label: string; value: string; copy?: string }

// address: the mailbox the settings are for; without it they describe any mailbox.
export function clientRows(client: MailClientSettings, address?: string): ClientRow[] {
  const userName =
    client.user_name_is_address && address
      ? { label: 'User name', value: address, copy: 'the user name' }
      : { label: 'User name', value: client.user_name_is_address ? 'The full e-mail address' : 'The mailbox name' }
  const rows: ClientRow[] = [
    { label: 'Server (incoming and outgoing)', value: client.server, copy: 'the server name' },
    userName,
    { label: 'Password', value: 'The password of the mailbox' },
    { label: 'Incoming mail (IMAP)', value: `Port ${client.imap_port}, SSL/TLS` },
    {
      label: 'Outgoing mail (SMTP)',
      value: `Port ${client.smtp_port}, SSL/TLS, or port ${client.smtp_starttls_port}, STARTTLS`,
    },
  ]
  if (client.dav_url) {
    rows.push({ label: 'Calendars and contacts', value: client.dav_url, copy: 'the address for calendars and contacts' })
  }
  return rows
}

// ---- DNS records ----

const KIND_LABEL: Record<string, string> = {
  mx: 'Where mail for the domain goes',
  spf: 'Which servers may send for the domain',
  dkim: 'Signature of sent mail',
  'mta-sts': 'Where senders fetch the encryption policy',
  'mta-sts-txt': 'Tells senders the domain wants encrypted delivery',
  'tls-rpt': 'Lets senders report problems with encrypted delivery',
  'dkim-next': 'New signature key for sent mail',
  'dkim-old': 'Previous signature key for sent mail',
  dmarc: 'What receivers do with forged mail',
  'srv-submissions': 'Lets mail programs find the server for sending',
  'srv-imaps': 'Lets mail programs find the server for receiving',
  autoconfig: 'Lets mail programs set themselves up',
  autodiscover: 'Lets Outlook set itself up',
  'srv-caldav': 'Lets calendar programs find the server',
  'txt-caldav': 'Tells calendar programs where calendars start',
  'srv-carddav': 'Lets contacts programs find the server',
  'txt-carddav': 'Tells contacts programs where address books start',
  'mail-host-spf': 'Lets bounces and forwarded mail from the mail server pass',
  'mail-host-a': 'Points the name of the mail server to it',
  'mail-host-aaaa': 'Points the name of the mail server to it',
  'client-host': "Points the domain's own name for mail programs to the server",
  'client-host-a': "Points the domain's own name for mail programs to the server",
  'client-host-aaaa': "Points the domain's own name for mail programs to the server",
}

export function recordPurpose(kind: string): string {
  return KIND_LABEL[kind] ?? 'Mail record'
}

const STATUS: Record<string, { tone: Tone; label: string }> = {
  ok: { tone: 'positive', label: 'Set up' },
  missing: { tone: 'warning', label: 'Missing' },
  different: { tone: 'warning', label: 'Has another value' },
  conflict: { tone: 'warning', label: 'Clashes with an existing record' },
  unknown: { tone: 'neutral', label: "Couldn't check" },
}

export function recordStatus(status: string, optional = false): { tone: Tone; label: string } {
  if (optional && (status === 'missing' || status === 'different')) return { tone: 'neutral', label: 'Recommended' }
  return STATUS[status] ?? STATUS.unknown
}

// The name as people type it at a DNS provider: "@" for the domain itself.
export function recordName(record: Pick<MailRecord, 'name'>): string {
  return record.name === '' ? '@' : record.name
}

// Records mail needs that aren't set up yet; recommended ones are counted by recommendedOpen.
// How long other servers may keep the value, in words: 3600 is "1 hour".
export function cacheTimeText(seconds: number): string {
  if (!seconds || seconds <= 0) return 'Default'
  if (seconds % 86400 === 0) return seconds === 86400 ? '1 day' : `${seconds / 86400} days`
  if (seconds % 3600 === 0) return seconds === 3600 ? '1 hour' : `${seconds / 3600} hours`
  if (seconds % 60 === 0) return seconds === 60 ? '1 minute' : `${seconds / 60} minutes`
  return `${seconds} seconds`
}

export function recordsNeedWork(records: Pick<MailRecord, 'status' | 'optional'>[]): number {
  return records.filter((record) => !record.optional && record.status !== 'ok').length
}

// The records that only let mail, calendar and contacts programs set
// themselves up: mail is delivered and accepted without them.
const SETUP_KINDS = new Set([
  'srv-submissions',
  'srv-imaps',
  'autoconfig',
  'autodiscover',
  'client-host',
  'client-host-a',
  'client-host-aaaa',
  'srv-caldav',
  'txt-caldav',
  'srv-carddav',
  'txt-carddav',
])

export function isSetupRecord(record: Pick<MailRecord, 'kind'>): boolean {
  return SETUP_KINDS.has(record.kind)
}

// How far the records for setting up programs are: shown on their group while it is closed.
export function setupProgress(records: Pick<MailRecord, 'status'>[]): { tone: Tone; label: string } {
  const done = records.filter((record) => record.status === 'ok').length
  if (done === records.length) return { tone: 'positive', label: 'All set up' }
  return { tone: 'neutral', label: done === 0 ? 'Recommended' : `${done} of ${records.length} set up` }
}

export function recommendedOpen(records: Pick<MailRecord, 'status' | 'optional'>[]): number {
  return records.filter((record) => record.optional && record.status !== 'ok').length
}

const HOST = /^(?=.{1,253}$)([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$/

export function validateMailDomain(value: string): string | null {
  const domain = value.trim().toLowerCase().replace(/\.$/, '')
  if (!domain) return 'Enter a domain.'
  if (domain.includes('@')) return 'Enter only the domain, the part after the @.'
  if (!HOST.test(domain)) return 'Enter a domain name like example.com.'
  return null
}

// ---- sender name, app passwords and organisations ----

export const DISPLAY_NAME_MAX = 64
export const APP_PASSWORD_NAME_MAX = 64
export const ORGANISATION_NAME_MAX = 64

// The sender's name as the server accepts it: one line, at most 64
// characters, none of < > " ; (they would break the sender line). Empty removes it.
export function validateDisplayName(value: string): string | null {
  const name = value.trim()
  if (/[\r\n]/.test(name)) return 'Use a single line.'
  if ([...name].length > DISPLAY_NAME_MAX) return `Use at most ${DISPLAY_NAME_MAX} characters.`
  if (/[<>";]/.test(name)) return 'Leave out < > " and ;.'
  return null
}

export function validateAppPasswordName(value: string): string | null {
  const name = value.trim()
  if (!name) return 'Enter the device or program, for example "Phone".'
  if ([...name].length > APP_PASSWORD_NAME_MAX) return `Use at most ${APP_PASSWORD_NAME_MAX} characters.`
  return null
}

export function validateOrganisationName(value: string): string | null {
  const name = value.trim()
  if (!name) return 'Enter a name, for example the name of the company.'
  if ([...name].length > ORGANISATION_NAME_MAX) return `Use at most ${ORGANISATION_NAME_MAX} characters.`
  return null
}

// "Not used yet" or "Last used 25 Nov 2026, 10:00 from 203.0.113.0/24".
export function appPasswordUse(
  app: { last_used_at: string | null; last_used_network: string },
  formatDateTime: (value: string) => string,
): string {
  if (!app.last_used_at) return 'Not used yet'
  const where = app.last_used_network ? ` from ${app.last_used_network}` : ''
  return `Last used ${formatDateTime(app.last_used_at)}${where}`
}

// The sentence about a domain's organisation on its page.
export function organisationSentence(organisation: MailDomain['organisation']): string {
  if (!organisation) return 'This domain stands alone.'
  return `Part of ${organisation.name}.`
}

export function organisationDomainsText(organisation: MailDomain['organisation']): string {
  if (!organisation) return ''
  if (organisation.domains.length === 0) return 'No other domains you can see belong to it.'
  return `Together with ${organisation.domains.join(', ')}.`
}

// ---- shared mailboxes and who may write to an address ----

export const NOT_IN_EFFECT = 'Not in effect: the two mailboxes belong to different organisations now.'

// Short facts for a mailbox's row: who uses a shared one, what a personal one can use and who it is shared with.
export function accessFacts(mailbox: Pick<Mailbox, 'kind' | 'shared_with' | 'access_to'>): string[] {
  const names = (list: { address: string }[]) => addressList(list.map((entry) => entry.address))
  if (mailbox.kind === 'shared') {
    return [mailbox.shared_with.length === 0 ? 'Nobody has access yet' : `Used by ${names(mailbox.shared_with)}`]
  }
  if (mailbox.kind === 'resource') {
    const approvers = mailbox.shared_with.filter((person) => person.rights.includes('write'))
    return [approvers.length === 0 ? 'Nobody looks after its bookings yet' : `Bookings looked after by ${names(approvers)}`]
  }
  const facts: string[] = []
  if (mailbox.access_to.length > 0) facts.push(`Has access to ${names(mailbox.access_to)}`)
  if (mailbox.shared_with.length > 0) facts.push(`Shared with ${names(mailbox.shared_with)}`)
  return facts
}

export const SENDER_POLICIES: { value: SenderPolicy; label: string; hint: string }[] = [
  { value: 'anyone', label: 'Anyone', hint: 'Also people outside the organisation, for example customers.' },
  {
    value: 'organisation',
    label: 'Only addresses of this organisation',
    hint: 'Mail from anywhere else is turned away.',
  },
  {
    value: 'members',
    label: 'Only its members',
    hint: 'Only the addresses it delivers to. Mail from anyone else is turned away.',
  },
]

// The fact in the list of forwarding; empty for "anyone".
export function senderPolicyText(policy: string): string {
  if (policy === 'organisation') return 'Only the organisation may write to it'
  if (policy === 'members') return 'Only its members may write to it'
  return ''
}

// ---- out-of-office and forwarding ----

// What can be said here about a mailbox's out-of-office reply. Its text shows only when it was set here;
// what the person wrote stays private.
export function outOfOfficeStatus(
  reply: Pick<MailboxOutOfOffice, 'enabled' | 'on' | 'start' | 'end' | 'set_by' | 'set_at'>,
  formatDay: (day: string) => string,
  formatDateTime: (value: string) => string,
): string {
  if (!reply.enabled) return 'Off.'
  const state = reply.on ? 'On' : 'Turned on, but not answering today'
  const dates = reply.start || reply.end ? ` (${outOfOfficeDates(reply, formatDay)})` : ''
  const who = reply.set_by
    ? ` Set by ${reply.set_by}${reply.set_at ? ` on ${formatDateTime(reply.set_at)}` : ''}.`
    : ' Set by the person; its text is private.'
  return `${state}${dates}.${who}`
}

function outOfOfficeDates(reply: Pick<MailboxOutOfOffice, 'start' | 'end'>, formatDay: (day: string) => string) {
  if (reply.start && reply.end) return `${formatDay(reply.start)} to ${formatDay(reply.end)}`
  if (reply.start) return `from ${formatDay(reply.start)}`
  return `until ${formatDay(reply.end)}`
}

export function forwardingStatus(
  forwarding: Pick<MailboxForwarding, 'enabled' | 'to' | 'set_by' | 'set_at'>,
  formatDateTime: (value: string) => string,
): string {
  if (!forwarding.enabled) return 'Off.'
  if (!forwarding.set_by) return 'On. Set by the person; the address is private.'
  const when = forwarding.set_at ? ` on ${formatDateTime(forwarding.set_at)}` : ''
  return `On, to ${forwarding.to}. Set by ${forwarding.set_by}${when}.`
}

// Whether a mailbox shows the switch that leaves it out of backups: where the server offers it
// (a place backs up the mail). Older servers don't say, and show none.
export function showsBackupSwitch(mailbox: Pick<Mailbox, 'backup_exclusion_offered'>): boolean {
  return mailbox.backup_exclusion_offered === true
}

// ---- the domain's own name for mail programs ----

// The name suggested when a domain gets its own name for mail programs.
export function suggestedClientHost(domain: string): string {
  return `mail.${domain}`
}

// Checks a typed own name before it is sent: a name below the domain. The server checks the rest.
export function validateClientHost(name: string, domain: string): string | undefined {
  const value = name.trim().toLowerCase().replace(/\.$/, '')
  if (value === '') return `Enter a name, for example ${suggestedClientHost(domain)}.`
  if (/\s/.test(value)) return 'A name has no spaces.'
  if (value === domain || !value.endsWith(`.${domain}`)) {
    return `The name must end in .${domain}, like ${suggestedClientHost(domain)}.`
  }
  return undefined
}

// What the domain's settings say about its own name.
export function clientHostSentence(host: MailDomainClientHost | null | undefined, mailHost: string): string {
  const server = mailHost || 'the name of the mail server'
  if (!host) {
    return mailHost
      ? `Mail programs connect to ${mailHost}, the name of the mail server.`
      : 'Mail programs connect to the name of the mail server.'
  }
  if (host.in_use) return `Mail programs of this domain connect to ${host.name}.`
  return `Mail programs keep connecting to ${server} until ${host.name} points to this server and is ready for secure connections, usually a few minutes after its record is in place. The record is listed under DNS records.`
}

// ---- reports about encrypted delivery ----

const TLS_RESULT_TEXT: Record<string, string> = {
  'starttls-not-supported': 'The server did not offer encryption',
  'certificate-host-mismatch': 'The certificate was for another name',
  'certificate-expired': 'The certificate had expired',
  'certificate-not-trusted': 'The certificate was not trusted',
  'validation-failure': 'The certificate could not be checked',
  'sts-policy-fetch-error': 'The policy for encrypted delivery could not be fetched',
  'sts-policy-invalid': 'The policy for encrypted delivery was not valid',
  'sts-webpki-invalid': 'The policy for encrypted delivery was served with a certificate that is not trusted',
  'tlsa-invalid': 'The server’s DANE records did not fit',
  'dnssec-invalid': 'The server’s DANE records did not fit',
  'dane-required': 'The server’s DANE records did not fit',
}

// What a reported failure means, in words; unknown kinds are shown as the sender named them.
export function tlsResultText(result: string): string {
  return TLS_RESULT_TEXT[result] ?? `Reported as “${result}”`
}

// One line on how deliveries went: nothing reported yet, all encrypted, or how many failed.
export function tlsReportSummary(r: Pick<MailTLSReports, 'days' | 'reports' | 'success' | 'failure'>): {
  tone: Tone
  label: string
  text: string
} {
  if (r.reports === 0) {
    return { tone: 'neutral', label: 'No reports', text: `No reports from other servers in the last ${r.days} days.` }
  }
  const total = r.success + r.failure
  const reports = r.reports === 1 ? '1 report' : `${r.reports} reports`
  if (r.failure === 0) {
    return {
      tone: 'positive',
      label: 'Encrypted',
      text: `All ${total.toLocaleString()} connections were encrypted (${reports} in the last ${r.days} days).`,
    }
  }
  return {
    tone: 'warning',
    label: 'Problems',
    text: `${r.failure.toLocaleString()} of ${total.toLocaleString()} connections could not be encrypted (${reports} in the last ${r.days} days).`,
  }
}

// ---- the deliverability check ----

const CHECK_LABEL: Record<string, string> = {
  spf: 'Sent from a server the domain allows',
  dkim: 'Signature of the message',
  dmarc: "Follows the domain's rules against forged mail",
  iprev: 'Name of the sending server',
  helo: 'Name the sending server introduced itself with',
  rdns: 'Name of the sending server',
  spamassassin: 'Spam filter',
}

// checkLabel says what a check of the checking service's answer looks at; unknown ones keep their name.
export function checkLabel(name: string): string {
  return CHECK_LABEL[name] ?? name
}

// checkOutcome is the badge of one result.
export function checkOutcome(result: MailCheckResult): { tone: Tone; label: string } {
  if (result.name === 'spamassassin') {
    if (result.state === 'ok') return { tone: 'positive', label: 'Not spam' }
    if (result.state === 'error') return { tone: 'warning', label: 'Looks like spam' }
  }
  switch (result.state) {
    case 'ok':
      return { tone: 'positive', label: 'Passed' }
    case 'warning':
      return { tone: 'warning', label: 'Check this' }
    case 'error':
      return { tone: 'warning', label: 'Failed' }
  }
  return { tone: 'neutral', label: result.result }
}

// deliverabilitySummary sums up the last check of a domain.
export function deliverabilitySummary(d: Pick<MailDeliverability, 'domain' | 'state' | 'results'>): {
  tone: Tone
  label: string
  text: string
} {
  switch (d.state) {
    case 'none':
      return { tone: 'neutral', label: 'Not checked', text: 'No test message has been sent yet.' }
    case 'waiting':
      return { tone: 'neutral', label: 'Waiting', text: 'Waiting for the answer. It usually comes within a few minutes.' }
    case 'no_answer':
      return {
        tone: 'warning',
        label: 'No answer',
        text: 'No answer came within 15 minutes. The checking service may be slow, or the test message did not reach it. Send another.',
      }
  }
  const failed = d.results.filter((r) => r.state === 'error' || r.state === 'warning')
  if (d.results.length === 0) {
    return { tone: 'neutral', label: 'Answered', text: 'The answer lists no results; its text is below.' }
  }
  if (failed.length === 0) {
    return { tone: 'positive', label: 'Passed', text: `Receivers can tell that mail from ${d.domain} is genuine.` }
  }
  return {
    tone: 'warning',
    label: 'Problems',
    text: `${failed.length === 1 ? 'One check' : `${failed.length} checks`} did not pass: receivers may put mail from ${d.domain} in spam or refuse it.`,
  }
}
