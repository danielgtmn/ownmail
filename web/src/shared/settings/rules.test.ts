import { describe, expect, it } from 'vitest'
import { normalizeDomain, validateAddress, validateDomain, validateEmail } from './rules.ts'

describe('addresses', () => {
  it('checks a typed address', () => {
    expect(validateAddress('203.0.113.9')).toBeNull()
    expect(validateAddress('[2001:db8::9]')).toBeNull()
    expect(validateAddress('')).toMatch(/enter an ip address/i)
    expect(validateAddress('300.1.1.1')).toMatch(/like 203.0.113.5/)
    expect(validateAddress('example.com')).toMatch(/like 203.0.113.5/)
    expect(validateAddress('203.0.113.5', ['203.0.113.5'])).toMatch(/already/)
  })
})

describe('domain and e-mail', () => {
  it('accepts a pasted address and keeps only the domain', () => {
    expect(normalizeDomain(' https://Mail.Example.com/login ')).toBe('mail.example.com')
    expect(validateDomain('https://mail.example.com/')).toBeNull()
  })

  it('rejects empty values, IP addresses and odd characters', () => {
    expect(validateDomain('')).toMatch(/enter a domain/i)
    expect(validateDomain('203.0.113.5')).toMatch(/not an IP address/)
    expect(validateDomain('mail')).toMatch(/like mail.example.com/)
    expect(validateDomain('my mail.example.com')).toMatch(/without spaces/)
  })

  it('treats the e-mail as optional', () => {
    expect(validateEmail('')).toBeNull()
    expect(validateEmail('you@example.com')).toBeNull()
    expect(validateEmail('you@')).toMatch(/e-mail address/)
  })
})
