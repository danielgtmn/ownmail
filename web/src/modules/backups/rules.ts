import {
  ALL_PARTS,
  type BackupPart,
  type BackupProgress,
  type BackupRun,
  type BackupRunPart,
  type BackupTarget,
  type NewTarget,
  type Retention,
  type Schedule,
  type TargetSettings,
  type TargetType,
} from './api.ts'
import { currentIntl, t } from '../../shared/i18n/index.ts'

export const DEFAULT_TIME = '03:00'
export const DEFAULT_ALERT_DAYS = 3
export const MAX_ALERT_DAYS = 365
export const MAX_KEEP = 1000
export const DEFAULT_RETENTION: Retention = { last: 0, daily: 7, weekly: 4, monthly: 6 }

export type Provider = 'storagebox' | 'sftp' | 's3' | 'local'

export const PROVIDERS = (): Record<Provider, { label: string; description: string; type: TargetType }> => ({
  storagebox: {
    label: t({ defaultMessage: 'Hetzner Storage Box' }),
    description: t({ defaultMessage: 'Affordable storage space at Hetzner, separate from your server.' }),
    type: 'sftp',
  },
  sftp: {
    label: t({ defaultMessage: 'Another server you can sign in to' }),
    description: t({ defaultMessage: 'Any server or storage you reach with a user name and password or key, like a NAS.' }),
    type: 'sftp',
  },
  s3: {
    label: t({ defaultMessage: 'Cloud storage' }),
    description: t({ defaultMessage: 'Amazon S3, Hetzner Object Storage, Backblaze B2, MinIO and others that work the same way.' }),
    type: 's3',
  },
  local: {
    label: t({ defaultMessage: 'A folder on this server' }),
    description: t({ defaultMessage: 'For a disk mounted from somewhere else. A folder on the same disk is lost together with the server.' }),
    type: 'local',
  },
})

export type Draft = {
  provider: Provider
  name: string
  // Server you sign in to
  host: string
  port: string
  user: string
  auth: 'password' | 'key'
  password: string
  privateKey: string
  passphrase: string
  hostKeys: string
  folder: string
  // A folder on this server
  dir: string
  // Cloud storage
  endpoint: string
  region: string
  bucket: string
  prefix: string
  pathStyle: boolean
  accessKeyId: string
  secretAccessKey: string
}

export type DraftErrors = Partial<Record<keyof Draft | 'form', string>>

export function emptyDraft(provider: Provider = 'storagebox'): Draft {
  return {
    provider,
    name: '',
    host: '',
    port: provider === 'storagebox' ? '23' : '22',
    user: '',
    auth: 'password',
    password: '',
    privateKey: '',
    passphrase: '',
    hostKeys: '',
    folder: '',
    dir: '',
    endpoint: '',
    region: '',
    bucket: '',
    prefix: '',
    pathStyle: false,
    accessKeyId: '',
    secretAccessKey: '',
  }
}

function splitAddr(addr: string): { host: string; port: string } {
  const bracket = /^\[(.+)\]:(\d+)$/.exec(addr)
  if (bracket) return { host: bracket[1], port: bracket[2] }
  const colon = addr.lastIndexOf(':')
  if (colon > 0 && addr.indexOf(':') === colon) return { host: addr.slice(0, colon), port: addr.slice(colon + 1) }
  return { host: addr, port: '22' }
}

export function draftFromTarget(target: BackupTarget): Draft {
  const s = target.settings
  if (target.type === 'local') return { ...emptyDraft('local'), name: target.name, dir: s.dir ?? '' }
  if (target.type === 's3') {
    return {
      ...emptyDraft('s3'),
      name: target.name,
      endpoint: s.endpoint ?? '',
      region: s.region ?? '',
      bucket: s.bucket ?? '',
      prefix: s.prefix ?? '',
      pathStyle: s.path_style ?? false,
      accessKeyId: s.access_key_id ?? '',
    }
  }
  const { host, port } = splitAddr(s.addr ?? '')
  const provider: Provider = /\.your-storagebox\.de$/i.test(host) ? 'storagebox' : 'sftp'
  return {
    ...emptyDraft(provider),
    name: target.name,
    host,
    port,
    user: s.user ?? '',
    auth: (target.credentials_set ?? []).includes('private_key') ? 'key' : 'password',
    hostKeys: (s.host_keys ?? []).join('\n'),
    folder: s.root ?? '',
  }
}

