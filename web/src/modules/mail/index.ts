import './mail.css'
import { GlobeIcon, StackIcon } from '../../shared/ui/index.ts'
import { AREA } from '../../shared/areas/index.ts'
import type { PanelModule } from '../types.ts'
import { useDomainCount, useOrganisationCount } from './sidebar.ts'

// The domains are also the families of the sidebar's rail (see sidebar.ts).
export {
  familyRows,
  familyStatus,
  familySummary,
  overviewSummary,
  STATUS_TEXT,
  useFamilyEntries,
  useMailDomains,
  type Family,
  type FamilyStatus,
} from './sidebar.ts'

export const mailModule: PanelModule = {
  id: 'domains',
  get label() {
    return AREA.domains
  },
  basePath: '/domains',
  icon: GlobeIcon,
  group: 'main',
  page: () => import('./MailPage.tsx').then((page) => page.MailPage),
  useCount: useDomainCount,
}

// Organisations group domains whose mailboxes may share; they are part of e-mail, but an area of their own.
export const organisationsModule: PanelModule = {
  id: 'organisations',
  get label() {
    return AREA.organisations
  },
  basePath: '/organisations',
  icon: StackIcon,
  group: 'main',
  page: () => import('./OrganisationsPage.tsx').then((page) => page.OrganisationsPage),
  useCount: useOrganisationCount,
}
