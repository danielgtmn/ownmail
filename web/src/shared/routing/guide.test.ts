import { describe, expect, it } from 'vitest'
import { guideHref } from './guide.ts'

describe('guideHref', () => {
  it('links to a page of the wiki', () => {
    expect(guideHref('Backups')).toBe('https://github.com/ownlabs-dev/ownmail/wiki/Backups')
    expect(guideHref('Reference', 'behind-a-reverse-proxy')).toBe(
      'https://github.com/ownlabs-dev/ownmail/wiki/Reference#behind-a-reverse-proxy',
    )
  })
})
