import { renderToStaticMarkup } from 'react-dom/server'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../../shared/api/index.ts'
import de from '../../shared/i18n/lang/de.json'
import { setCurrentIntl, toMessages, type Catalog } from '../../shared/i18n/messages.ts'
import { createTestQueryClient, withQuery } from '../../shared/query/testing.tsx'
import { SessionContext } from '../../shared/session/context.ts'
import type { Admin } from '../../shared/session/index.ts'
import { buttonsOf, textOf } from '../../shared/testing.ts'
import { AccessChoice } from './AccessChoice.tsx'
import { AccessDialog } from './AccessDialog.tsx'
import { newAdminErrors } from './access.ts'
import { changeAccess, removeAdmin } from './actions.ts'
import { AddAdminDialog } from './AddAdminDialog.tsx'
import { adminsKey, domainChoicesKey } from './api.ts'
import { AdminsPage } from './AdminsPage.tsx'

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

const { createAdmin, deleteAdmin, listAdmins, listDomainNames, setAdminAccess } = await import('./api.ts')

const me: Admin = {
  id: 'a1',
  email: 'anna@example.com',
  created_at: '2026-11-01T10:00:00Z',
  all_domains: true,
  domains: [],
  two_factor: true,
  notices: true,
}

const ben: Admin = {
  id: 'a2',
  email: 'ben@example.com',
  created_at: '2026-11-20T10:00:00Z',
  all_domains: false,
  domains: ['shop.example', 'example.com'],
  two_factor: false,
  notices: false,
}

function signedIn(children: ReactNode, admin: Admin = me) {
  const session = { admin, refresh: () => Promise.resolve(), signOut: () => Promise.resolve() }
  return <SessionContext.Provider value={session}>{children}</SessionContext.Provider>
}

async function page(admins: Admin[] | Error | null) {
  const client = createTestQueryClient()
  if (admins instanceof Error) {
    await client.prefetchQuery({ queryKey: adminsKey, queryFn: () => Promise.reject(admins) })
    client.setQueryDefaults(adminsKey, { retryOnMount: false })
  } else if (admins) client.setQueryData(adminsKey, admins)
  const html = renderToStaticMarkup(withQuery(signedIn(<AdminsPage segments={[]} />), client))
  return { html, text: textOf(html) }
}

// The part of the page about one administrator, from its heading to the next row.
function rowOf(html: string, email: string): string {
  const start = html.indexOf(`<h3 class="record-title record-email">${email}`)
  if (start < 0) throw new Error(`no row for ${email}`)
  const end = html.indexOf('<li class="record-row"', start)
  return html.slice(start, end < 0 ? undefined : end)
}

// Whether each domain's box is ticked, in the order shown.
const ticks = (html: string) => [...html.matchAll(/role="checkbox"[^>]*aria-checked="(true|false)"/g)].map((match) => match[1] === 'true')

beforeEach(() => {
  vi.clearAllMocks()
})

describe('the list of administrators', () => {
  it('shows everyone who can sign in, with what they manage', async () => {
    const { html, text } = await page([me, ben])
    expect(html).toContain('<h1>Administrators</h1>')
    expect(html).toContain('<h2')
    expect(text).toContain('Who can sign in')
    expect(text).toContain('anna@example.com You')
    expect(text).toContain('Manages the whole server')
    expect(text).toContain('Manages shop.example and example.com')
    expect(textOf(rowOf(html, 'anna@example.com'))).toContain('Signs in with a code from an app')
    expect(textOf(rowOf(html, 'anna@example.com'))).toContain('Gets mails about problems')
    expect(textOf(rowOf(html, 'ben@example.com'))).toContain('Signs in with the password alone')
    expect(textOf(rowOf(html, 'ben@example.com'))).toContain('No mails about problems')
    expect(buttonsOf(html)).toContain('Add administrator')
  })

  it('offers changing and removing another administrator', async () => {
    const row = rowOf((await page([me, ben])).html, 'ben@example.com')
    expect(buttonsOf(row)).toEqual(['Change domains', 'Remove'])
    // Screen readers hear whose row it is.
    expect(row).toContain('<span class="visually-hidden"> of ben@example.com</span>')
    expect(row).toContain('<span class="visually-hidden"> ben@example.com</span>')
  })

  it('never offers removing yourself or changing your own access, only your own sign-in', async () => {
    const row = rowOf((await page([me, ben])).html, 'anna@example.com')
    expect(buttonsOf(row)).not.toContain('Remove')
    expect(buttonsOf(row)).not.toContain('Change domains')
    expect(row).toContain('href="#/admins/two-factor"')
    expect(row).toContain('href="#/admins/notices"')
    expect(textOf(row)).toContain('Two-factor sign-in')
    expect(textOf(row)).toContain('Mails about problems')
  })

  it('shows the sign-in links only on your own row', async () => {
    const row = rowOf((await page([me, ben])).html, 'ben@example.com')
    expect(row).not.toContain('#/admins/two-factor')
    expect(row).not.toContain('#/admins/notices')
    expect(row).not.toContain('>You<')
  })

  it('shows loading, then a failure with a way to try again', async () => {
    expect((await page(null)).text).toContain('Loading administrators…')
    const { html, text } = await page(new ApiError(500, 'the database is locked'))
    expect(text).toContain("Couldn't load the administrators")
    expect(text).toContain('the database is locked')
    expect(buttonsOf(html)).toContain('Try again')
    expect(text).not.toContain('Who can sign in')
  })
})

