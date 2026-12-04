import { PeopleIcon } from '../../shared/ui/index.ts'
import { AREA } from '../../shared/areas/index.ts'
import type { PanelModule } from '../types.ts'

export const adminsModule: PanelModule = {
  id: 'admins',
  get label() {
    return AREA.admins
  },
  basePath: '/admins',
  icon: PeopleIcon,
  group: 'server',
  wholeServer: true,
  ownPages: ['two-factor', 'notices'],
  page: () => import('./AdminsPage.tsx').then((page) => page.AdminsPage),
}
