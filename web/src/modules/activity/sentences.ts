import type { Activity } from './types.ts'

export const LIMITS = [50, 100, 200] as const

export function nextLimit(limit: number): number | null {
  return LIMITS.find((candidate) => candidate > limit) ?? null
}

type Entry = Pick<Activity, 'actor' | 'action' | 'target'>

function about(target: string, withTarget: (target: string) => string, without: string): string {
  return target ? withTarget(target) : without
}

export function describeActor(actor: string): string {
  return actor || 'Someone'
}

function formatMiB(mib: number): string {
  if (mib >= 1024) return `${(mib / 1024).toLocaleString('en', { maximumFractionDigits: 1 })} GB`
  return `${mib} MB`
}

const KIND_PREFIX: [string, string][] = [
  ['shared; ', 'Shared mailbox'],
  ['a room or equipment; ', 'Room or equipment'],
]

// "quota 5120 MiB, 100 messages per hour, 500 per day" from OwnMail; a new mailbox that isn't personal
// starts with "shared; " or "a room or equipment; ".
function describeMailLimits(detail: string): string {
  const kind = KIND_PREFIX.find(([prefix]) => detail.startsWith(prefix))
  const rest = kind ? detail.slice(kind[0].length) : detail
  const match = /^(?:quota (\d+) MiB|no quota), (\d+) messages per hour, (\d+) per day$/.exec(rest)
  const limits = match
    ? `${match[1] ? `Storage ${formatMiB(Number(match[1]))}` : 'No storage limit'} · ${match[2]} messages an hour · ${match[3]} a day`
    : rest
  return kind ? `${kind[1]} · ${limits}` : limits
}

// "now shared: its password and app passwords were removed …" or "now personal, with a new password".
function describeKind(detail: string): string {
  const match = /^now (shared|a room or equipment|personal)(?::|,)? ?(.*)$/.exec(detail)
  if (!match) return capitalize(detail)
  const kind = match[1] === 'shared' ? 'Now a shared mailbox' : match[1] === 'personal' ? 'Now a personal mailbox' : 'Now a room or equipment'
  return match[2] ? `${kind} · ${capitalize(match[2])}` : kind
}

// "room, bookings are accepted at once; everyone of the organisation may book; up to 365 days ahead, …".
function describeBooking(detail: string): string {
  return detail
    .split('; ')
    .flatMap((part) => {
      const typed = /^(room|equipment), (.*)$/.exec(part)
      return typed ? [typed[1] === 'room' ? 'Room' : 'Equipment', typed[2]] : [part]
    })
    .map(capitalize)
    .join(' · ')
}

// "on from 2026-12-01 to -" or "off", maybe with "; filters written in a mail program replaced".
function describeOutOfOffice(detail: string): string {
  const [main, ...rest] = detail.split('; ')
  const dates = /^on from (\S+) to (\S+)$/.exec(main)
  let text = main === 'off' ? 'Off' : main === 'on' ? 'On' : capitalize(main)
  if (dates) {
    const from = dates[1] === '-' ? '' : `from ${dates[1]}`
    const to = dates[2] === '-' ? '' : `until ${dates[2]}`
    text = ['On', from, to].filter(Boolean).join(' ')
  }
  return [text, ...rest.map(capitalize)].join(' · ')
}

// "to a@x.org, keeping a copy" or "off", maybe with "; filters written in a mail program replaced".
function describeForwarding(detail: string): string {
  const [main, ...rest] = detail.split('; ')
  const text = main === 'off' ? 'Off' : capitalize(main.replace(', keeping a copy', ' · A copy stays in the mailbox'))
  return [text, ...rest.map(capitalize)].join(' · ')
}