export function storageBoxHost(user: string): string {
  const name = user.trim().split('-')[0]
  return name ? `${name}.your-storagebox.de` : 'u12345.your-storagebox.de'
}

function cleanLines(text: string): string[] {
  return text
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line !== '' && !line.startsWith('#'))
}

// stored: the secrets already saved for the place being changed (credentials_set),
// or null for a new place. Secrets left empty keep the stored ones, so only a
// sign-in method without a stored secret needs one.
export function validateDraft(draft: Draft, stored: string[] | null): DraftErrors {
  const editing = stored !== null
  const errors: DraftErrors = {}
  if (!draft.name.trim()) errors.name = t({ defaultMessage: 'Give this place a name.' })
  else if (draft.name.trim().length > 100) errors.name = t({ defaultMessage: 'Use at most 100 characters.' })
  if (draft.provider === 'local') {
    const dir = draft.dir.trim()
    if (!dir) errors.dir = t({ defaultMessage: 'Enter the folder.' })
    else if (!dir.startsWith('/')) errors.dir = t({ defaultMessage: 'Enter the whole path, starting with /, like /mnt/backup.' })
    else if ([...dir].some((c) => c.charCodeAt(0) < 0x20) || dir.split('/').some((part) => part === '..')) {
      errors.dir = t({ defaultMessage: 'Enter a plain path, like /mnt/backup.' })
    }
    return errors
  }
  if (draft.provider === 's3') {
    if (draft.endpoint.trim() && !/^https?:\/\/[^\s/]+\/?$/i.test(draft.endpoint.trim())) {
      errors.endpoint = t({ defaultMessage: 'Enter the address only, like https://fsn1.your-objectstorage.com.' })
    } else if (/^http:\/\//i.test(draft.endpoint.trim()) && !/^http:\/\/(localhost|127\.0\.0\.1|\[::1\])(:\d+)?\/?$/i.test(draft.endpoint.trim())) {
      errors.endpoint = t({ defaultMessage: 'The address must start with https://.' })
    }
    if (!draft.region.trim()) errors.region = t({ defaultMessage: 'Enter the region.' })
    if (!draft.bucket.trim()) errors.bucket = t({ defaultMessage: 'Enter the name of the bucket.' })
    else if (!/^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$/.test(draft.bucket.trim())) {
      errors.bucket = t({ defaultMessage: 'Bucket names have 3 to 63 lowercase letters, digits, dots or dashes.' })
    }
    if (draft.prefix.trim() && !/^[A-Za-z0-9._\-/]+$/.test(draft.prefix.trim())) {
      errors.prefix = t({ defaultMessage: 'Use letters, digits, dots, dashes, underscores and slashes only.' })
    }
    if (!draft.accessKeyId.trim()) errors.accessKeyId = t({ defaultMessage: 'Enter the access key.' })
    if (!editing && !draft.secretAccessKey) errors.secretAccessKey = t({ defaultMessage: 'Enter the secret key.' })
    return errors
  }
  if (!draft.host.trim()) errors.host = t({ defaultMessage: 'Enter the server name.' })
  else if (/\s|\/|:/.test(draft.host.trim())) errors.host = t({ defaultMessage: 'Enter the name only, like u12345.your-storagebox.de.' })
  const port = Number(draft.port.trim() || '22')
  if (!Number.isInteger(port) || port < 1 || port > 65535) errors.port = t({ defaultMessage: 'Enter a number from 1 to 65535.' })
  if (!draft.user.trim()) errors.user = t({ defaultMessage: 'Enter the user name.' })
  const needs = (secret: string) => !stored?.includes(secret)
  if (draft.auth === 'password' && !draft.password && needs('password')) errors.password = t({ defaultMessage: 'Enter the password.' })
  if (draft.auth === 'key' && !draft.privateKey.trim() && needs('private_key')) errors.privateKey = t({ defaultMessage: 'Paste the private key.' })
  if (draft.auth === 'key' && draft.privateKey.trim() && !/-----BEGIN [A-Z ]*PRIVATE KEY-----/.test(draft.privateKey)) {
    errors.privateKey = t({ defaultMessage: 'Paste the whole private key, from the line with BEGIN to the line with END.' })
  }
  const keys = cleanLines(draft.hostKeys)
  if (keys.length === 0) errors.hostKeys = t({ defaultMessage: 'Paste the lines that identify the server (run the command below on your computer) so OwnMail can recognize it.' })
  else if (keys.length > 32) errors.hostKeys = t({ defaultMessage: 'Paste at most 32 lines.' })
  else if (!keys.every((line) => /\b(ssh-[a-z0-9-]+|ecdsa-[a-z0-9-]+|sk-[a-z0-9@.-]+)\s+[A-Za-z0-9+/=]{20,}/.test(line))) {
    errors.hostKeys = t({ defaultMessage: 'Each line must hold a key type and the key, like "ssh-ed25519 AAAAC3Nza…".' })
  }
  if (draft.folder.trim() && !/^[^\s\\]+$/.test(draft.folder.trim())) {
    errors.folder = t({ defaultMessage: 'Enter a folder name without spaces, like ownmail.' })
  }
  return errors
}

