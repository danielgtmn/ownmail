import type { ComponentType } from 'react'
import type { NavRow, PanelModule } from '../../modules/types.ts'
import { hrefFor, type Route } from '../../shared/routing/index.ts'
import { OverviewIcon } from '../../shared/ui/index.ts'
import { t } from '../../shared/i18n/index.ts'

// The rail's first tile: the whole server. Every other tile is a domain.
export const ALL = 'all'

const DOMAINS = 'domains'

export function familyHref(domain: string): string {
  return hrefFor(DOMAINS, domain)
}

// The domain a page belongs to: #/domains/<domain> and everything below it.
export function familyFromRoute(route: Route): string | null {
  if (route.segments[0] !== DOMAINS) return null
  return route.segments[1]?.trim().toLowerCase() || null
}

const startsWith = (segments: string[], prefix: string[]) => prefix.every((segment, index) => segments[index] === segment)

// The column of "All": the start page, then one row per area of the main group, with its count.
export function overviewRows(modules: PanelModule[]): NavRow[] {
  const start: NavRow = {
    key: 'overview',
    label: t({ defaultMessage: 'Overview' }),
    href: hrefFor(),
    icon: OverviewIcon,
    isCurrent: (route) => route.segments.length === 0,
  }
  return [
    start,
    ...modules
      .filter((module) => module.group === 'main')
      .map((module) => {
        const base = module.basePath.replace(/^\//, '')
        return {
          key: `overview:${module.id}`,
          label: module.label,
          href: hrefFor(base),
          icon: module.icon,
          // Below an area is a domain's own page, which its tile shows; only the area's list belongs here.
          isCurrent: (route: Route) => startsWith(route.segments, [base]) && (base !== DOMAINS || route.segments.length === 1),
        }
      }),
  ]
}

// Which rail tile a route belongs to. A domain's pages name their tile; the start page and the areas of
// the overview are "All". Pages no column lists, like Settings, keep the open tile while its domain exists.
export function selectTile(route: Route, domains: string[], overview: NavRow[], previous: string): string {
  const named = familyFromRoute(route)
  if (named) return named
  if (route.segments.length === 0) return ALL
  if (overview.some((row) => row.isCurrent(route))) return ALL
  return domains.includes(previous) ? previous : ALL
}

export type RailEntry = { key: string; label: string; href: string; icon: ComponentType; current: boolean }

// The areas of the server group, as tiles at the bottom of the rail. One is current when its page is open.
export function railEntries(modules: PanelModule[], currentModule: string | null): RailEntry[] {
  return modules
    .filter((module) => module.group === 'server')
    .map((module) => ({
      key: module.id,
      label: module.label,
      href: hrefFor(module.basePath.replace(/^\//, '')),
      icon: module.icon,
      current: currentModule === module.id,
    }))
}

export function currentRow(rows: NavRow[], route: Route): string | null {
  return rows.find((row) => row.isCurrent(route))?.key ?? null
}

// Two letters for a tile: the start of the domain's name, "example.com" → "Ex".
export function initialsOf(domain: string): string {
  const name = domain.split('.')[0] ?? domain
  const letters = name.replace(/[^a-z0-9]/gi, '')
  if (!letters) return domain.slice(0, 2).toUpperCase()
  return letters.charAt(0).toUpperCase() + letters.slice(1, 2)
}

// One of six tile colours, always the same for a domain.
export function hueOf(domain: string): number {
  let hash = 0
  for (const char of domain) hash = (hash * 31 + char.charCodeAt(0)) >>> 0
  return hash % 6
}

// Two letters of an administrator's address, "anna.berg@…" → "AB".
export function accountInitials(email: string): string {
  const name = email.split('@')[0] ?? ''
  const parts = name.split(/[._-]+/).filter(Boolean)
  const letters = parts.length >= 2 ? parts[0][0] + parts[1][0] : name.slice(0, 2)
  return letters.toUpperCase() || '?'
}
