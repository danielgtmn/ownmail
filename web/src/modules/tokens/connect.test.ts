import { describe, expect, it } from 'vitest'
import { connectStep } from './connect.ts'

describe('connectStep', () => {
  it('goes back only to the authorization server', () => {
    const to = '/api/oauth/oauth2/authorize?client_id=x&state=y'
    expect(connectStep(`?return_to=${encodeURIComponent(to)}`)).toEqual({ kind: 'return', to })
    expect(connectStep('?return_to=https%3A%2F%2Fevil.example%2F').kind).toBe('none')
    expect(connectStep('?return_to=%2F%2Fevil.example%2Fapi%2Foauth%2Foauth2%2Fauthorize%3F').kind).toBe('none')
  })

  it('reads a consent request and errors', () => {
    expect(connectStep('?request=abc')).toEqual({ kind: 'request', id: 'abc' })
    expect(connectStep('?error=invalid_request&error_description=Unknown+program.')).toEqual({ kind: 'error', message: 'Unknown program.' })
    expect(connectStep('')).toEqual({ kind: 'none' })
  })
})