// "a message to a@x was not forwarded to b@y: <reason>" from the mail service.
function describeNotForwarded(detail: string): string {
  const match = /^a (message|delivery report) (?:to|for) \S+ was not (?:forwarded to (.+?)|passed on): (.+)$/.exec(detail)
  if (!match) return detail
  const reason = match[3]
  let why = reason.charAt(0).toUpperCase() + reason.slice(1)
  const limit = /^the domain (\S+) reached its limit of (\d+) messages per hour$/.exec(reason)
  if (limit) {
    why = `${limit[1]} reached its limit of ${limit[2]} messages an hour`
  } else if (/spam|junk|score|dmarc/i.test(reason)) {
    why = 'It looked like spam'
  } else if (reason === 'forwarding is not available') {
    why = "Forwarding isn't available on this server"
  }
  return `${match[2] ? `To ${match[2]}` : 'Delivery report'} · ${why}`
}

// "import 3 from me@x.org at imap.x.org (continued)" from OwnMail, or
// "import 3 from old.mbox: 5 copied, 1 already there, 0 failed: reason"
// from the mail service.
function describeImport(detail: string): string {
  const match = /^import \d+ from (?:file (.+?)|(.+?)(?: at (\S+))?)( \(continued\))?(?:: (\d+) copied, (\d+) already there, (\d+) failed(?:: (.+))?)?$/.exec(
    detail,
  )
  if (!match) return detail
  const [, file, user, host, continued, copied, there, failed, reason] = match
  const parts = [file ? `From the file ${file}` : host ? `From ${user} on ${host}` : `From ${user}`]
  if (continued) parts.push('Continued')
  if (copied !== undefined) {
    parts.push(`${copied} copied`)
    if (there !== '0') parts.push(`${there} already there`)
    if (failed !== '0') parts.push(`${failed} not copied`)
  }
  if (reason) parts.push(reason.charAt(0).toUpperCase() + reason.slice(1))
  return parts.join(' · ')
}

function capitalize(text: string): string {
  return text.charAt(0).toUpperCase() + text.slice(1)
}

// "stands alone" or "into Acme with a.org, b.org (domains of different owners)" from OwnMail.
function describeDomainOrganisation(detail: string): string {
  if (detail === 'stands alone') return 'Stands alone'
  const match = /^into (.+?)(?: with (.+?))?( \(domains of different owners\))?$/.exec(detail)
  if (!match) return capitalize(detail)
  const parts = [`Now part of ${match[1]}`]
  if (match[2]) parts.push(`Together with ${match[2]}`)
  if (match[3]) parts.push('Domains of different owners')
  return parts.join(' · ')
}

// A change the mailbox reported may end with "(not taken: <why>)": the
// panel changed the same thing at the same time and its change won.
function describeMailboxReport(detail: string, describe: (main: string) => string): string {
  const match = /^(.*?)\s*\(not taken: (.+)\)$/.exec(detail)
  const main = describe(match ? match[1] : detail)
  if (!match) return main
  const why = match[2] === 'changed in the panel at the same time' ? 'it was changed here at the same time' : match[2]
  return main ? `${main} · Not taken: ${why}` : `Not taken: ${why}`
}

// "now Anna Muster" or "removed".
function describeDisplayName(main: string): string {
  if (main === 'removed') return 'Removed'
  return main.replace(/^now /, 'Now ')
}

function describeAppPasswordsOnly(main: string): string {
  if (main === 'on') return 'Only app passwords work in mail programs'
  if (main === 'off') return 'The mailbox password works in mail programs again'
  return main
}

