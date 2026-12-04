import './settings.css'
import { SettingsIcon } from '../../shared/ui/index.ts'
import { AREA } from '../../shared/areas/index.ts'
import type { PanelModule } from '../types.ts'

export const settingsModule: PanelModule = {
  id: 'settings',
  get label() {
    return AREA.settings
  },
  basePath: '/settings',
  icon: SettingsIcon,
  group: 'server',
  wholeServer: true,
  page: () => import('./SettingsPage.tsx').then((page) => page.SettingsPage),
}