export function hasErrors(errors: DraftErrors): boolean {
  return Object.values(errors).some(Boolean)
}

export function settingsFromDraft(draft: Draft): TargetSettings {
  if (draft.provider === 'local') {
    const dir = draft.dir.trim()
    return { type: 'local', dir: dir.length > 1 ? dir.replace(/\/+$/, '') : dir }
  }
  if (draft.provider === 's3') {
    return {
      type: 's3',
      endpoint: draft.endpoint.trim().replace(/\/$/, ''),
      region: draft.region.trim(),
      bucket: draft.bucket.trim(),
      prefix: draft.prefix.trim().replace(/^\/+|\/+$/g, ''),
      path_style: draft.pathStyle,
      access_key_id: draft.accessKeyId.trim(),
      secret_access_key: draft.secretAccessKey,
    }
  }
  const host = draft.host.trim()
  const port = draft.port.trim() || '22'
  const settings: TargetSettings = {
    type: 'sftp',
    addr: `${host.includes(':') ? `[${host}]` : host}:${port}`,
    user: draft.user.trim(),
    host_keys: cleanLines(draft.hostKeys),
    root: draft.folder.trim().replace(/\/+$/, ''),
  }
  if (draft.auth === 'password' && draft.password) settings.password = draft.password
  if (draft.auth === 'key' && draft.privateKey.trim()) {
    settings.private_key = draft.privateKey.trim() + '\n'
    if (draft.passphrase) settings.private_key_passphrase = draft.passphrase
  }
  return settings
}

export type TargetChange = { name?: string; settings?: TargetSettings; parts?: string[] }

// What saving the form changes on an existing place, or null if nothing.
// parts is null for a place with backups from another server: nothing is backed up there.
export function targetChange(
  target: BackupTarget,
  name: string,
  settings: TargetSettings,
  settingsChanged: boolean,
  parts: BackupPart[] | null,
): TargetChange | null {
  const change: TargetChange = {}
  if (name !== target.name) change.name = name
  if (settingsChanged) change.settings = settings
  if (parts !== null && !target.restore_only) {
    // Parts this page doesn't know (a newer server may back up more) can't be
    // chosen here; they are kept as they are instead of being dropped.
    const unknown = target.parts.filter((part) => !isPart(part))
    const chosen = [...normalParts(parts), ...unknown]
    if (chosen.join() !== [...normalParts(target.parts), ...unknown].join()) change.parts = chosen
  }
  return change.name !== undefined || change.settings || change.parts ? change : null
}

// The parts of a backup in words, and why each one matters.
export const PART_INFO = (): Record<BackupPart, { label: string; word: string; description: string }> => ({
  server: {
    label: t({ defaultMessage: 'Server settings and accounts' }),
    word: t({ defaultMessage: 'server settings and accounts', description: 'Part of a backup, inside a sentence' }),
    description: t({
      defaultMessage:
        'Domains, mailboxes with their passwords and app passwords, administrators, and the key that unlocks stored passwords. Always included: nothing else can be brought back without them.',
    }),
  },
  mail: { label: t({ defaultMessage: 'Mail', description: 'Part of a backup' }), word: t({ defaultMessage: 'mail', description: 'Part of a backup, inside a sentence' }), description: t({ defaultMessage: 'The messages, calendars and contacts of every mailbox.' }) },
  certificates: {
    label: t({ defaultMessage: 'Certificates' }),
    word: t({ defaultMessage: 'certificates', description: 'Part of a backup, inside a sentence' }),
    description: t({
      defaultMessage: 'What keeps connections to the mail server secure. They can be issued again if lost; keeping them saves the wait after a restore.',
    }),
  },
})

export function isPart(name: string): name is BackupPart {
  return (ALL_PARTS as readonly string[]).includes(name)
}

