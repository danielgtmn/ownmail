import './mail.css'
import { useQuery } from '../../shared/query/index.ts'
import { hrefFor } from '../../shared/routing/index.ts'
import { GlobeIcon, StackIcon } from '../../shared/ui/index.ts'
import { AREA } from '../../shared/areas/index.ts'
import type { NavRow, PanelModule } from '../types.ts'
import { listMailDomains } from './api.ts'
import { mailKeys } from './queries.ts'
import { sidebarStatus } from './rules.ts'
import type { MailDomain } from './types.ts'

// One row per domain under Domains in the sidebar, with whether it receives mail yet.
export function domainRows(domains: Pick<MailDomain, 'domain' | 'active'>[], segments: string[]): NavRow[] {
  return domains.map((mail) => {
    const { status, text } = sidebarStatus(mail.active)
    return {
      key: mail.domain,
      label: mail.domain,
      href: hrefFor('domains', mail.domain),
      status,
      statusText: text,
      current: segments[0] === 'domains' && segments[1] === mail.domain,
    }
  })
}

function useDomainRows(segments: string[]): NavRow[] {
  const domains = useQuery({ queryKey: mailKeys.domains, queryFn: listMailDomains })
  return domainRows(domains.data ?? [], segments)
}

export const mailModule: PanelModule = {
  id: 'domains',
  label: AREA.domains,
  basePath: '/domains',
  icon: GlobeIcon,
  group: 'main',
  page: () => import('./MailPage.tsx').then((page) => page.MailPage),
  useRows: useDomainRows,
}

// Organisations group domains whose mailboxes may share; they are part of e-mail, but an area of their own.
export const organisationsModule: PanelModule = {
  id: 'organisations',
  label: AREA.organisations,
  basePath: '/organisations',
  icon: StackIcon,
  group: 'main',
  page: () => import('./OrganisationsPage.tsx').then((page) => page.OrganisationsPage),
}
