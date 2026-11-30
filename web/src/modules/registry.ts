import { activityModule } from './activity/index.ts'
import { adminsModule } from './admins/index.ts'
import { mailModule, organisationsModule } from './mail/index.ts'
import { settingsModule } from './settings/index.ts'
import { statusModule } from './status/index.ts'
import { tokensModule } from './tokens/index.ts'
import type { PanelModule } from './types.ts'

// The order is the order of the entries in the sidebar, within each group.
export const modules: PanelModule[] = [mailModule, organisationsModule, statusModule, activityModule, settingsModule, adminsModule, tokensModule]
