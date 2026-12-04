import './status.css'
import { StatusIcon } from '../../shared/ui/index.ts'
import { AREA } from '../../shared/areas/index.ts'
import type { PanelModule } from '../types.ts'

export const statusModule: PanelModule = {
  id: 'status',
  get label() {
    return AREA.status
  },
  basePath: '/status',
  icon: StatusIcon,
  group: 'server',
  wholeServer: true,
  page: () => import('./StatusPage.tsx').then((page) => page.StatusPage),
}
