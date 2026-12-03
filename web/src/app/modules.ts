import type { PanelModule } from '../modules/types.ts'
import type { Admin } from '../shared/session/index.ts'

// The areas the admin may open: an administrator of some domains gets none about the server itself.
export function modulesFor(modules: PanelModule[], admin: Pick<Admin, 'all_domains'>): PanelModule[] {
  return admin.all_domains ? modules : modules.filter((module) => !module.wholeServer)
}

export function moduleFor(
  modules: PanelModule[],
  segments: string[],
): { module: PanelModule; rest: string[] } | null {
  const [first, ...rest] = segments
  const module = modules.find((candidate) => candidate.basePath.replace(/^\//, '') === first)
  return module ? { module, rest } : null
}

// moduleFor among the areas the admin may open, or a page about their own account in an area they may not
// (an administrator of some domains still sets up their own two-factor sign-in at #/admins/two-factor).
export function routeFor(
  modules: PanelModule[],
  segments: string[],
  admin: Pick<Admin, 'all_domains'>,
): { module: PanelModule; rest: string[] } | null {
  const match = moduleFor(modulesFor(modules, admin), segments)
  if (match) return match
  const own = moduleFor(modules, segments)
  return own && own.rest.length === 1 && own.module.ownPages?.includes(own.rest[0]) ? own : null
}
