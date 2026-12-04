import { request } from '../api/index.ts'
import { normalizeDomain } from './rules.ts'

export type HealthState = 'ok' | 'warning' | 'error' | 'unknown'

export type HealthCheck = {
  id: string
  state: HealthState | string
  found: string[]
  expected: string[]
  detail: string
  // A known reason for the state: 'cloudflare_proxy' when the name goes through Cloudflare's proxy.
  cause?: string
}

export type MailHealth = { mail_host: string; checks: HealthCheck[] }

/** `getMailHealth()`; the rest of the key names what was looked up, so a change of the settings checks again. */
export const mailHealthKey = ['settings', 'mail-health'] as const

export async function getMailHealth(): Promise<MailHealth> {
  const data = await request<MailHealth>('/mail/health')
  return {
    mail_host: data.mail_host ?? '',
    checks: (data.checks ?? []).map((check) => ({
      ...check,
      found: check.found ?? [],
      expected: check.expected ?? [],
      detail: check.detail ?? '',
    })),
  }
}

// The checks that need the hosting provider (reverse name, outgoing mail) for a name that may not be saved yet.
export const mailReadinessKey = (host: string) => ['settings', 'mail-readiness', host] as const

export async function getMailReadiness(host: string, signal?: AbortSignal): Promise<MailHealth> {
  const data = await request<MailHealth>(`/mail/readiness?host=${encodeURIComponent(host)}`, { signal })
  return {
    mail_host: data.mail_host ?? '',
    checks: (data.checks ?? []).map((check) => ({
      ...check,
      found: check.found ?? [],
      expected: check.expected ?? [],
      detail: check.detail ?? '',
    })),
  }
}

// Whether OwnMail runs with its mail service (GET /api/mail/status; the rest of the answer isn't needed here).
export const mailServiceKey = ['settings', 'mail-service'] as const

export async function getMailService(signal?: AbortSignal): Promise<{ installed: boolean }> {
  const data = await request<{ service_set_up?: boolean }>('/mail/status', { signal })
  return { installed: data.service_set_up === true }
}

// ownDetail: the hint already says what the server's detail says, in plainer words.
export type HealthLine = {
  tone: 'positive' | 'warning' | 'neutral'
  badge: string
  title: string
  hint?: string
  ownDetail?: boolean
}

const list = (values: string[]) => values.join(', ')

const BADGE: Record<string, { tone: HealthLine['tone']; badge: string }> = {
  ok: { tone: 'positive', badge: 'Fine' },
  warning: { tone: 'warning', badge: 'Check this' },
  error: { tone: 'warning', badge: 'Needs fixing' },
  unknown: { tone: 'neutral', badge: "Couldn't check" },
}

const TOPIC: Record<string, string> = {
  service: 'whether the mail service runs',
  mail_host_dns: 'where the mail server name points',
  mail_host_spf: 'whether other servers trust bounces and forwarded mail from here',
  ptr: "which name the server's addresses carry",
  outbound_port: 'whether this server can deliver mail to others',
  certificate: 'the certificate of the mail server',
  listeners: 'whether the mail server accepts connections',
  postmaster: 'where reports about mail problems go',
  blocklists: 'the lists of known spam senders',
  listed: "whether the server's addresses are on lists of spam senders",
  self_service: 'whether mail programs can connect securely',
}

