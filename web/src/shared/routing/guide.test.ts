import { describe, expect, it } from 'vitest'
import { guideHref } from './guide.ts'

describe('guideHref', () => {
  it('links to a page of the documentation, not the wiki', () => {
    expect(guideHref('Backups')).toBe('https://github.com/ownlabs-dev/ownmail/blob/main/docs/Backups.md')
    expect(guideHref('Reference', 'behind-a-reverse-proxy')).toBe(
      'https://github.com/ownlabs-dev/ownmail/blob/main/docs/Reference.md#behind-a-reverse-proxy',
    )
  })
})
