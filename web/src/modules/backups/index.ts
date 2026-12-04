import './backups.css'
import { AREA } from '../../shared/areas/index.ts'
import { BackupIcon } from '../../shared/ui/index.ts'
import type { PanelModule } from '../types.ts'

export const backupsModule: PanelModule = {
  id: 'backups',
  get label() {
    return AREA.backups
  },
  basePath: '/backups',
  icon: BackupIcon,
  group: 'server',
  wholeServer: true,
  page: () => import('./BackupsPage.tsx').then((page) => page.BackupsPage),
}
