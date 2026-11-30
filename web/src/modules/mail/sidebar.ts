import { useQuery } from '../../shared/query/index.ts'
import { hrefFor, type Route } from '../../shared/routing/index.ts'
import { MailIcon, RecordsIcon, RedirectIcon, ListIcon, SettingsIcon } from '../../shared/ui/index.ts'
import type { NavRow } from '../types.ts'
import { listAliases, listMailboxes, listMailDomains, listOrganisations } from './api.ts'
import { forwardingHref, mailboxHref } from './links.ts'
import { mailKeys } from './queries.ts'
import { sortAliases } from './rules.ts'
import type { MailAlias, MailDomain, Mailbox } from './types.ts'

// The domains are the families of the sidebar's rail: one tile each, with its mailboxes and forwarding
// as the rows of its column.

export type FamilyStatus = 'ok' | 'attention'

export type Family = Pick<MailDomain, 'domain' | 'active' | 'mailboxes' | 'aliases'>

// A domain works once its mail records point here; until then someone has to enter them.
export function familyStatus(family: Pick<Family, 'active'>): FamilyStatus {
  return family.active ? 'ok' : 'attention'
}

export const STATUS_TEXT: Record<FamilyStatus, string> = {
  ok: 'receives mail',
  attention: 'waits for its mail records',
}

const plural = (count: number, one: string, many: string) => `${count} ${count === 1 ? one : many}`

export function familySummary(family: Pick<Family, 'mailboxes' | 'aliases'>): string {
  return [plural(family.mailboxes, 'mailbox', 'mailboxes'), plural(family.aliases, 'forwarding address', 'forwarding addresses')].join(
    ' · ',
  )
}

export function overviewSummary(families: Pick<Family, 'mailboxes' | 'aliases'>[]): string {
  const mailboxes = families.reduce((sum, family) => sum + family.mailboxes, 0)
  const aliases = families.reduce((sum, family) => sum + family.aliases, 0)
  return [
    plural(families.length, 'domain', 'domains'),
    plural(mailboxes, 'mailbox', 'mailboxes'),
    plural(aliases, 'forwarding address', 'forwarding addresses'),
  ].join(' · ')
}

const on = (route: Route, ...segments: string[]) =>
  route.segments.length === segments.length && within(route, ...segments)

// The page or one of the pages below it (a mailbox's import and connect pages).
const within = (route: Route, ...segments: string[]) =>
  route.segments.length >= segments.length && segments.every((segment, index) => route.segments[index] === segment)

// The pages of a domain, then its mailboxes and its forwarding. Lists still loading (null) leave their
// section out.
export function familyRows(
  family: Pick<Family, 'domain' | 'active' | 'mailboxes' | 'aliases'>,
  mailboxes: Pick<Mailbox, 'id' | 'domain' | 'local_part' | 'display_name' | 'kind' | 'usage'>[] | null,
  aliases: Pick<MailAlias, 'id' | 'address' | 'domain' | 'local_part' | 'catch_all' | 'targets'>[] | null,
): NavRow[] {
  const { domain } = family
  const records = family.active
    ? { status: 'live' as const, statusText: 'Mail arrives here' }
    : { status: 'attention' as const, statusText: 'Waiting for its mail records' }
  const pages: NavRow[] = [
    {
      key: 'addresses',
      label: 'Addresses',
      href: hrefFor('domains', domain),
      icon: ListIcon,
      detail: String(family.mailboxes + family.aliases),
      isCurrent: (route) => on(route, 'domains', domain),
    },
    {
      key: 'dns',
      label: 'DNS records',
      href: hrefFor('domains', domain, 'dns'),
      icon: RecordsIcon,
      ...records,
      isCurrent: (route) => on(route, 'domains', domain, 'dns'),
    },
    {
      key: 'settings',
      label: 'Settings',
      href: hrefFor('domains', domain, 'settings'),
      icon: SettingsIcon,
      isCurrent: (route) => on(route, 'domains', domain, 'settings'),
    },
  ]
  const boxes: NavRow[] = [...(mailboxes ?? [])]
    .sort((a, b) => a.local_part.localeCompare(b.local_part))
    .map((mailbox) => {
      const blocked = mailbox.usage?.blocked === true
      const kind = mailbox.kind === 'shared' ? 'Shared' : mailbox.kind === 'resource' ? 'Room or equipment' : ''
      return {
        key: `mailbox:${mailbox.id}`,
        label: `${mailbox.local_part}@`,
        href: mailboxHref(mailbox),
        icon: MailIcon,
        hint: mailbox.display_name || kind || undefined,
        section: 'Mailboxes',
        ...(blocked ? { status: 'attention' as const, statusText: "Can't send" } : {}),
        isCurrent: (route) => within(route, 'domains', domain, 'mailboxes', mailbox.local_part),
      }
    })
  const forwarding: NavRow[] = sortAliases(aliases ?? []).map((alias) => ({
    key: `forwarding:${alias.id}`,
    label: alias.catch_all ? 'All other addresses' : `${alias.local_part}@`,
    href: forwardingHref(alias),
    icon: RedirectIcon,
    hint: `To ${alias.targets.join(', ')}`,
    section: 'Forwarding',
    isCurrent: (route) => on(route, 'domains', domain, 'forwarding', alias.address),
  }))
  return [...pages, ...boxes, ...forwarding]
}

// ---- data, shared with the pages through the same keys ----

export function useMailDomains() {
  return useQuery({ queryKey: mailKeys.domains, queryFn: listMailDomains, refetchOnWindowFocus: true })
}

// The mailboxes and forwarding of the domain whose column is open; nothing while none is.
export function useFamilyEntries(domain: string | null) {
  const mailboxes = useQuery({
    queryKey: mailKeys.mailboxes(domain ?? ''),
    queryFn: () => listMailboxes(domain ?? ''),
    enabled: domain !== null,
  })
  const aliases = useQuery({
    queryKey: mailKeys.aliases(domain ?? ''),
    queryFn: () => listAliases(domain ?? ''),
    enabled: domain !== null,
  })
  return {
    mailboxes: domain !== null && mailboxes.status === 'success' ? mailboxes.data : null,
    aliases: domain !== null && aliases.status === 'success' ? aliases.data : null,
  }
}

export function useDomainCount(): number | null {
  const domains = useQuery({ queryKey: mailKeys.domains, queryFn: listMailDomains })
  return domains.status === 'success' ? domains.data.length : null
}

export function useOrganisationCount(): number | null {
  const organisations = useQuery({ queryKey: mailKeys.organisations, queryFn: listOrganisations })
  return organisations.status === 'success' ? organisations.data.length : null
}