describe('adding an administrator', () => {
  it('asks for an address, a first password and what they manage', () => {
    const html = renderToStaticMarkup(withQuery(<AddAdminDialog open onOpenChange={() => {}} onSubmit={() => Promise.resolve()} />))
    const text = textOf(html)
    expect(text).toContain('E-mail address')
    expect(text).toContain('Initial password')
    expect(text).toContain('At least 10 characters.')
    expect(text).toContain('The whole server')
    expect(text).toContain('Only some domains')
    expect(buttonsOf(html)).toContain('Add administrator')
  })

  it('says what is missing before sending anything', () => {
    expect(newAdminErrors('', '', { all_domains: false, domains: [] })).toEqual({
      email: 'Enter an e-mail address.',
      password: 'Enter a password.',
      access: 'Choose at least one domain, or let them manage the whole server.',
    })
    expect(newAdminErrors('ben', 'short', { all_domains: true, domains: [] })).toEqual({
      email: 'Enter a valid e-mail address, like name@example.com.',
      password: 'Use at least 10 characters.',
    })
    expect(newAdminErrors(' ben@example.com ', 'a long enough password', { all_domains: false, domains: ['example.com'] })).toEqual({})
  })

  it('sends the address, the password and the access', async () => {
    ui.request.mockResolvedValue(ben)
    await createAdmin('ben@example.com', 'a long enough password', { all_domains: false, domains: ['example.com'] })
    expect(ui.request).toHaveBeenCalledWith('/admins', {
      method: 'POST',
      body: { email: 'ben@example.com', password: 'a long enough password', all_domains: false, domains: ['example.com'] },
    })
  })
})

