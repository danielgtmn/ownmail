import {
  Menu,
  MenuContent,
  MenuGroup,
  MenuGroupLabel,
  MenuItem,
  MenuItemIcon,
  MenuSeparator,
  MenuTrigger,
} from '@ui-sdk/react/menu'
import {
  NavigationMenu,
  NavigationMenuItem,
  NavigationMenuLink,
  NavigationMenuLinkIcon,
  NavigationMenuList,
} from '@ui-sdk/react/navigation-menu'
import type { PanelModule } from '../../modules/types.ts'
import { hrefFor } from '../../shared/routing/index.ts'
import { useSession } from '../../shared/session/index.ts'
import { KeyIcon, SignOutIcon } from '../../shared/ui/index.ts'
import { Brand } from '../Brand.tsx'

export type SidebarProps = {
  modules: PanelModule[]
  segments: string[]
  currentModule: string | null
  onChangePassword: () => void
}

function initialsOf(email: string): string {
  const name = email.split('@')[0] ?? ''
  const parts = name.split(/[._-]+/).filter(Boolean)
  const letters = parts.length >= 2 ? parts[0][0] + parts[1][0] : name.slice(0, 2)
  return letters.toUpperCase() || '?'
}

// The rows a module shows under its entry, like the domains under Domains. A component of its own so
// the module's hook runs with a stable order of hooks.
function ModuleEntry({ module, segments, current }: { module: PanelModule; segments: string[]; current: boolean }) {
  const rows = module.useRows ? module.useRows(segments) : []
  const onEntryPage = current && segments.length === 1
  return (
    <>
      <NavigationMenuItem>
        <NavigationMenuLink href={hrefFor(module.basePath.replace(/^\//, ''))} current={onEntryPage} className="nav-row">
          <NavigationMenuLinkIcon>
            <module.icon />
          </NavigationMenuLinkIcon>
          <span className="nav-row-text">
            <span className="nav-row-label">{module.label}</span>
          </span>
          {rows.length > 0 ? <span className="nav-row-count">{rows.length}</span> : null}
        </NavigationMenuLink>
      </NavigationMenuItem>
      {rows.map((row) => (
        <NavigationMenuItem key={row.key}>
          <NavigationMenuLink href={row.href} current={row.current} className="nav-row nav-subrow">
            <span className="nav-row-text">
              <span className="nav-row-label">{row.label}</span>
            </span>
            {row.status ? (
              <>
                <span className="nav-row-dot" data-status={row.status} aria-hidden="true" />
                <span className="visually-hidden">, {row.statusText}</span>
              </>
            ) : null}
          </NavigationMenuLink>
        </NavigationMenuItem>
      ))}
    </>
  )
}

function Group({ label, modules, segments, currentModule }: { label: string; modules: PanelModule[] } & Pick<SidebarProps, 'segments' | 'currentModule'>) {
  return (
    <NavigationMenu aria-label={label} orientation="vertical" className="column-nav">
      <span className="nav-group-label" aria-hidden="true">
        {label}
      </span>
      <NavigationMenuList>
        {modules.map((module) => (
          <ModuleEntry key={module.id} module={module} segments={segments} current={currentModule === module.id} />
        ))}
      </NavigationMenuList>
    </NavigationMenu>
  )
}

export function Sidebar({ modules, segments, currentModule, onChangePassword }: SidebarProps) {
  const { admin, signOut } = useSession()
  return (
    <div className="sidebar">
      <div className="column">
        <header className="column-head">
          <Brand href={hrefFor()} />
        </header>
        <div className="column-scroll">
          <Group label="Mail" modules={modules.filter((module) => module.group === 'main')} segments={segments} currentModule={currentModule} />
          <Group label="Server" modules={modules.filter((module) => module.group === 'server')} segments={segments} currentModule={currentModule} />
        </div>
        <Menu>
          <MenuTrigger className="account-button" aria-label={`Account of ${admin.email}`}>
            <span className="account-face" aria-hidden="true">
              {initialsOf(admin.email)}
            </span>
            <span className="account-text">
              <span className="account-email">{admin.email}</span>
              <span className="account-role">Administrator</span>
            </span>
          </MenuTrigger>
          <MenuContent side="top" align="start" className="account-menu">
            <MenuGroup>
              <MenuGroupLabel>{admin.email}</MenuGroupLabel>
              <MenuItem onSelect={onChangePassword}>
                <MenuItemIcon>
                  <KeyIcon />
                </MenuItemIcon>
                Change password
              </MenuItem>
            </MenuGroup>
            <MenuSeparator />
            <MenuItem onSelect={signOut}>
              <MenuItemIcon>
                <SignOutIcon />
              </MenuItemIcon>
              Sign out
            </MenuItem>
          </MenuContent>
        </Menu>
      </div>
    </div>
  )
}
