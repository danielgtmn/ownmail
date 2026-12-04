import './tokens.css'
import { KeyIcon } from '../../shared/ui/index.ts'
import { AREA } from '../../shared/areas/index.ts'
import type { PanelModule } from '../types.ts'

export const tokensModule: PanelModule = {
  id: 'tokens',
  get label() {
    return AREA.tokens
  },
  basePath: '/tokens',
  icon: KeyIcon,
  group: 'server',
  page: () => import('./TokensPage.tsx').then((page) => page.TokensPage),
}