// The server names what a backup holds either by what was chosen (server, mail, certificates) or by
// what is stored (ownmail.db, secret.key, mail, tls): both mean the same choice.
const STORED_AS: Record<string, BackupPart> = { 'ownmail.db': 'server', 'secret.key': 'server', tls: 'certificates' }

export function choiceOf(name: string): string {
  return STORED_AS[name] ?? name
}

// The parts in their usual order, always with the server's settings.
export function normalParts(parts: readonly string[] | null | undefined): BackupPart[] {
  const chosen = (parts ?? []).map(choiceOf)
  return ALL_PARTS.filter((part) => part === 'server' || chosen.includes(part))
}

// What the form starts with: everything for a new place, so the request
// always carries the explicit list.
export function initialParts(target: BackupTarget | null): BackupPart[] {
  return normalParts(target ? target.parts : ALL_PARTS)
}

export function partLabel(name: string): string {
  const part = choiceOf(name)
  return isPart(part) ? PART_INFO()[part].label : name
}

// What a target backs up, in words: "Everything" or "Server settings and accounts, and mail".
export function chosenPartsText(parts: readonly string[]): string {
  const chosen = normalParts(parts)
  if (chosen.length === ALL_PARTS.length) return t({ defaultMessage: 'Everything', description: 'What is backed up' })
  const words = chosen.map((part) => PART_INFO()[part].word)
  const text =
    words.length === 2
      ? t(
          { defaultMessage: '{first}, and {second}', description: 'Two parts of a backup; the first one already has an “and” in it' },
          { first: words[0], second: words[1] },
        )
      : listWords(words)
  return text.charAt(0).toUpperCase() + text.slice(1)
}

export type StepState = 'done' | 'running' | 'waiting'
export type Step = { part: string; state: StepState }

// The parts of a backup under way as steps. Before the first report every
// part waits; a part the server names that the target no longer lists (it
// was changed during the backup) is still shown. The settings and their key
// are one step, however the server names them.
export function progressSteps(parts: readonly string[], progress: BackupProgress | null | undefined): Step[] {
  const done = [...new Set((progress?.done ?? []).map(choiceOf))]
  const current = progress ? choiceOf(progress.part) : null
  const order: string[] = [...done]
  if (current !== null && !order.includes(current)) order.push(current)
  for (const part of normalParts(parts)) if (!order.includes(part)) order.push(part)
  return order.map((part) => ({
    part,
    state: part === current ? 'running' : done.includes(part) ? 'done' : 'waiting',
  }))
}

// How far along the backup is, from the files of the last backup that
// worked: 0 to 99 (the count may differ this time, so it never claims to
// be finished), or null when there is nothing to compare with.
export function progressShare(progress: BackupProgress | null | undefined, expected: number | null | undefined): number | null {
  if (!progress || !expected || expected <= 0) return null
  return Math.max(0, Math.min(99, Math.floor((progress.files / expected) * 100)))
}

// The counts are for the whole backup so far, not for the part under way.
export function progressCounts(progress: BackupProgress): string {
  return progress.new_bytes > 0
    ? t(
        { defaultMessage: '{count, plural, one {# file} other {# files}} so far in this backup, {size} of it new' },
        { count: progress.files, size: formatSize(progress.new_bytes) },
      )
    : t({ defaultMessage: '{count, plural, one {# file} other {# files}} so far in this backup, nothing new yet' }, { count: progress.files })
}

// After about a minute without news from the backup, says how old the
// numbers on screen are, so they don't look current; otherwise null.
export const STALE_AFTER_MS = 60_000

export function staleText(progress: BackupProgress | null | undefined, now: number): string | null {
  if (!progress) return null
  const updated = new Date(progress.updated_at).getTime()
  if (!Number.isFinite(updated) || now - updated < STALE_AFTER_MS) return null
  return t({ defaultMessage: 'Last news from the backup {duration} ago.' }, { duration: formatDuration(progress.updated_at, new Date(now).toISOString()) })
}

// The sizes of a run, one row per choice: the settings and their key count together.
export function groupRunParts(parts: readonly BackupRunPart[] | null | undefined): BackupRunPart[] {
  const grouped: BackupRunPart[] = []
  for (const part of parts ?? []) {
    const name = choiceOf(part.name)
    const found = grouped.find((g) => g.name === name)
    if (found) {
      found.files += part.files
      found.bytes += part.bytes
      found.new_bytes += part.new_bytes
    } else {
      grouped.push({ ...part, name })
    }
  }
  return grouped
}

