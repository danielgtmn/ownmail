import { afterEach, describe, expect, it, vi } from 'vitest'
import { AccountError, CODE_NEEDED, disableTwoFactor, enableTwoFactor, onSessionEnded, signIn, verifySignIn } from './api.ts'
import { parseAccountRoute, TWO_FACTOR_PATH } from './router.ts'

function respond(status: number, body: unknown) {
  return vi.fn(async (..._args: unknown[]) => new Response(body === undefined ? null : JSON.stringify(body), { status }))
}

afterEach(() => {
  vi.unstubAllGlobals()
  onSessionEnded(null)
})

describe('two-factor sign-in to the mailbox area', () => {
  it('asks for a code after a right password, and signs in with it', async () => {
    vi.stubGlobal('fetch', respond(202, { error: 'Enter the code…', code: 'two_factor_required' }))
    await expect(signIn('anna@example.com', 'right-password')).resolves.toBe(CODE_NEEDED)

    const fetch = respond(200, { address: 'anna@example.com' })
    vi.stubGlobal('fetch', fetch)
    const me = await verifySignIn('123456')
    expect(me.address).toBe('anna@example.com')
    expect(me.app_passwords).toEqual([])
    const [url, init] = fetch.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/account/api/session/two-factor')
    expect(JSON.parse(init.body as string)).toEqual({ code: '123456' })
  })

  it('tells a wrong code from a sign-in that took too long, without ending anything', async () => {
    const ended = vi.fn()
    onSessionEnded(ended)
    vi.stubGlobal('fetch', respond(401, { error: "That code didn't work.", code: 'invalid_code' }))
    await expect(verifySignIn('000000')).rejects.toMatchObject({ status: 401, code: 'invalid_code' })
    vi.stubGlobal('fetch', respond(401, { error: 'This took too long.', code: 'sign_in_expired' }))
    await expect(verifySignIn('000000')).rejects.toMatchObject({ code: 'sign_in_expired' })
    expect(ended).not.toHaveBeenCalled()
  })

  it('ends the page only for an ended session, not for a wrong code', async () => {
    const ended = vi.fn()
    onSessionEnded(ended)
    vi.stubGlobal('fetch', respond(401, { error: "That code didn't work.", code: 'invalid_code' }))
    await expect(disableTwoFactor('000000')).rejects.toBeInstanceOf(AccountError)
    expect(ended).not.toHaveBeenCalled()
    vi.stubGlobal('fetch', respond(401, { error: 'Your session has ended. Sign in again.' }))
    await expect(enableTwoFactor('123456')).rejects.toBeInstanceOf(AccountError)
    expect(ended).toHaveBeenCalledTimes(1)
  })

  it('has a page of its own', () => {
    expect(parseAccountRoute(TWO_FACTOR_PATH, '')).toEqual({ view: 'two-factor' })
    expect(parseAccountRoute('/two-factor/more', '')).toEqual({ view: 'account' })
  })
})
