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