export function runPartText(part: BackupRunPart): string {
  return part.new_bytes > 0
    ? t(
        { defaultMessage: '{count, plural, one {# file} other {# files}}, {size}, {added} new' },
        { count: part.files, size: formatSize(part.bytes), added: formatSize(part.new_bytes) },
      )
    : t({ defaultMessage: '{count, plural, one {# file} other {# files}}, {size}, nothing new' }, { count: part.files, size: formatSize(part.bytes) })
}

// "2 mailboxes not backed up, as set on their pages." or null.
export function excludedText(run: BackupRun): string | null {
  const mailboxes = run.excluded_mailboxes ?? 0
  if (mailboxes <= 0) return null
  return t(
    { defaultMessage: '{count, plural, one {# mailbox not backed up, as set on its page.} other {# mailboxes not backed up, as set on their pages.}}' },
    { count: mailboxes },
  )
}

// Where the backups go, in words: "u12345.your-storagebox.de, folder ownmail".
export function placeText(target: BackupTarget): string {
  const s = target.settings
  if (target.type === 'local') return s.dir ?? ''
  if (target.type === 's3') {
    const where = s.prefix ? `${s.bucket}/${s.prefix}` : (s.bucket ?? '')
    let host = 'Amazon S3' // a name, the same in every language
    if (s.endpoint) {
      try {
        host = new URL(s.endpoint).host
      } catch {
        host = s.endpoint
      }
    }
    return t({ defaultMessage: 'Bucket {where} at {host}' }, { where, host })
  }
  const { host } = splitAddr(s.addr ?? '')
  return s.root ? t({ defaultMessage: '{host}, folder {root}' }, { host, root: s.root }) : host
}

export function providerLabel(target: BackupTarget): string {
  if (target.type === 's3') return t({ defaultMessage: 'Cloud storage' })
  if (target.type === 'local') return t({ defaultMessage: 'Folder on this server' })
  return /\.your-storagebox\.de(:\d+)?$/i.test(target.settings.addr ?? '') ? t({ defaultMessage: 'Hetzner Storage Box' }) : t({ defaultMessage: 'Server' })
}

const sizeUnits = ['KB', 'MB', 'GB', 'TB']

export function formatSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return t({ defaultMessage: 'Unknown size' })
  if (bytes < 1000) return t({ defaultMessage: '{count, plural, one {# byte} other {# bytes}}' }, { count: bytes })
  let value = bytes / 1000
  let unit = 0
  while (value >= 1000 && unit < sizeUnits.length - 1) {
    value /= 1000
    unit++
  }
  const digits = value < 10 ? 1 : 0
  const number = value.toLocaleString(currentIntl().locale, { minimumFractionDigits: digits, maximumFractionDigits: digits })
  return `${number} ${sizeUnits[unit]}`
}

export function formatDuration(from: string, to: string): string {
  const ms = new Date(to).getTime() - new Date(from).getTime()
  if (!Number.isFinite(ms) || ms < 0) return ''
  const seconds = Math.round(ms / 1000)
  if (seconds <= 1) return t({ defaultMessage: 'under a second' })
  if (seconds < 60) return t({ defaultMessage: '{count, plural, one {# second} other {# seconds}}' }, { count: seconds })
  const minutes = Math.round(seconds / 60)
  if (minutes < 60) return t({ defaultMessage: '{count, plural, one {# minute} other {# minutes}}' }, { count: minutes })
  const hours = Math.floor(minutes / 60)
  const rest = minutes % 60
  return rest
    ? t({ defaultMessage: '{hours, plural, one {# hour} other {# hours}} {minutes} min' }, { hours, minutes: rest })
    : t({ defaultMessage: '{count, plural, one {# hour} other {# hours}}' }, { count: hours })
}

// "a, b and c" in the current language.
export function listWords(items: string[]): string {
  return currentIntl().formatList(items, { type: 'conjunction' })
}

// What is kept, as a list ("the newest 3 backups, one a day for 7 days and …"), or null for every backup.
function retentionList(r: Retention): string | null {
  const parts: string[] = []
  if (r.last > 0) parts.push(t({ defaultMessage: 'the newest {count, plural, one {backup} other {# backups}}' }, { count: r.last }))
  if (r.daily > 0) parts.push(t({ defaultMessage: 'one a day for {count, plural, one {# day} other {# days}}' }, { count: r.daily }))
  if (r.weekly > 0) parts.push(t({ defaultMessage: 'one a week for {count, plural, one {# week} other {# weeks}}' }, { count: r.weekly }))
  if (r.monthly > 0) parts.push(t({ defaultMessage: 'one a month for {count, plural, one {# month} other {# months}}' }, { count: r.monthly }))
  return parts.length ? listWords(parts) : null
}

