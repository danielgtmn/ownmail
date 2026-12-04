import { describe, expect, it } from 'vitest'
import { accessProblem, accessText, toggleDomain } from './access.ts'

describe('accessText', () => {
  it('says what an administrator manages', () => {
    expect(accessText({ all_domains: true, domains: [] })).toBe('Manages the whole server')
    expect(accessText({ all_domains: false, domains: ['a.example'] })).toBe('Manages a.example')
    expect(accessText({ all_domains: false, domains: ['a.example', 'b.example', 'c.example'] })).toBe(
      'Manages a.example, b.example, and c.example',
    )
    expect(accessText({ all_domains: false, domains: [] })).toBe('Manages no domain at the moment')
  })
})

describe('accessProblem', () => {
  it('wants a domain unless they manage everything', () => {
    expect(accessProblem({ all_domains: true, domains: [] })).toBeNull()
    expect(accessProblem({ all_domains: false, domains: ['a.example'] })).toBeNull()
    expect(accessProblem({ all_domains: false, domains: [] })).toMatch(/at least one domain/)
  })
})

describe('toggleDomain', () => {
  it('adds in order and removes', () => {
    expect(toggleDomain(['b.example'], 'a.example', true)).toEqual(['a.example', 'b.example'])
    expect(toggleDomain(['a.example', 'b.example'], 'a.example', false)).toEqual(['b.example'])
    expect(toggleDomain(['a.example'], 'a.example', true)).toEqual(['a.example'])
  })
})
