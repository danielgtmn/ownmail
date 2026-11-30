import { describe, expect, it } from 'vitest'
import { prefilledDomain } from './prefill.ts'
import { hrefWithQuery, parseRoute } from './routing.ts'

describe('prefilled dialog addresses', () => {
  it('reads the domain back from the address', () => {
    const route = parseRoute(hrefWithQuery(['domains'], { new: '1', domain: 'shop.example.com' }))
    expect(route.segments).toEqual(['domains'])
    expect(route.query.has('new')).toBe(true)
    expect(prefilledDomain(route.query)).toBe('shop.example.com')
    expect(prefilledDomain(new URLSearchParams('domain=Shop.Example.com.'))).toBe('shop.example.com')
  })

  it('ignores anything that is not a plain domain', () => {
    for (const value of ['', 'localhost', 'https://x.com', 'x.com/path', '-a.com', 'a b.com', '<b>.com']) {
      expect(prefilledDomain(new URLSearchParams({ domain: value })), value).toBeUndefined()
    }
    expect(prefilledDomain(new URLSearchParams('new=1'))).toBeUndefined()
  })
})
