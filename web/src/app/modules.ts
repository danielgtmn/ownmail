import type { PanelModule } from '../modules/types.ts'

export function moduleFor(
  modules: PanelModule[],
  segments: string[],
): { module: PanelModule; rest: string[] } | null {
  const [first, ...rest] = segments
  const module = modules.find((candidate) => candidate.basePath.replace(/^\//, '') === first)
  return module ? { module, rest } : null
}
