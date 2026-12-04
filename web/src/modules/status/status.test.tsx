import type { QueryClient } from '@tanstack/react-query'
import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../../shared/api/index.ts'
import de from '../../shared/i18n/lang/de.json'
import { setCurrentIntl, toMessages, type Catalog } from '../../shared/i18n/messages.ts'
import { createTestQueryClient, withQuery } from '../../shared/query/testing.tsx'
import { mailHealthKey, settingsKey, type MailHealth } from '../../shared/settings/index.ts'
import { settingsFixture } from '../../shared/settings/testing.ts'
import { buttonsOf, textOf } from '../../shared/testing.ts'
import { listenerName, serviceStatusKey, type ServiceStatus } from './api.ts'
import { StatusPage } from './StatusPage.tsx'

const request = vi.hoisted(() => vi.fn())
vi.mock('../../shared/api/index.ts', async (original) => ({
  ...(await original<typeof import('../../shared/api/index.ts')>()),
  request,
}))

const { getServiceStatus } = await import('./api.ts')

const settings = settingsFixture({ mail_host: 'mail.example.com', postmaster_address: 'postmaster@example.com' })
// The key MailHealthList asks with for these settings.
const healthKey = [...mailHealthKey, 'mail.example.com|postmaster@example.com|zen.spamhaus.org']

const running: ServiceStatus = {
  mail_host: 'mail.example.com',
  service_set_up: true,
  reachable: true,
  in_sync: true,
  problem: '',
  listeners: [
    { name: 'smtp', address: ':25', listening: true, error: '' },
    { name: 'imaps', address: ':993', listening: true, error: '' },
  ],
  certificate_expires: '2027-02-01T00:00:00Z',
  queue_length: 1234,
}

const healthy: MailHealth = {
  mail_host: 'mail.example.com',
  checks: [
    { id: 'service', state: 'ok', found: [], expected: [], detail: '' },
    { id: 'mail_host_dns', state: 'ok', found: [], expected: [], detail: '' },
  ],
}

type Answers = { service?: ServiceStatus | Error; health?: MailHealth | Error; settings?: boolean }

// Fills in what the server answered (or leaves it pending), then renders the page as it shows.
async function page({ service, health, settings: withSettings = true }: Answers = {}) {
  const client: QueryClient = createTestQueryClient()
  if (withSettings) client.setQueryData(settingsKey, settings)
  for (const [key, answer] of [[serviceStatusKey, service], [healthKey, health]] as const) {
    if (answer instanceof Error) {
      await client.prefetchQuery({ queryKey: key, queryFn: () => Promise.reject(answer) })
      // Shown as it is after the failed load, instead of loading again for the first render.
      client.setQueryDefaults(key, { retryOnMount: false })
    } else if (answer) client.setQueryData(key, answer)
  }
  const html = renderToStaticMarkup(withQuery(<StatusPage />, client))
  return { html, text: textOf(html) }
}

beforeEach(() => {
  request.mockReset()
})

