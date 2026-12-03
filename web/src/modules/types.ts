import type { ComponentType } from 'react'
import type { Route } from '../shared/routing/index.ts'

export type ModuleProps = {
  segments: string[]
}

// A row in the sidebar's column: an area in the overview, or a page, mailbox or forwarding of one domain.
export type NavRow = {
  key: string
  label: string
  href: string
  icon: ComponentType
  // A second line under the label, like a mailbox's display name.
  hint?: string
  // Right-aligned and small, like a count.
  detail?: string
  // A dot after the label: working, or needs attention.
  status?: 'live' | 'attention'
  statusText?: string
  // Rows of one section are shown under its heading, like the mailboxes of a domain.
  section?: string
  isCurrent: (route: Route) => boolean
}

export type PanelModule = {
  id: string
  // The area's name from AREA (src/shared/areas): sidebar entry and page title.
  label: string
  basePath: string
  icon: ComponentType
  // main: what is managed, a row in the sidebar's overview column; server: the mail server itself and who
  // manages it, a tile at the bottom of the sidebar's rail.
  group: 'main' | 'server'
  // Only for administrators of the whole server: an administrator of some domains neither sees nor opens it.
  wholeServer?: boolean
  // Sub-pages about the signed-in administrator's own account (e.g. 'two-factor'), which every administrator
  // opens by address, also when the area itself is only for administrators of the whole server.
  ownPages?: string[]
  // Loads the page on demand, so its code stays out of the first download:
  // `() => import('./DomainsPage.tsx').then((page) => page.DomainsPage)`.
  page: () => Promise<ComponentType<ModuleProps>>
  // main only: the number shown next to the area's row in the overview column, null while it loads
  // (a hook: it may load data).
  useCount?: () => number | null
}