export function describeDetail({ action, detail }: Pick<Activity, 'action' | 'detail'>): string {
  if (!detail) return ''
  switch (action) {
    case 'setup':
    case 'session.create':
      return ''
    case 'settings.update':
    case 'settings.updates':
      return detail.split('; ').map(capitalize).join(' · ')
    case 'update.start':
      return capitalize(detail)
    case 'token.create':
      return detail
        .replace(/^read access/, 'Read only')
        .replace(/^write access/, 'Read and change')
        .replace(', ', ' · ')
        .replace('expires after', 'Stops working after')
        .replace('never expires', 'Never expires')
    case 'mail.domain.enable':
      return ''
    case 'mail.domain.activate': {
      const match = /^MX points to (\S+)$/.exec(detail)
      return match ? `Its mail records point to ${match[1]}` : detail
    }
    case 'mail.domain.delete':
      return detail.replace(/(\d+) aliases/, (_, count: string) =>
        count === '1' ? '1 forwarding address' : `${count} forwarding addresses`,
      )
    case 'mail.mailbox.create':
    case 'mail.mailbox.limits':
      return describeMailLimits(detail)
    case 'mail.mailbox.kind':
      return describeKind(detail)
    case 'mail.mailbox.booking':
      return describeBooking(detail)
    case 'mail.mailbox.out-of-office':
      return describeOutOfOffice(detail)
    case 'mail.mailbox.forwarding':
      return describeForwarding(detail)
    case 'mail.mailbox.may-forward':
    case 'mail.mailbox.may-use-ai':
    case 'mail.domain.may-use-ai':
    case 'mail.mailbox.keep-sent-copy':
      return detail === 'allowed' || detail === 'on' ? 'On' : detail === 'turned off' || detail === 'off' ? 'Off' : capitalize(detail)
    case 'mail.mailbox.grant':
    case 'mail.mailbox.grant-change':
      return detail.replace(/^(\S+): (.*)$/, (_, who: string, rights: string) => `${who} · ${capitalize(rights)}`)
    case 'mail.mailbox.grant-remove':
      return `Taken from ${detail}`
    case 'mail.blocklist.refused':
      return 'Incoming mail is not checked against it until it answers again. See how the mail server is doing under Server status.'
    case 'mail.delivery.not-forwarded':
      return describeNotForwarded(detail)
    case 'mail.mailbox.import-started':
    case 'mail.mailbox.import-cancelled':
    case 'mail.mailbox.import-finished':
    case 'mail.mailbox.import-failed':
    case 'mail.mailbox.import-paused':
    case 'mail.mailbox.import-interrupted':
      return describeImport(detail)
    case 'mail.alias.create':
    case 'mail.alias.update':
    case 'mail.alias.delete':
      return detail
        .replace(/^was (\S+); /, 'Was $1 · ')
        .replace(/(^|· )to /, (_, start: string) => `${start}To `)
        .replace(/\*@/g, 'all other addresses @')
    case 'mail.organisation.rename':
    case 'mail.organisation.delete':
      return capitalize(detail)
    case 'mail.domain.organisation':
      return describeDomainOrganisation(detail)
    case 'mail.mailbox.display-name':
    case 'mail.mailbox.display-name-changed':
      return describeMailboxReport(detail, describeDisplayName)
    case 'mail.mailbox.app-passwords-only':
      return describeMailboxReport(detail, describeAppPasswordsOnly)
    case 'mail.mailbox.password-changed':
    case 'mail.mailbox.app-password-created':
    case 'mail.mailbox.app-password-revoked':
      return describeMailboxReport(detail, (main) => main)
    case 'mail.mailbox.mcp-granted':
    case 'mail.mailbox.mcp-revoked':
      return capitalize(detail)
    default:
      return detail
  }
}

// A change the mailbox made itself has the mailbox's address as actor and target.
function bySelf(actor: string, target: string): boolean {
  return actor !== '' && actor === target
}

// "*@example.com" is the forwarding of every other address.
function mailAddress(target: string): string {
  return target.startsWith('*@') ? `all other addresses @${target.slice(2)}` : target
}

