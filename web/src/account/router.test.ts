import { describe, expect, it } from 'vitest'
import { parseAccountRoute, ruleHref } from './router.ts'

describe('the addresses of the mailbox area', () => {
  it('opens the account page for its own address, its groups and anything unknown', () => {
    expect(parseAccountRoute('/', '')).toEqual({ view: 'account' })
    expect(parseAccountRoute('/rules', '')).toEqual({ view: 'account' })
    expect(parseAccountRoute('/rules/0', '')).toEqual({ view: 'account' })
    expect(parseAccountRoute('/rules/abc', '')).toEqual({ view: 'account' })
    expect(parseAccountRoute('/rules/1/more', '')).toEqual({ view: 'account' })
    expect(parseAccountRoute('/somewhere', '')).toEqual({ view: 'account' })
  })

  it('opens the page of a new rule or of a rule by its place, for another mailbox too', () => {
    expect(parseAccountRoute('/rules/new', '')).toEqual({ view: 'rule', index: null, mailbox: undefined })
    expect(parseAccountRoute('/rules/3', '')).toEqual({ view: 'rule', index: 2, mailbox: undefined })
    expect(parseAccountRoute('/rules/1', '?mailbox=team%40example.com')).toEqual({
      view: 'rule',
      index: 0,
      mailbox: 'team@example.com',
    })
  })

  it('writes the addresses it reads', () => {
    expect(ruleHref(null)).toBe('/rules/new')
    expect(ruleHref(4)).toBe('/rules/5')
    expect(ruleHref(0, 'team@example.com')).toBe('/rules/1?mailbox=team%40example.com')
    const [path, search] = ruleHref(0, 'team@example.com').split('?')
    expect(parseAccountRoute(path, `?${search}`)).toEqual({ view: 'rule', index: 0, mailbox: 'team@example.com' })
  })
})
