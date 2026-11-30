import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vitest'
import { createTestQueryClient, withQuery } from '../../shared/query/testing.tsx'
import { settingsKey } from '../../shared/settings/index.ts'
import { settingsFixture } from '../../shared/settings/testing.ts'
import { updatesKey, type UpdateInfo } from '../../shared/updates/index.ts'
import { cancelOnEscape } from './inline.ts'
import { SettingsPage } from './SettingsPage.tsx'
import { UpdatesSection } from './UpdatesPage.tsx'

const updates: UpdateInfo = {
  version: '1.2.0',
  development: false,
  check_enabled: true,
  check_locked: false,
  checked_at: null,
  check_error: '',
  latest: null,
  available: false,
  method: 'hook',
  methods: ['container', 'hook', 'manual'],
  updater_seen: null,
  updater_running: true,
  hook_url: 'https://deploy.example.com/api/v1/deploy?uuid=secret-part',
  hook_token: true,
  last: null,
  in_progress: false,
}

function page(render: () => React.ReactNode, data: Array<[readonly unknown[], unknown]>) {
  const client = createTestQueryClient()
  for (const [key, value] of data) client.setQueryData(key, value)
  return renderToStaticMarkup(withQuery(render(), client))
}

describe('the mail server settings', () => {
  const html = page(() => <SettingsPage segments={[]} />, [
    [settingsKey, settingsFixture({ mail_host: 'mail.example.com', mail_greylisting: true })],
  ])

  it('shows the spam checks as a form on the page, with nothing to save yet', () => {
    expect(html).toContain('Lists of known spam senders')
    expect(html).toContain('Points for Junk')
    expect(html).toContain('Hold back first mail from unknown servers')
    expect(html).toMatch(/<button[^>]*disabled[^>]*>Save spam checks<\/button>/)
    expect(html).not.toContain('Undo changes')
    expect(html).not.toContain('Change<span class="visually-hidden"> spam checks')
  })

  it('shows the single values with a button that changes them in place', () => {
    expect(html).toContain('<code>mail.example.com</code>')
    for (const label of ['name of the mail server', 'addresses of the server', 'postmaster address', 'e-mail for certificate notices']) {
      expect(html).toContain(`Change<span class="visually-hidden"> ${label}</span>`)
    }
    expect(html).not.toContain('role="dialog"')
  })
})

describe('how this server updates', () => {
  const html = page(() => <UpdatesSection />, [[updatesKey, updates]])

  it('is a form on the page', () => {
    expect(html).toContain('Address of the deploy hook')
    expect(html).toMatch(/<button[^>]*disabled[^>]*>Save<\/button>/)
    expect(html).not.toContain('Change<span')
  })

  it('never shows the saved address of the deploy hook in full, only where it goes', () => {
    expect(html).not.toContain('secret-part')
    expect(html).not.toContain('/api/v1/deploy?uuid=secret')
    expect(html).toContain('https://deploy.example.com')
    expect(html).toContain('with a saved token')
  })

  it('warns about the update container next to its choice', () => {
    expect(html).toContain('whoever takes it over could take over the')
  })
})

describe('cancelOnEscape', () => {
  it('puts the value back on Escape only', () => {
    const done = vi.fn()
    const handler = cancelOnEscape(done)
    const event = (key: string, defaultPrevented = false) =>
      ({ key, defaultPrevented, preventDefault: vi.fn() }) as unknown as React.KeyboardEvent
    handler(event('Enter'))
    handler(event('Escape', true))
    expect(done).not.toHaveBeenCalled()
    handler(event('Escape'))
    expect(done).toHaveBeenCalledOnce()
  })
})