export function describeActivity({ actor, action, target }: Entry): string {
  const who = describeActor(actor)
  switch (action) {
    case 'setup':
      return `${who} set up the mail server`
    case 'session.create':
      return `${who} signed in`
    case 'admin.create':
      return about(target, (t) => `${who} added the administrator ${t}`, `${who} added an administrator`)
    case 'admin.delete':
      return about(target, (t) => `${who} removed the administrator ${t}`, `${who} removed an administrator`)
    case 'token.create':
      return about(target, (t) => `${who} added the access token ${t}`, `${who} added an access token`)
    case 'token.delete':
      return about(target, (t) => `${who} deleted the access token ${t}`, `${who} deleted an access token`)
    case 'admin.password':
      return `${who} changed their password`
    case 'admin.password-reset':
      return about(target, (t) => `A new password was set for ${t} on the server`, 'A new password was set on the server')
    case 'admin.two-factor-on':
      return `${who} turned on two-factor sign-in`
    case 'admin.two-factor-off':
      return `${who} turned off two-factor sign-in`
    case 'admin.backup-codes':
      return `${who} made new backup codes for two-factor sign-in`
    case 'admin.notices':
      return `${who} changed whether they get mails about problems`
    case 'settings.update':
      return `${who} changed the settings`
    case 'settings.updates':
      return `${who} changed how the server updates`
    case 'update.start':
      return about(target, (t) => `${who} started the update to version ${t}`, `${who} started an update`)
    case 'mail.domain.enable':
      return about(target, (t) => `${who} added the domain ${t}`, `${who} added a domain`)
    case 'mail.domain.activate':
      return about(target, (t) => `${t} started receiving mail here`, 'A domain started receiving mail here')
    case 'mail.domain.delete':
      return about(target, (t) => `${who} deleted the domain ${t}`, `${who} deleted a domain`)
    case 'mail.domain.activate-manually':
      return about(target, (t) => `${who} let ${t} receive mail here without waiting for its records`, `${who} let a domain receive mail here without waiting for its records`)
    case 'mail.domain.may-use-ai':
      return about(target, (t) => `${who} changed whether connected programs may use the mailboxes of ${t}`, `${who} changed whether connected programs may use the mailboxes of a domain`)
    case 'mail.mailbox.kind':
      return about(target, (t) => `${who} changed what kind of mailbox ${t} is`, `${who} changed what kind of mailbox a mailbox is`)
    case 'mail.mailbox.booking':
      return about(target, (t) => `${who} changed the booking rules of ${t}`, `${who} changed the booking rules of a room or equipment`)
    case 'mail.mailbox.out-of-office':
      return about(target, (t) => `${who} changed the out-of-office reply of ${t}`, `${who} changed an out-of-office reply`)
    case 'mail.mailbox.forwarding':
      return about(target, (t) => `${who} changed the forwarding of ${t}`, `${who} changed the forwarding of a mailbox`)
    case 'mail.mailbox.may-forward':
      return about(target, (t) => `${who} changed whether the filters of ${t} may forward mail`, `${who} changed whether a mailbox's filters may forward mail`)
    case 'mail.mailbox.may-use-ai':
      return about(target, (t) => `${who} changed whether connected programs may use ${t}`, `${who} changed whether connected programs may use a mailbox`)
    case 'mail.mailbox.keep-sent-copy':
      return about(target, (t) => `${who} changed whether ${t} keeps copies of the mail sent for it`, `${who} changed whether a shared mailbox keeps copies of sent mail`)
    case 'mail.mailbox.grant':
      return about(target, (t) => `${who} gave access to ${t}`, `${who} gave access to a mailbox`)
    case 'mail.mailbox.grant-change':
      return about(target, (t) => `${who} changed someone's access to ${t}`, `${who} changed someone's access to a mailbox`)
    case 'mail.mailbox.grant-remove':
      return about(target, (t) => `${who} took away someone's access to ${t}`, `${who} took away someone's access to a mailbox`)
    case 'mail.mailbox.create':
      return about(target, (t) => `${who} created the mailbox ${t}`, `${who} created a mailbox`)
    case 'mail.mailbox.password':
      return about(target, (t) => `${who} changed the password of ${t}`, `${who} changed the password of a mailbox`)
    case 'mail.mailbox.limits':
      return about(target, (t) => `${who} changed the limits of ${t}`, `${who} changed the limits of a mailbox`)
    case 'mail.mailbox.delete':
      return about(target, (t) => `${who} deleted the mailbox ${t}`, `${who} deleted a mailbox`)
    case 'mail.mailbox.unblock':
      return about(target, (t) => `${who} let ${t} send again`, `${who} let a mailbox send again`)
    case 'mail.mailbox.two-factor-reset':
      return about(target, (t) => `${who} turned off two-factor sign-in for ${t}`, `${who} turned off two-factor sign-in for a mailbox`)
    case 'mail.mailbox.import-started':
      return about(target, (t) => `${who} started importing mail into ${t}`, `${who} started importing mail`)
    case 'mail.mailbox.import-cancelled':
      return about(target, (t) => `${who} cancelled an import into ${t}`, `${who} cancelled an import`)
    case 'mail.mailbox.exported':
      return about(target, (t) => `${who} downloaded all mail of ${t}`, `${who} downloaded all mail of a mailbox`)
    case 'mail.mailbox.import-finished':
      return about(target, (t) => `Importing mail into ${t} finished`, 'Importing mail finished')
    case 'mail.mailbox.import-failed':
      return about(target, (t) => `Importing mail into ${t} failed`, 'Importing mail failed')
    case 'mail.mailbox.import-paused':
      return about(
        target,
        (t) => `Importing mail into ${t} paused until the other server allows more downloads`,
        'Importing mail paused until the other server allows more downloads',
      )
    case 'mail.mailbox.import-interrupted':
      return about(
        target,
        (t) => `Importing mail into ${t} was interrupted by a restart`,
        'Importing mail was interrupted by a restart',
      )
    case 'mail.alias.create':
      return about(target, (t) => `${who} added forwarding for ${mailAddress(t)}`, `${who} added forwarding`)
    case 'mail.alias.update':
      return about(target, (t) => `${who} changed the forwarding of ${mailAddress(t)}`, `${who} changed forwarding`)
    case 'mail.alias.delete':
      return about(target, (t) => `${who} deleted the forwarding of ${mailAddress(t)}`, `${who} deleted forwarding`)
    case 'mail.mailbox.blocked':
      return about(target, (t) => `The mail server stopped ${t} from sending`, 'The mail server stopped a mailbox from sending')
    case 'mail.mailbox.sign-in-failures':
      return about(target, (t) => `Many failed sign-ins to ${t}`, 'Many failed sign-ins to a mailbox')
    case 'mail.mailbox.send-limit':
      return about(target, (t) => `${t} reached its sending limit`, 'A mailbox reached its sending limit')
    case 'mail.delivery.bounced':
      return about(target, (t) => `Mail from ${t} could not be delivered`, 'Mail could not be delivered')
    case 'mail.listener.failed':
      return 'Part of the mail server stopped accepting connections'
    case 'mail.blocklist.refused':
      return about(
        target,
        (t) => `The list of spam senders ${t} stopped answering this server`,
        'A list of spam senders stopped answering this server',
      )
    case 'mail.delivery.not-forwarded':
      return about(target, (t) => `Mail to ${mailAddress(t)} was not forwarded`, 'Mail was not forwarded')
    case 'mail.organisation.create':
      return about(target, (t) => `${who} created the organisation ${t}`, `${who} created an organisation`)
    case 'mail.organisation.rename':
      return about(target, (t) => `${who} renamed an organisation to ${t}`, `${who} renamed an organisation`)
    case 'mail.organisation.delete':
      return about(target, (t) => `${who} deleted the organisation ${t}`, `${who} deleted an organisation`)
    case 'mail.domain.organisation':
      return about(target, (t) => `${who} changed the organisation of ${t}`, `${who} changed the organisation of a domain`)
    case 'mail.mailbox.display-name':
      return about(target, (t) => `${who} changed the display name of ${t}`, `${who} changed the display name of a mailbox`)
    case 'mail.mailbox.app-password-create':
      return about(target, (t) => `${who} created an app password for ${t}`, `${who} created an app password`)
    case 'mail.mailbox.app-password-revoke':
      return about(target, (t) => `${who} deleted an app password of ${t}`, `${who} deleted an app password`)
    case 'mail.mailbox.app-passwords-only':
      if (bySelf(actor, target)) return `${target} changed how mail programs sign in to it`
      return about(
        target,
        (t) => `${who} changed how mail programs sign in to ${t}`,
        `${who} changed how mail programs sign in to a mailbox`,
      )
    // Reported later by the mailbox itself; the actor is its address.
    case 'mail.mailbox.password-changed':
      if (bySelf(actor, target)) return `${target} changed its password`
      return about(target, (t) => `The password of ${t} was changed`, 'The password of a mailbox was changed')
    case 'mail.mailbox.display-name-changed':
      if (bySelf(actor, target)) return `${target} changed its display name`
      return about(target, (t) => `The display name of ${t} was changed`, 'The display name of a mailbox was changed')
    case 'mail.mailbox.two-factor-on':
      return about(target, (t) => `${t} turned on two-factor sign-in`, 'A mailbox turned on two-factor sign-in')
    case 'mail.mailbox.two-factor-off':
      return about(target, (t) => `${t} turned off two-factor sign-in`, 'A mailbox turned off two-factor sign-in')
    case 'mail.mailbox.backup-codes':
      return about(target, (t) => `${t} made new backup codes for two-factor sign-in`, 'A mailbox made new backup codes for two-factor sign-in')
    case 'mail.mailbox.mcp-granted':
      return about(target, (t) => `A program was connected to ${t}`, 'A program was connected to a mailbox')
    case 'mail.mailbox.mcp-revoked':
      return about(target, (t) => `A connected program was removed from ${t}`, 'A connected program was removed from a mailbox')
    case 'mail.mailbox.app-password-created':
      if (bySelf(actor, target)) return `${target} created an app password`
      return about(target, (t) => `An app password was created for ${t}`, 'An app password was created')
    case 'mail.mailbox.app-password-revoked':
      if (bySelf(actor, target)) return `${target} deleted an app password`
      return about(target, (t) => `An app password of ${t} was deleted`, 'An app password was deleted')
    case 'backup.target_add':
      return about(target, (t) => `${who} added ${t} as a place for backups`, `${who} added a place for backups`)
    case 'backup.target_update':
      return about(target, (t) => `${who} changed the backup place ${t}`, `${who} changed a backup place`)
    case 'backup.target_remove':
      return about(target, (t) => `${who} removed the backup place ${t}`, `${who} removed a backup place`)
    case 'backup.schedule':
      return about(target, (t) => `${who} changed when ${t} is backed up to`, `${who} changed a backup schedule`)
    case 'backup.retention':
      return about(target, (t) => `${who} changed how long backups on ${t} are kept`, `${who} changed how long backups are kept`)
    case 'backup.run_request':
      return about(target, (t) => `${who} started a backup to ${t}`, `${who} started a backup`)
    case 'backup.run':
      return about(target, (t) => `A backup to ${t} ended`, 'A backup ended')
    case 'notice.sent':
      return about(target, (t) => `${t} was told by mail about problems on the server`, 'An admin was told by mail about problems on the server')
    case 'backup.recovery_key_shown':
      return `${who} looked at the recovery key of the backups`
    case 'backup.recovery_key_confirmed':
      return `${who} confirmed that the recovery key of the backups is kept safe`
    case 'mailbox.backup_excluded':
      return about(target, (t) => `${who} changed whether ${t} is backed up`, `${who} changed whether a mailbox is backed up`)
    case 'mail.mailbox.restore-started':
      return about(target, (t) => `${who} started bringing back mail of ${t} from a backup`, `${who} started bringing back mail from a backup`)
    case 'mail.mailbox.restored':
      return about(target, (t) => `Mail of ${t} was brought back from a backup`, 'Mail was brought back from a backup')
    case 'mail.mailbox.restore-failed':
      return about(target, (t) => `Bringing back mail of ${t} from a backup failed`, 'Bringing back mail from a backup failed')
    case 'mail.mailbox.restore-cancelled':
      return about(target, (t) => `Bringing back mail of ${t} from a backup was stopped`, 'Bringing back mail from a backup was stopped')
    default:
      return about(target, (t) => `${who} made a change to ${t}`, `${who} made a change`)
  }
}