describe('the server status page', () => {
  it('says the mail service runs when all is fine', async () => {
    const { html, text } = await page({ service: running, health: healthy })
    expect(html).toContain('<h1>Server status</h1>')
    expect(html).toMatch(/data-tone="positive"[^>]*>.*?Running/)
    expect(text).toContain('The mail service runs with the latest changes.')
    expect(text).toContain('Waiting to be sent 1,234')
    expect(text).toContain('Certificate valid until Feb 1, 2027')
    expect(text).toContain('Name mail.example.com')
    expect(text).toContain('Receiving mail from other servers :25 , accepting connections')
    expect(text).toContain('Reading mail in mail programs :993')
    expect(text).not.toContain('Not accepting connections')
    expect(text).toContain('The mail service runs. Fine')
    expect(text).toContain('mail.example.com points to this server. Fine')
    expect(buttonsOf(html)).toEqual(['Ask again', 'Check again'])
  })

  it('warns while the mail service catches up with changes', async () => {
    const { html, text } = await page({ service: { ...running, in_sync: false }, health: healthy })
    expect(html).toMatch(/data-tone="warning"[^>]*>.*?Catching up/)
    expect(text).toContain('hasn’t taken over the latest changes yet')
  })

  it('warns when the mail service does not answer, and shows why', async () => {
    const { html, text } = await page({
      service: { ...running, reachable: false, problem: 'dial unix admin.sock: connection refused' },
      health: healthy,
    })
    expect(html).toMatch(/data-tone="warning"[^>]*>.*?Can&#x27;t be reached/)
    expect(text).toContain('No mail is received or sent until it does.')
    expect(html).toContain('<p class="notice">dial unix admin.sock: connection refused</p>')
  })

  it('says when the server runs without a mail service', async () => {
    const { html, text } = await page({ service: { ...running, service_set_up: false, mail_host: '', certificate_expires: null }, health: healthy })
    expect(html).toMatch(/data-tone="neutral"[^>]*>.*?Not running/)
    expect(text).toContain('This server runs without its mail service.')
    expect(text).toContain('Certificate valid until —')
    expect(text).toContain('Name Not set')
  })

  it('names a connection that is not accepted, with the reason', async () => {
    const { text } = await page({
      service: {
        ...running,
        listeners: [
          { name: 'smtp', address: ':25', listening: false, error: 'address already in use' },
          { name: 'submission', address: ':587', listening: false, error: '' },
        ],
      },
      health: healthy,
    })
    expect(text).toContain('Receiving mail from other servers :25 address already in use')
    expect(text).toContain('Sending from mail programs :587 Not accepting connections')
    expect(text).not.toContain('accepting connections ,')
  })

  it('shows checks that need fixing next to the fine ones', async () => {
    const { html, text } = await page({
      service: running,
      health: {
        mail_host: 'mail.example.com',
        checks: [...healthy.checks, { id: 'outbound_port', state: 'error', found: [], expected: [], detail: 'port 25 is blocked' }],
      },
    })
    expect(text).toContain("This server can't reach other mail servers. Needs fixing")
    expect(text).toContain('port 25 is blocked')
    expect(html.match(/data-tone="warning"/g)).toHaveLength(1)
  })

  it('shows loading while the answers are on their way', async () => {
    const { html, text } = await page({ settings: false })
    expect(text).toContain('Asking the mail service…')
    expect(text).toContain('Loading…')
    expect(html.match(/role="status"/g)).toHaveLength(2)
    expect(text).not.toContain('Running')
  })

  it('checks the mail server once the settings are there', async () => {
    const { text } = await page({ service: running })
    expect(text).toContain('Checking the mail server…')
  })

  it('says when the mail service could not be asked, and offers to try again', async () => {
    const { html, text } = await page({ service: new ApiError(502, 'the mail service did not answer'), health: healthy })
    expect(text).toContain("Couldn't ask the mail service")
    expect(text).toContain('the mail service did not answer')
    expect(buttonsOf(html)).toContain('Try again')
    expect(text).not.toContain('Waiting to be sent')
    // The checks are their own part of the page and still show.
    expect(text).toContain('The mail service runs. Fine')
  })

  it('never shows the details of an unexpected failure', async () => {
    const { text } = await page({ service: new TypeError("Cannot read properties of undefined (reading 'x')"), health: healthy })
    expect(text).toContain('Something went wrong. Try again.')
    expect(text).not.toContain('undefined')
  })

  it('says when the checks could not be made', async () => {
    const { text } = await page({ service: running, health: new ApiError(500, 'lookup failed') })
    expect(text).toContain("Couldn't check the mail server.")
    expect(text).toContain('lookup failed')
  })
})

describe('the answer about the mail service', () => {
  it('fills in what an older server leaves out', async () => {
    request.mockResolvedValue({ ...running, listeners: null, problem: null, queue_length: undefined })
    const status = await getServiceStatus()
    expect(request).toHaveBeenCalledWith('/mail/status')
    expect(status).toMatchObject({ listeners: [], problem: '', queue_length: 0 })
  })
})

describe('listenerName', () => {
  it('says what a connection is for, whatever the case', () => {
    expect(listenerName('SMTP')).toBe('Receiving mail from other servers')
    expect(listenerName('submissions')).toBe('Sending from mail programs (encrypted)')
    expect(listenerName('imap')).toBe(listenerName('imaps'))
    expect(listenerName('sieve')).toBe('Filters from mail programs')
  })

  it('keeps a name it does not know', () => {
    expect(listenerName('caldav')).toBe('caldav')
  })
})

describe('in German', () => {
  afterEach(() => {
    setCurrentIntl('en', {})
  })

  it('says in German when the checks could not be made', async () => {
    setCurrentIntl('de', toMessages(de as Catalog))
    const { text } = await page({ service: running, health: new ApiError(500, 'lookup failed') })
    expect(text).not.toContain("Couldn't check the mail server")
    expect(text).toContain('lookup failed')
  })
})
