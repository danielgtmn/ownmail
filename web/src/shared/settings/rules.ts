import { t } from '../i18n/index.ts'


export const lockedNote = () => t({ defaultMessage: "Set when the server starts, so it can't be changed here." })

export type Tone = 'positive' | 'warning' | 'neutral'

export type AddressOption = { ip: string; public: boolean }

export function isIPv6(ip: string): boolean {
  return ip.includes(':')
}

const IPV4 = /^(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}$/
const IPV6 = /^[0-9a-f:.]+$/i

export function normalizeAddress(input: string): string {
  return input.trim().replace(/^\[(.*)\]$/, '$1').toLowerCase()
}

export function validateAddress(input: string, existing: string[] = []): string | null {
  const ip = normalizeAddress(input)
  if (!ip) return t({ defaultMessage: 'Enter an IP address.' })
  const valid = isIPv6(ip) ? IPV6.test(ip) && ip.split('::').length <= 2 : IPV4.test(ip)
  if (!valid) return t({ defaultMessage: 'Enter an IP address like 203.0.113.5 or 2001:db8::1.' })
  if (existing.includes(ip)) return t({ defaultMessage: 'This address is already in the list.' })
  return null
}

export function normalizeDomain(input: string): string {
  return input
    .trim()
    .toLowerCase()
    .replace(/^[a-z]+:\/\//, '')
    .replace(/[/?#].*$/, '')
    .replace(/\.$/, '')
}

export function validateDomain(input: string): string | null {
  const domain = normalizeDomain(input)
  if (!domain) return t({ defaultMessage: 'Enter a domain, for example mail.example.com.' })
  if (IPV4.test(domain) || isIPv6(domain)) return t({ defaultMessage: 'Enter a domain name like mail.example.com, not an IP address.' })
  if (!/^[a-z0-9-]+(\.[a-z0-9-]+)+$/.test(domain) || domain.split('.').some((label) => !label || label.startsWith('-') || label.endsWith('-'))) {
    return t({ defaultMessage: 'Enter a domain like mail.example.com, without spaces or other characters.' })
  }
  return null
}

export function validateEmail(input: string): string | null {
  const email = input.trim()
  if (!email) return null
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) return t({ defaultMessage: 'Enter an e-mail address like you@example.com.' })
  return null
}
