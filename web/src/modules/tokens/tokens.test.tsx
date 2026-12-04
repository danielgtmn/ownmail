import { MutationObserver } from '@tanstack/react-query'
import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../../shared/api/index.ts'
import { createTestQueryClient, withQuery } from '../../shared/query/testing.tsx'
import { buttonsOf, textOf } from '../../shared/testing.ts'
import { addToken, disconnect, removeToken } from './actions.ts'
import { tokensKey } from './api.ts'
import { connectedProgramsKey, type ConnectedProgram } from './connect.ts'
import { SecretDialog } from './SecretDialog.tsx'
import { TokenFormDialog } from './TokenFormDialog.tsx'
import { TokensPage } from './TokensPage.tsx'
import type { CreatedToken, NewToken, Token } from './types.ts'

const ui = vi.hoisted(() => ({
  confirm: vi.fn(),
  toast: { success: vi.fn(), error: vi.fn(), warning: vi.fn() },
  request: vi.fn(),
}))
vi.mock('@ui-sdk/react/alert-dialog', async (original) => ({
  ...(await original<typeof import('@ui-sdk/react/alert-dialog')>()),
  confirm: ui.confirm,
}))
vi.mock('@ui-sdk/react/toast', async (original) => ({
  ...(await original<typeof import('@ui-sdk/react/toast')>()),
  toast: ui.toast,
}))
vi.mock('../../shared/api/index.ts', async (original) => ({
  ...(await original<typeof import('../../shared/api/index.ts')>()),
  request: ui.request,
}))

const { createToken, deleteToken } = await import('./api.ts')

const SECRET = 'om_live_5f2c9a7e1b3d4f6a8c0e2b4d6f8a0c2e'

const assistant: Token = {
  id: 'tok1',
  name: 'Assistant',
  access: 'write',
  created_at: '2026-11-20T10:00:00Z',
  last_used_at: null,
  expires_at: '2027-02-18T10:00:00Z',
  expired: false,
  may_forward_outside: false,
}

const created: CreatedToken = { ...assistant, token: SECRET }

const claude: ConnectedProgram = {
  program: { id: 'p1', name: 'Claude', self_registered: true },
  access: 'read',
  may_forward_outside: false,
  connected_at: '2026-11-25T09:00:00Z',
}

async function page(tokens: Token[] | Error | null, programs: ConnectedProgram[] = []) {
  const client = createTestQueryClient()
  if (tokens instanceof Error) {
    await client.prefetchQuery({ queryKey: tokensKey, queryFn: () => Promise.reject(tokens) })
    client.setQueryDefaults(tokensKey, { retryOnMount: false })
  } else if (tokens) client.setQueryData(tokensKey, tokens)
  client.setQueryData(connectedProgramsKey, programs)
  const html = renderToStaticMarkup(withQuery(<TokensPage />, client))
  return { html, text: textOf(html) }
}