function sentence(check: HealthCheck, host: string): { title: string; hint?: string; ownDetail?: boolean } {
  const ok = check.state === 'ok'
  const name = host || 'the mail server'
  switch (check.id) {
    case 'service':
      return ok
        ? { title: 'The mail service runs.' }
        : {
            title: "The mail service isn't running or can't be reached.",
            hint: 'No mail is received or sent until it runs again.',
          }
    case 'mail_host_dns':
      if (!host) return { title: 'The mail server has no name yet.', hint: 'Set one in the settings, like mail.example.com.' }
      if (check.cause === 'cloudflare_proxy') {
        return {
          title: `${host} goes through Cloudflare's proxy, so no mail reaches this server.`,
          hint: `The proxy passes only web pages. At Cloudflare, set the records of ${host} to "DNS only" (grey cloud).`,
          ownDetail: true,
        }
      }
      return ok
        ? { title: `${host} points to this server.` }
        : {
            title: `${host} doesn't point to this server yet.`,
            hint: [
              check.expected.length > 0 ? `Create records for ${host} with ${list(check.expected)}.` : '',
              check.found.length > 0 ? `Now it points to ${list(check.found)}.` : '',
            ]
              .filter(Boolean)
              .join(' '),
          }
    case 'mail_host_spf':
      if (ok) return { title: `Other mail servers can tell that bounces and forwarded mail from ${name} are genuine.` }
      if (check.state === 'warning' && check.expected.length === 0) {
        return { title: `The record that says which servers may send for ${name} needs a look.` }
      }
      return {
        title: `Bounces and forwarded mail from ${name} may land in spam.`,
        hint: [
          check.expected.length > 0
            ? `Add a TXT record for ${name} with the value ${check.expected[0]}${check.found.length > 0 ? ' in place of the one there now' : ''}.`
            : '',
          check.found.length > 0 ? `Now: ${list(check.found)}.` : '',
        ]
          .filter(Boolean)
          .join(' '),
        ownDetail: check.expected.length > 0,
      }
    case 'ptr': {
      // The server sends "address → name" pairs; the hint names the addresses, and only names that exist.
      const addresses = check.expected.map((pair) => pair.split(' → ')[0])
      const current = check.found.filter((pair) => !pair.endsWith('(none)') && !pair.endsWith('(lookup failed)'))
      return ok
        ? {
            title: `The server's addresses carry the name ${name}.`,
            hint: 'Other mail servers check this before they accept mail from here.',
          }
        : {
            title: `The server's addresses don't carry the name ${name} yet.`,
            // The server's detail names the addresses and what to ask for; without one, say it here.
            hint: check.detail
              ? undefined
              : `Many mail servers turn mail away without it. Ask your hosting provider to set the reverse name (often called reverse DNS) of ${addresses.length > 0 ? list(addresses) : "this server's addresses"} to ${name}.${current.length > 0 ? ` Now: ${list(current)}.` : ''}`,
          }
    }
    case 'outbound_port':
      return ok
        ? { title: 'This server can deliver mail to other mail servers.' }
        : {
            title: "This server can't reach other mail servers.",
            hint: 'Many hosting providers block outgoing mail (port 25) on new servers. Ask yours to unblock it.',
          }
    case 'certificate':
      return ok
        ? { title: `${name} has a trusted certificate.` }
        : {
            title: `${name} has no trusted certificate yet.`,
            hint: 'It is requested once the name points to this server. Until then, mail programs warn when they connect.',
          }
    case 'listeners':
      return ok
        ? { title: 'The mail server accepts connections.' }
        : { title: "Parts of the mail server don't accept connections yet." }
    case 'postmaster':
      return ok
        ? {
            title: check.found[0]
              ? `Reports about mail problems go to ${check.found[0]}.`
              : 'Reports about mail problems reach someone.',
          }
        : {
            title: 'No address receives reports about mail problems.',
            hint: 'Set a postmaster address in the settings.',
          }
    case 'blocklists': {
      if (ok) {
        return check.expected.length > 0
          ? { title: `Incoming mail is checked against ${list(check.expected)}.` }
          : { title: "Incoming mail isn't checked against lists of known spam senders." }
      }
      const one = check.found.length === 1
      return {
        title: `${list(check.found)} ${one ? "doesn't" : "don't"} answer this server, so mail isn't checked against ${one ? 'it' : 'them'}.`,
        hint: 'These lists turn away servers that ask them through big public lookup services. Let the server look up names itself, or get a free key for the Spamhaus Data Query Service and enter it as a list in the settings.',
        ownDetail: true,
      }
    }
    case 'listed':
      // The server's detail names the lists and what to do.
      if (ok) {
        return check.found.length > 0
          ? { title: "The server's address is on a list of spam senders, but mail goes out through the relay." }
          : { title: "The server's addresses aren't on lists of known spam senders." }
      }
      return { title: "The server's address is on a list of known spam senders, so its mail may be refused." }
    case 'self_service':
      // The server's detail says what is missing (a name of its own, an update or the certificate).
      if (ok) return { title: `Mail programs, calendars and contacts connect to ${name}.` }
      return { title: `Mail programs, calendars and contacts can't connect to ${name} securely yet.` }
    default:
      return { title: ok ? 'Fine.' : 'Something about the mail server needs a look.' }
  }
}

export function healthLine(check: HealthCheck, host: string): HealthLine {
  const badge = BADGE[check.state] ?? BADGE.unknown
  if (check.state === 'unknown') {
    return { ...badge, title: `Couldn't check ${TOPIC[check.id] ?? 'this'}.` }
  }
  return { ...badge, ...sentence(check, host) }
}

export function validateMailHost(input: string): string | null {
  const host = normalizeDomain(input)
  if (!host) return null
  if (/^[0-9.]+$/.test(host) || host.includes(':')) return 'Enter a name like mail.example.com, not an IP address.'
  if (!/^[a-z0-9-]+(\.[a-z0-9-]+)+$/.test(host) || host.split('.').some((label) => label.startsWith('-') || label.endsWith('-'))) {
    return 'Enter a name like mail.example.com, without spaces or other characters.'
  }
  return null
}