export function retentionText(r: Retention): string {
  const list = retentionList(r)
  return list ? t({ defaultMessage: 'Keeps {list}.' }, { list }) : t({ defaultMessage: 'Keeps every backup.' })
}

export function scheduleText(s: Schedule): string {
  if (s.times.length === 0) return t({ defaultMessage: 'No time set' })
  return t({ defaultMessage: 'Every day at {times}' }, { times: listWords([...s.times].sort()) })
}

// The toast after the schedule dialog: what changed, for which place. Null when nothing did.
export function scheduleSavedText(
  place: string,
  change: { schedule: Schedule | null; retention: Retention | null },
): string | null {
  const times = change.schedule ? listWords([...change.schedule.times].sort()) : null
  const keeps = change.retention ? retentionList(change.retention) : null
  const keepsAll = change.retention !== null && keeps === null
  if (times && keeps) return t({ defaultMessage: '{place} is backed up every day at {times}, and keeps {list}.' }, { place, times, list: keeps })
  if (times && keepsAll) return t({ defaultMessage: '{place} is backed up every day at {times}, and keeps every backup.' }, { place, times })
  if (times) return t({ defaultMessage: '{place} is backed up every day at {times}.' }, { place, times })
  if (keeps) return t({ defaultMessage: '{place} now keeps {list}.' }, { place, list: keeps })
  if (keepsAll) return t({ defaultMessage: '{place} now keeps every backup.' }, { place })
  return null
}

export function retentionProblem(r: Retention): string | null {
  const values = [r.last, r.daily, r.weekly, r.monthly]
  if (values.some((v) => !Number.isInteger(v) || v < 0 || v > MAX_KEEP)) return t({ defaultMessage: 'Use whole numbers from 0 to {MAX_KEEP}.' }, { MAX_KEEP })
  if (values.every((v) => v === 0)) return t({ defaultMessage: 'Keep at least one backup.' })
  return null
}

// Backups always run on a schedule here, so at least one time is needed.
export function scheduleProblem(times: (string | null)[], alertDays: number): string | null {
  if (times.length === 0) return t({ defaultMessage: 'Add at least one time.' })
  if (times.some((t) => !t || !/^([01]\d|2[0-3]):[0-5]\d$/.test(t))) return t({ defaultMessage: 'Enter every time, or remove it.' })
  if (new Set(times).size !== times.length) return t({ defaultMessage: 'Each time can only be there once.' })
  if (!Number.isInteger(alertDays) || alertDays < 0 || alertDays > MAX_ALERT_DAYS) {
    return t({ defaultMessage: 'Use a whole number of days from 0 to {MAX_ALERT_DAYS}.' }, { MAX_ALERT_DAYS })
  }
  return null
}

// What a stored backup holds, in words. Backups of another server in the same format name their parts
// differently; they are named in the same plain words.
export function partsText(parts: string[] | null): string {
  const serverWord = t({ defaultMessage: 'server settings and accounts', description: 'Part of a backup, inside a sentence' })
  const settingsWord = t({ defaultMessage: 'settings', description: 'Part of a backup, inside a sentence' })
  const certificatesWord = t({ defaultMessage: 'certificates', description: 'Part of a backup, inside a sentence' })
  const names: Record<string, string> = {
    server: serverWord,
    'ownmail.db': serverWord,
    'secret.key': serverWord,
    'ownpanel.db': settingsWord,
    panel: settingsWord,
    mail: t({ defaultMessage: 'mail', description: 'Part of a backup, inside a sentence' }),
    certificates: certificatesWord,
    tls: certificatesWord,
    caddy: certificatesWord,
    'mail-tls': certificatesWord,
    sites: t({ defaultMessage: 'sites', description: 'Part of a backup, inside a sentence' }),
    'app-data': t({ defaultMessage: 'data of apps', description: 'Part of a backup, inside a sentence' }),
    databases: t({ defaultMessage: 'databases', description: 'Part of a backup, inside a sentence' }),
  }
  // In a backup of another server, the key belongs to its settings.
  const otherServer = (parts ?? []).includes('ownpanel.db')
  const words: string[] = []
  for (const part of parts ?? []) {
    const word = otherServer && part === 'secret.key' ? settingsWord : (names[part] ?? part)
    if (!words.includes(word)) words.push(word)
  }
  return words.length ? t({ defaultMessage: 'Holds {parts}' }, { parts: listWords(words) }) : ''
}