beforeEach(() => {
  vi.clearAllMocks()
  vi.stubGlobal('window', { location: { origin: 'https://mail.example.com' } })
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('the tokens page', () => {
  it('invites to add the first token', async () => {
    const { html, text } = await page([])
    expect(html).toContain('<h1>Access tokens</h1>')
    expect(text).toContain('No access tokens yet')
    expect(buttonsOf(html)).toEqual(['Add access token'])
  })

  it('lists the tokens with what they may do, and offers deleting each', async () => {
    const { html, text } = await page([assistant, { ...assistant, id: 'tok2', name: 'Old script', access: 'read', expired: true, last_used_at: '2026-11-21T10:00:00Z' }])
    expect(text).toContain('Your tokens')
    expect(text).toContain('Assistant Read and change Forwards only within this server')
    expect(text).toContain('Never used')
    expect(text).toContain('Old script No longer works Read only')
    expect(text).toMatch(/Last used Nov 21, 2026/)
    expect(buttonsOf(html)).toEqual(['Add access token', 'Delete', 'Delete'])
    expect(html).toContain('<span class="visually-hidden"> token Old script</span>')
  })

  it('never shows a secret in the list, also when an answer carries one', async () => {
    const { text } = await page([created])
    expect(text).toContain('Assistant')
    expect(text).not.toContain(SECRET)
    expect(text).not.toContain('Your new token')
  })

  it('shows loading, then a failure with a way to try again', async () => {
    expect((await page(null)).text).toContain('Loading your tokens…')
    const { html, text } = await page(new ApiError(500, 'the database is locked'))
    expect(text).toContain("Couldn't load your tokens")
    expect(text).toContain('the database is locked')
    expect(buttonsOf(html)).toContain('Try again')
    // Without the list, no add button: it would add blindly.
    expect(buttonsOf(html)).not.toContain('Add access token')
  })

  it('lists connected programs with a way to disconnect them', async () => {
    const { html, text } = await page([], [claude])
    expect(text).toContain('Connected programs')
    expect(text).toContain('Claude Read only')
    expect(text).toContain('Name given by the program itself')
    expect(buttonsOf(html)).toContain('Disconnect')
  })

  it('says where to connect a program when none is', async () => {
    const { html } = await page([])
    expect(html).toContain('<code class="token-address">https://mail.example.com/api/mcp</code>')
  })
})

describe('a new token', () => {
  it('says the token is shown only once, before it is made', () => {
    const html = renderToStaticMarkup(withQuery(<TokenFormDialog open onOpenChange={() => {}} onSubmit={() => Promise.resolve()} />))
    expect(textOf(html)).toContain("You'll see it once, right after you add it.")
    expect(buttonsOf(html)).toContain('Add access token')
  })

  it('shows its secret once, with where to use it', () => {
    const html = renderToStaticMarkup(<SecretDialog name="Assistant" secret={SECRET} onClose={() => {}} />)
    const text = textOf(html)
    expect(html).toContain(`value="${SECRET}"`)
    expect(html).toMatch(/<input[^>]*readOnly=""|<input[^>]*readonly=""/i)
    expect(text).toContain('Copy the token for “Assistant” now and keep it somewhere safe. It will not be shown again.')
    expect(text).toContain('https://mail.example.com/api/mcp')
    expect(buttonsOf(html)).toEqual(['Copy', 'Copy token', "I've saved it"])
  })

  it('shows nothing once it was closed', () => {
    const html = renderToStaticMarkup(<SecretDialog name="Assistant" secret={null} onClose={() => {}} />)
    expect(html).not.toContain(SECRET)
    expect(textOf(html)).not.toContain('Your new token')
  })

  it('stays open when clicked beside it, so the secret is not lost by accident', () => {
    const onClose = vi.fn()
    const dialog = SecretDialog({ name: 'Assistant', secret: SECRET, onClose })
    const onOpenChange = dialog.props.onOpenChange as (open: boolean, details: { reason: string; cancel: () => void }) => void
    const cancel = vi.fn()
    onOpenChange(false, { reason: 'outside-press', cancel })
    expect(cancel).toHaveBeenCalled()
    expect(onClose).not.toHaveBeenCalled()
    onOpenChange(false, { reason: 'close-press', cancel: vi.fn() })
    expect(onClose).toHaveBeenCalledOnce()
  })

  it('hands the secret over once and does not keep it with the change', async () => {
    ui.request.mockResolvedValue(created)
    const client = createTestQueryClient()
    // The page's mutation: the answer is not kept once nothing watches it.
    const mutation = new MutationObserver(client, { mutationFn: (input: NewToken) => createToken(input), gcTime: 0 })
    const show = vi.fn()
    const input: NewToken = { name: 'Assistant', access: 'write', expires_in_days: 90, may_forward_outside: false }
    await addToken(input, { mutateAsync: (v) => mutation.mutate(v), reset: () => mutation.reset() }, show)
    expect(ui.request).toHaveBeenCalledWith('/tokens', { method: 'POST', body: input })
    expect(show).toHaveBeenCalledExactlyOnceWith('Assistant', SECRET)
    expect(mutation.getCurrentResult().data).toBeUndefined()
    // Dropped right after (gcTime 0), with nothing left that holds the secret.
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(client.getMutationCache().getAll()).toEqual([])
    expect(JSON.stringify(client.getMutationCache().getAll().map((m) => m.state))).not.toContain(SECRET)
  })

  it('shows nothing when it could not be made, and leaves the failure to the form', async () => {
    const show = vi.fn()
    const failure = new ApiError(400, 'a token with this name exists')
    await expect(addToken({ name: 'Assistant', access: 'read', expires_in_days: null, may_forward_outside: false }, { mutateAsync: () => Promise.reject(failure), reset: vi.fn() }, show)).rejects.toBe(failure)
    expect(show).not.toHaveBeenCalled()
  })
})

describe('deleting a token', () => {
  it('asks first, saying programs are turned away', async () => {
    ui.confirm.mockResolvedValue(false)
    const save = vi.fn()
    expect(await removeToken(assistant, save)).toBe(false)
    expect(ui.confirm).toHaveBeenCalledWith({
      title: 'Delete Assistant?',
      description: "Programs that use this token are turned away right away. This can't be undone.",
      confirmLabel: 'Delete token',
      cancelLabel: 'Cancel',
    })
    expect(save).not.toHaveBeenCalled()
  })

  it('deletes it once confirmed and says so', async () => {
    ui.confirm.mockResolvedValue(true)
    ui.request.mockResolvedValue(undefined)
    expect(await removeToken(assistant, (id) => deleteToken(id))).toBe(true)
    expect(ui.request).toHaveBeenCalledWith('/tokens/tok1', { method: 'DELETE' })
    expect(ui.toast.success).toHaveBeenCalledWith('Assistant was deleted.')
  })

  it('does not say it was deleted when it failed', async () => {
    ui.confirm.mockResolvedValue(true)
    expect(await removeToken(assistant, () => Promise.reject(new ApiError(500, 'x')))).toBe(false)
    expect(ui.toast.success).not.toHaveBeenCalled()
  })
})

describe('disconnecting a program', () => {
  it('asks first and does nothing when cancelled', async () => {
    ui.confirm.mockResolvedValue(false)
    const save = vi.fn()
    expect(await disconnect(claude.program, save)).toBe(false)
    expect(ui.confirm).toHaveBeenCalledWith(expect.objectContaining({ title: 'Disconnect Claude?', confirmLabel: 'Disconnect' }))
    expect(save).not.toHaveBeenCalled()
  })

  it('disconnects once confirmed and says so', async () => {
    ui.confirm.mockResolvedValue(true)
    const save = vi.fn(() => Promise.resolve())
    expect(await disconnect(claude.program, save)).toBe(true)
    expect(save).toHaveBeenCalledWith('p1')
    expect(ui.toast.success).toHaveBeenCalledWith('Claude was disconnected.')
  })
})
