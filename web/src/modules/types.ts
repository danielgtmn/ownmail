import type { ComponentType } from 'react'

export type ModuleProps = {
  segments: string[]
}

// A row under a module's entry in the sidebar, like one domain under Domains.
export type NavRow = {
  key: string
  label: string
  href: string
  // A dot after the label: working, needs attention, or waiting.
  status?: 'live' | 'attention' | 'idle'
  statusText?: string
  current: boolean
}

export type PanelModule = {
  id: string
  // The area's name from AREA (src/shared/areas): sidebar entry and page title.
  label: string
  basePath: string
  icon: ComponentType
  // main: what is managed; server: the mail server itself and who manages it.
  group: 'main' | 'server'
  // Loads the page on demand, so its code stays out of the first download:
  // `() => import('./DomainsPage.tsx').then((page) => page.DomainsPage)`.
  page: () => Promise<ComponentType<ModuleProps>>
  // Rows shown under the entry, loaded by the sidebar (a hook: it may load data).
  useRows?: (segments: string[]) => NavRow[]
}