describe('what an administrator manages', () => {
  function choice(value: { all_domains: boolean; domains: string[] }, domains?: string[]) {
    const client = createTestQueryClient()
    if (domains) client.setQueryData(domainChoicesKey, domains)
    const html = renderToStaticMarkup(withQuery(<AccessChoice value={value} onChange={() => {}} />, client))
    return { html, text: textOf(html) }
  }

  it('hides the domains while they manage the whole server', () => {
    const { text } = choice({ all_domains: true, domains: [] }, ['example.com'])
    expect(text).toContain('The whole server')
    expect(text).toContain('the settings, backups, updates and the other administrators')
    expect(text).not.toContain('example.com')
  })

  it('lists the domains to tick for some domains only, the ticked ones ticked', () => {
    const { html, text } = choice({ all_domains: false, domains: ['shop.example'] }, ['example.com', 'shop.example'])
    expect(text).toContain('Domains example.com shop.example')
    expect(text).toContain('Nothing else on this server shows to them.')
    // In the order shown: example.com, shop.example.
    expect(ticks(html)).toEqual([false, true])
  })

  it('keeps a ticked domain that was deleted meanwhile, so it can be unticked', () => {
    expect(choice({ all_domains: false, domains: ['gone.example'] }, ['example.com']).text).toContain('example.com gone.example')
  })

  it('says when there is no domain to choose yet', () => {
    expect(choice({ all_domains: false, domains: [] }, []).text).toContain('There are no domains yet. Add one first.')
  })

  it('shows a problem with the choice', () => {
    const html = renderToStaticMarkup(
      withQuery(<AccessChoice value={{ all_domains: false, domains: [] }} error="Choose at least one domain." onChange={() => {}} />),
    )
    expect(html).toContain('<p class="form-error" role="alert">Choose at least one domain.</p>')
  })

  it('opens with what they manage now', () => {
    const client = createTestQueryClient()
    client.setQueryData(domainChoicesKey, ['example.com', 'shop.example', 'other.example'])
    const html = renderToStaticMarkup(withQuery(<AccessDialog admin={ben} onOpenChange={() => {}} onSubmit={() => Promise.resolve()} />, client))
    expect(textOf(html)).toContain('What ben@example.com manages')
    expect(textOf(html)).toContain('The change applies at once, also to their access tokens.')
    expect(textOf(html)).toContain('Domains example.com other.example shop.example')
    expect(ticks(html)).toEqual([true, false, true])
    expect(buttonsOf(html)).toEqual(expect.arrayContaining(['Cancel', 'Save']))
  })

  it('sends the change and the list of domains to choose from', async () => {
    ui.request.mockResolvedValue(ben)
    await setAdminAccess('a 2', { all_domains: true, domains: [] })
    expect(ui.request).toHaveBeenCalledWith('/admins/a%202/access', { method: 'PUT', body: { all_domains: true, domains: [] } })
    ui.request.mockResolvedValue([{ domain: 'example.com' }, { domain: 'shop.example' }])
    expect(await listDomainNames()).toEqual(['example.com', 'shop.example'])
    ui.request.mockResolvedValue(null)
    expect(await listDomainNames()).toEqual([])
    expect(await listAdmins()).toEqual([])
  })

  it('says what they manage once it is saved', async () => {
    await changeAccess(ben, () => Promise.resolve({ all_domains: true, domains: [] }))
    expect(ui.toast.success).toHaveBeenCalledWith('ben@example.com manages the whole server now.')
    await changeAccess(ben, () => Promise.resolve({ all_domains: false, domains: ['example.com', 'shop.example'] }))
    expect(ui.toast.success).toHaveBeenLastCalledWith('ben@example.com manages example.com and shop.example now.')
  })

  it('leaves a failed change to the dialog', async () => {
    await expect(changeAccess(ben, () => Promise.reject(new ApiError(403, 'not allowed')))).rejects.toThrow('not allowed')
    expect(ui.toast.success).not.toHaveBeenCalled()
  })
})

describe('removing an administrator', () => {
  it('asks first, naming who and what happens', async () => {
    ui.confirm.mockResolvedValue(false)
    const save = vi.fn()
    expect(await removeAdmin(ben, save)).toBe(false)
    expect(ui.confirm).toHaveBeenCalledWith({
      title: 'Remove ben@example.com?',
      description: 'ben@example.com can no longer sign in here and is signed out everywhere. Mailboxes are not affected.',
      confirmLabel: 'Remove administrator',
      cancelLabel: 'Cancel',
    })
    expect(save).not.toHaveBeenCalled()
    expect(ui.toast.success).not.toHaveBeenCalled()
  })

  it('removes them once confirmed and says so', async () => {
    ui.confirm.mockResolvedValue(true)
    const save = vi.fn((id: string) => deleteAdmin(id))
    ui.request.mockResolvedValue(undefined)
    expect(await removeAdmin(ben, save)).toBe(true)
    expect(ui.request).toHaveBeenCalledWith('/admins/a2', { method: 'DELETE' })
    expect(ui.toast.success).toHaveBeenCalledWith('ben@example.com was removed.')
  })

  it('does not say they were removed when it failed', async () => {
    ui.confirm.mockResolvedValue(true)
    expect(await removeAdmin(ben, () => Promise.reject(new ApiError(409, 'last administrator')))).toBe(false)
    expect(ui.toast.success).not.toHaveBeenCalled()
  })
})

describe('in German', () => {
  beforeEach(() => {
    setCurrentIntl('de', toMessages(de as Catalog))
  })
  afterEach(() => {
    setCurrentIntl('en', {})
  })

  it('names whose access is changed in German', () => {
    const html = renderToStaticMarkup(withQuery(<AccessDialog admin={ben} onOpenChange={() => {}} onSubmit={() => Promise.resolve()} />))
    expect(textOf(html)).toContain('ben@example.com')
    expect(textOf(html)).toContain('Was ben@example.com verwaltet')
  })

  it('says in a whole German sentence what they manage now, nouns capitalised', async () => {
    await changeAccess(ben, () => Promise.resolve({ all_domains: true, domains: [] }))
    expect(ui.toast.success).toHaveBeenCalledWith('ben@example.com verwaltet jetzt den ganzen Server.')
  })
})