// The server describes problems with a target in plain words (the technical
// details stay in the server log). This turns them into sentences that say
// what to check; anything else is shown as the server wrote it.
export function explainError(message: string): string {
  const text = message.trim()
  const lower = text.toLowerCase()
  const known: [RegExp, string][] = [
    [/does not open the backups/, t({ defaultMessage: "This recovery key doesn't open the backups there. Check it for typos, or use the key of the server that made them." })],
    [/another recovery key|another server/, t({ defaultMessage: 'This place holds backups of another server. To restore mailboxes from them, add it as a place with backups from another server. To back up this server, choose another folder.' })],
    [/no backups there|not set up/, t({ defaultMessage: 'There are no backups there. Check that the settings point at the right place.' })],
    [/using the target right now/, t({ defaultMessage: 'Another backup or clean-up was using this place. The next one will try again.' })],
    [/did not answer in time/, t({ defaultMessage: "The storage didn't answer in time. Check the server name and port, and that it is reachable." })],
    [/host key does not match/, t({ defaultMessage: "The server doesn't match the lines that identify it, which you entered. Check them again before you continue." })],
    [/refused the sign-in/, t({ defaultMessage: 'The storage refused the sign-in. Check the user name, password or key.' })],
    [/cannot be reached/, t({ defaultMessage: 'Nothing answered at this address. Check the server name and port, and that the storage is turned on.' })],
    [/broke off/, t({ defaultMessage: "The connection to the storage broke off. Check that it's reachable and try again." })],
    [/bucket does not exist/, t({ defaultMessage: "This bucket doesn't exist. Create it first, or check its name and region." })],
    [/folder on the server does not exist|folder does not exist/, t({ defaultMessage: "The folder doesn't exist. Create it first, or check its name." })],
    [/inside the data/, t({ defaultMessage: "This folder is part of OwnMail's own data. Choose a folder elsewhere, ideally on another disk." })],
    [/certificate/, t({ defaultMessage: "The storage's address couldn't be verified securely. Check the address." })],
    [/does not allow this/, t({ defaultMessage: "The storage doesn't allow this. Check the permissions of the account or key." })],
    [/no space left/, t({ defaultMessage: 'The storage is full.' })],
    [/damaged/, t({ defaultMessage: "Data on the storage is damaged or isn't a backup OwnMail can read." })],
    [/stopped before it was done/, t({ defaultMessage: 'The backup was stopped before it was done. The next one will try again.' })],
    [/other backups than when it was set up/, t({ defaultMessage: 'This place holds other backups than when it was set up. Were its settings changed?' })],
  ]
  for (const [pattern, summary] of known) {
    if (pattern.test(lower)) return summary
  }
  if (text === '') return t({ defaultMessage: 'Something went wrong.' })
  const sentence = text.charAt(0).toUpperCase() + text.slice(1)
  return /[.!?]$/.test(sentence) ? sentence : `${sentence}.`
}

// The server's message for a backup that worked but whose clean-up failed
// starts with this; the rest says why.
const prunePrefix = 'the backup worked, but old backups could not be removed: '

export function pruneProblem(message: string): string | null {
  return message.toLowerCase().startsWith(prunePrefix) ? message.slice(prunePrefix.length) : null
}

export function skippedText(run: BackupRun): string | null {
  if (!run.skipped) return null
  return t(
    {
      defaultMessage:
        "{count, plural, one {# file was left out: it couldn't be read or isn't an ordinary file.} other {# files were left out: they couldn't be read or aren't ordinary files.}} Everything else is saved.",
    },
    { count: run.skipped },
  )
}

export type TargetState =
  | { tone: 'neutral'; label: string }
  | { tone: 'warning'; label: string }
  | { tone: 'positive'; label: string }

export function targetState(target: BackupTarget): TargetState {
  if (target.restore_only) return { tone: 'neutral', label: t({ defaultMessage: 'Backups from another server' }) }
  if (target.running) return { tone: 'neutral', label: t({ defaultMessage: 'Backing up' }) }
  if (target.last_run?.status === 'failed') return { tone: 'warning', label: t({ defaultMessage: 'Last backup failed' }) }
  if (target.overdue) return { tone: 'warning', label: t({ defaultMessage: 'Overdue' }) }
  if (target.last_success) return { tone: 'positive', label: t({ defaultMessage: 'Backed up' }) }
  return { tone: 'neutral', label: t({ defaultMessage: 'No backup yet' }) }
}

