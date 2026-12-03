import { describe, expect, it } from 'vitest'
import type { UpdateInfo } from '../../shared/updates/index.ts'
import {
  describeMethod,
  hookSite,
  methodChange,
  methodDraft,
  notesBlocks,
  resultBadge,
  validateHookUrl,
  validateMethodDraft,
} from './updates.ts'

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
    const notes = '## New\n\n- feat: a\n- feat: b\n\n## Fixes\n\n- fix: c\n\n## Image\n\n`x`\n\nImage: ghcr.io/ownlabs-dev/ownmail@sha256:ab\n'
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

const info: UpdateInfo = {
  version: '1.2.0',
  development: false,
  check_enabled: true,
  check_locked: false,
  checked_at: null,
  check_error: '',
  latest: null,
  available: false,
  method: 'manual',
  methods: ['hook', 'manual'],
  updater_seen: null,
  updater_running: false,
  hook_url: '',
  hook_token: false,
  last: null,
  in_progress: false,
}
const hooked: UpdateInfo = {
  ...info,
  method: 'hook',
  hook_url: 'https://deploy.example.com/api/v1/deploy?uuid=secret-part',
  hook_token: true,
}

describe('hookSite', () => {
  it('keeps only where the address goes', () => {
    expect(hookSite('https://deploy.example.com:8000/api/v1/deploy?uuid=secret-part')).toBe('https://deploy.example.com:8000')
    expect(hookSite('')).toBe('')
    expect(hookSite('not an address')).toBe('')
  })
})

describe('the form for how this server updates', () => {
  it('starts from the saved method, without the saved address or token', () => {
    expect(methodDraft(hooked)).toEqual({ method: 'hook', url: '', token: '', removeToken: false })
  })

  it('sends nothing while nothing changes', () => {
    expect(methodChange(methodDraft(info), info)).toBeNull()
    expect(methodChange(methodDraft(hooked), hooked)).toBeNull()
    // Removing a token that isn't there changes nothing either.
    expect(methodChange({ ...methodDraft(info), method: 'manual', removeToken: true }, info)).toBeNull()
  })

  it('sends a new method, and a new address and token only for the deploy hook', () => {
    expect(methodChange({ ...methodDraft(hooked), method: 'manual', url: 'https://x.example/', token: 't' }, hooked)).toEqual({
      method: 'manual',
    })
    expect(methodChange({ ...methodDraft(info), method: 'hook', url: ' https://x.example/hook ', token: ' t ' }, info)).toEqual({
      method: 'hook',
      hook_url: 'https://x.example/hook',
      hook_token: 't',
    })
  })

  it('keeps the saved address and token when their fields stay empty, and removes the token only when asked', () => {
    expect(methodChange({ ...methodDraft(hooked), removeToken: true }, hooked)).toEqual({ method: 'hook', hook_token: '' })
    expect(methodChange({ ...methodDraft(hooked), token: 'new' }, hooked)).toEqual({ method: 'hook', hook_token: 'new' })
  })

  it('needs an address for the deploy hook unless one is saved', () => {
    expect(validateMethodDraft({ ...methodDraft(info), method: 'hook' }, info)).toMatch(/Enter the address/)
    expect(validateMethodDraft(methodDraft(hooked), hooked)).toBeNull()
    expect(validateMethodDraft({ ...methodDraft(hooked), url: 'deploy.example.com' }, hooked)).toMatch(/full address/)
    expect(validateMethodDraft({ ...methodDraft(info), url: 'garbage' }, info)).toBeNull()
  })
})
