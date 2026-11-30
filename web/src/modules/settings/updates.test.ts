import { describe, expect, it } from 'vitest'
import { describeMethod, notesBlocks, resultBadge, validateHookUrl } from './updates.ts'

describe('validateHookUrl', () => {
  it('accepts full web addresses', () => {
    expect(validateHookUrl('https://coolify.example.com/api/v1/deploy?uuid=abc&force=false')).toBeNull()
    expect(validateHookUrl('http://10.0.0.2:8000/api/v1/deploy?uuid=abc')).toBeNull()
  })
  it('refuses the rest', () => {
    expect(validateHookUrl('')).toMatch(/Enter/)
    expect(validateHookUrl('coolify.example.com')).toMatch(/full address/)
    expect(validateHookUrl('ftp://example.com/x')).toMatch(/full address/)
    expect(validateHookUrl('javascript:alert(1)')).toMatch(/full address/)
    expect(validateHookUrl('https://user:pw@example.com/')).toMatch(/token/)
    expect(validateHookUrl('https://example.com/#x')).toMatch(/#/)
  })
})

describe('texts', () => {
  it('names no technology', () => {
    for (const method of ['container', 'hook', 'manual'] as const) {
      expect(describeMethod(method)).not.toMatch(/docker|webhook|api|socket|json/i)
    }
  })
  it('labels every state', () => {
    expect(resultBadge('rolled_back')).toEqual({ tone: 'warning', label: 'Went back' })
    expect(resultBadge('done').tone).toBe('positive')
  })
})

describe('notesBlocks', () => {
  it('reads headings and lists and stops at the image', () => {
    const notes = '## New\n\n- feat: a\n- feat: b\n\n## Fixes\n\n- fix: c\n\n## Image\n\n`x`\n\nImage: ghcr.io/danielgtmn/ownmail@sha256:ab\n'
    expect(notesBlocks(notes)).toEqual([
      { kind: 'heading', text: 'New' },
      { kind: 'items', items: ['feat: a', 'feat: b'] },
      { kind: 'heading', text: 'Fixes' },
      { kind: 'items', items: ['fix: c'] },
    ])
  })
  it('keeps other text as it is', () => {
    expect(notesBlocks('<script>x</script>')).toEqual([{ kind: 'text', text: '<script>x</script>' }])
    expect(notesBlocks('')).toEqual([])
  })
})