// A backup runs there now.
export function isBusy(target: BackupTarget): boolean {
  return target.running !== null && target.running !== undefined
}

export function runSummary(run: BackupRun): string {
  if (run.status === 'failed') return t({ defaultMessage: 'Failed' })
  return run.uploaded > 0
    ? t(
        { defaultMessage: '{count, plural, one {# file} other {# files}}, {size}, {added} new' },
        { count: run.files, size: formatSize(run.bytes), added: formatSize(run.new_bytes) },
      )
    : t({ defaultMessage: '{count, plural, one {# file} other {# files}}, {size}, nothing new to send' }, { count: run.files, size: formatSize(run.bytes) })
}

// The recovery key of another server, as typed: letters and digits in groups, case, spaces and
// dashes don't matter. 55 letters and digits; null when it looks right (the server checks it too).
const RECOVERY_KEY_LENGTH = 55

export function cleanRecoveryKey(key: string): string {
  return key.toUpperCase().replace(/[\s-]/g, '')
}

export function recoveryKeyProblem(key: string): string | null {
  const clean = cleanRecoveryKey(key)
  if (!clean) return t({ defaultMessage: 'Enter the recovery key of the server that made these backups.' })
  if (!/^[A-Z0-9]+$/.test(clean)) return t({ defaultMessage: 'The key has only letters and digits, in groups of five.' })
  if (clean.length !== RECOVERY_KEY_LENGTH) {
    return t({ defaultMessage: 'The key has {RECOVERY_KEY_LENGTH} letters and digits (11 groups of five); this has {count}.' }, { RECOVERY_KEY_LENGTH, count: clean.length })
  }
  return null
}

// ---- the dialog and the page ----

/** What a place is added for: backing this server up, or restoring from backups of another server. */
export type Mode = 'backup' | 'restore'

export type SaveRequest = {
  name: string
  settings: TargetSettings
  settingsChanged: boolean
  /** Null for a place with backups of another server: nothing is backed up there. */
  parts: BackupPart[] | null
  /** Only when adding a place with backups of another server: that server's recovery key. */
  restore: { recoveryKey: string } | null
}

// What a new place is for, from its address (#/backups/new?for=restore): backing up unless it says restore.
export function modeFromQuery(query: URLSearchParams): Mode {
  return query.get('for') === 'restore' ? 'restore' : 'backup'
}

// The title and description of the page that adds a place.
export function newPageText(mode: Mode, first: boolean): { title: string; description: string } {
  if (mode === 'restore') {
    return {
      title: t({ defaultMessage: 'Add backups from another server' }),
      description: t({
        defaultMessage: 'OwnMail opens the backups there with the recovery key of the server that made them, and only ever reads them. Nothing there is changed.',
      }),
    }
  }
  const description = first
    ? t({
        defaultMessage:
          'Backups are encrypted on this server before they leave it. The storage only ever sees scrambled data. After setting it up you get a recovery key: keep it ready to write down.',
      })
    : t({ defaultMessage: 'Backups are encrypted on this server before they leave it. The storage only ever sees scrambled data.' })
  return { title: first ? t({ defaultMessage: 'Set up backups' }) : t({ defaultMessage: 'Add a place for backups' }), description }
}

// What adding a place sends: a place to back up to with its parts, or one with backups of another
// server with that server's recovery key.
export function newTarget(request: SaveRequest): NewTarget {
  if (request.restore) {
    return {
      name: request.name,
      settings: request.settings,
      restore_only: true,
      recovery_key: cleanRecoveryKey(request.restore.recoveryKey),
    }
  }
  return { name: request.name, settings: request.settings, parts: request.parts ?? undefined }
}

export function removeText(target: BackupTarget): { title: string; description: string } {
  if (target.restore_only) {
    return {
      title: t({ defaultMessage: 'Remove {name}?' }, { name: target.name }),
      description: t({
        defaultMessage:
          'Mailboxes can no longer be restored from the backups there. The backups themselves stay where they are. Adding the place again later, with its recovery key, brings them back here.',
      }),
    }
  }
  return {
    title: t({ defaultMessage: 'Remove {name}?' }, { name: target.name }),
    description: t({
      defaultMessage:
        'No more backups go there. The backups already stored there stay at the provider: delete them there if you no longer need them. Adding the same place again later picks them up again.',
    }),
  }
}
