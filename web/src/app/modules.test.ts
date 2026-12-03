import { describe, expect, it } from 'vitest'
import type { PanelModule } from '../modules/types.ts'
import { modules } from '../modules/registry.ts'
import { moduleFor, modulesFor } from './modules.ts'

const page = () => Promise.resolve(() => null)
const icon = () => null
const domains: PanelModule = { id: 'domains', label: 'Domains', basePath: '/domains', icon, group: 'main', page }
const settings: PanelModule = { id: 'settings', label: 'Settings', basePath: '/settings', icon, group: 'server', page }

describe('moduleFor', () => {
  it('finds the module of the first segment and passes the rest on', () => {
    expect(moduleFor([domains, settings], ['domains', 'example.com'])).toEqual({ module: domains, rest: ['example.com'] })
  })

  it('finds nothing for unknown addresses', () => {
    expect(moduleFor([domains, settings], ['sites'])).toBeNull()
    expect(moduleFor([domains, settings], [])).toBeNull()
  })
})

describe('registry', () => {
  it('gives every module its own address', () => {
    const paths = modules.map((module) => module.basePath)
    expect(new Set(paths).size).toBe(paths.length)
  })
})

describe('modulesFor', () => {
  it('leaves the pages about the server itself out for an administrator of some domains', () => {
    const ids = (all: boolean) => modulesFor(modules, { all_domains: all }).map((module) => module.id)
    expect(ids(true)).toEqual(modules.map((module) => module.id))
    expect(ids(false)).toEqual(['domains', 'organisations', 'tokens'])
  })
})
