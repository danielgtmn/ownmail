import { describe, expect, it } from 'vitest'
import { accessLabel, aiAddress, expiryLabel, forwardingLabel, lastUsedLabel, toNewToken, validateTokenDraft } from './rules.ts'

describe('token rules', () => {
  it('needs a name of at most 64 characters', () => {
    expect(validateTokenDraft({ name: '  ', access: 'read', expiry: '90' }).name).toBeTruthy()
    expect(validateTokenDraft({ name: 'x'.repeat(65), access: 'read', expiry: '90' }).name).toBeTruthy()
    expect(validateTokenDraft({ name: 'Assistant', access: 'read', expiry: '90' })).toEqual({})
  })

  it('turns the draft into the request', () => {
    expect(toNewToken({ name: ' Assistant ', access: 'write', expiry: '30' })).toEqual({
      name: 'Assistant',
      access: 'write',
      expires_in_days: 30,
      may_forward_outside: false,
    })
    expect(toNewToken({ name: 'Reader', access: 'read', expiry: 'never' }).expires_in_days).toBeNull()
    expect(toNewToken({ name: 'Relay', access: 'write', expiry: '30', forwardOutside: true }).may_forward_outside).toBe(true)
    // Only a token that may change things can be allowed.
    expect(toNewToken({ name: 'Reader', access: 'read', expiry: '30', forwardOutside: true }).may_forward_outside).toBe(false)
    expect(forwardingLabel({ access: 'read', may_forward_outside: false })).toBeNull()
    expect(forwardingLabel({ access: 'write', may_forward_outside: false })).toBe('Forwards only within this server')
    expect(forwardingLabel({ access: 'write', may_forward_outside: true })).toBe('May forward mail to outside addresses')
  })

  it('describes a token', () => {
    expect(accessLabel('read')).toBe('Read only')
    expect(accessLabel('write')).toBe('Read and change')
    expect(lastUsedLabel({ last_used_at: null })).toBe('Never used')
    expect(expiryLabel({ expires_at: null, expired: false })).toBe('Never expires')
    expect(expiryLabel({ expires_at: '2026-01-01T00:00:00Z', expired: true })).toMatch(/^Expired /)
  })

  it('points AI programs at the administration, not at a mailbox', () => {
    expect(aiAddress('https://mail.example.com')).toBe('https://mail.example.com/api/mcp')
  })
})
