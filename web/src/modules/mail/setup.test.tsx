import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { createTestQueryClient, withQuery } from '../../shared/query/testing.tsx'
import { ConnectSteps } from './ConnectPage.tsx'
import { AddDomainDialog } from './AddDomainDialog.tsx'
import { MailboxRow } from './MailDomainPage.tsx'
import { mailKeys } from './queries.ts'
import type { MailboxActions } from './mailboxActions.tsx'
import type { Mailbox, MailStatus } from './types.ts'

const mailbox: Mailbox = {
  id: '7',
  address: 'info@example.com',
  domain: 'example.com',
  local_part: 'info',
  quota_bytes: 0,
  send_per_hour: 100,
  send_per_day: 1000,
  created_at: '2026-11-20T10:00:00Z',
  usage: null,
  display_name: '',
  app_passwords_only: false,
  kind: 'personal',
  keep_sent_copy: false,
  shared_with: [],
  access_to: [],
}

const noop = () => {}
const later = async () => {}
const actions: MailboxActions = {
  offerResource: false,
  wholeServer: true,
  setPassword: noop,
  limits: noop,
  addAppPassword: noop,
  refreshImports: noop,
  download: later,
  unblock: later,
  turnOffTwoFactor: later,
  remove: async () => false,
  makeShared: later,
  makePersonal: noop,
  makeResource: later,
  dialogs: null,
}

function row(box: Mailbox) {
  return renderToStaticMarkup(withQuery(<MailboxRow mailbox={box} actions={actions} />))
}

const buttonLabels = (html: string) =>
  [...html.matchAll(/<button[^>]*>(.*?)<\/button>/g)].map((match) => match[1].replace(/<span.*?<\/span>/g, ''))

describe('a mailbox row', () => {
  it('shows one action, links to the mailbox and puts the rest in a More menu', () => {
    const html = row(mailbox)
    expect(buttonLabels(html).filter((label) => label && label !== 'More')).toEqual(['Set password'])
    expect(html).toContain('href="#/domains/example.com/mailboxes/info"')
    expect(html).toContain('More<span class="visually-hidden"> for info@example.com</span>')
    expect(html).not.toContain('Delete')
  })

  it('leads to who may use a shared mailbox instead of a password', () => {
    const html = row({ ...mailbox, kind: 'shared' })
    expect(html).toContain('People with access')
    expect(buttonLabels(html)).not.toContain('Set password')
    expect(html).toContain('Shared')
  })

  it('marks a room', () => {
    const room: Mailbox = {
      ...mailbox,
      kind: 'resource',
      booking: { type: 'room', auto: 'accept', bookers: [], window_days: 365, max_minutes: 480, max_booked_minutes: 2400, capacity: 0 },
    }
    const html = row(room)
    expect(html).toContain('Room')
    expect(html).toContain('Booking and access')
  })

  it('lets a blocked mailbox send again right in the row', () => {
    const blocked = { ...mailbox, usage: { blocked: true } as Mailbox['usage'] }
    expect(buttonLabels(row(blocked))).toContain('Allow sending')
    expect(buttonLabels(row(mailbox))).not.toContain('Allow sending')
  })

  it("doesn't offer it to an administrator of some domains", () => {
    const blocked = { ...mailbox, usage: { blocked: true } as Mailbox['usage'] }
    const html = renderToStaticMarkup(withQuery(<MailboxRow mailbox={blocked} actions={{ ...actions, wholeServer: false }} />))
    expect(buttonLabels(html)).not.toContain('Allow sending')
  })

  it('marks a mailbox that is nearly full, in words next to its address', () => {
    const usage = { used_bytes: 950, messages: 3, blocked: false, blocked_reason: '', blocked_at: null }
    const nearly = row({ ...mailbox, quota_bytes: 1000, usage: { ...usage, nearly_full: true } })
    expect(nearly).toMatch(/<h3[^>]*>.*Nearly full.*<\/h3>/)
    expect(nearly).toContain('data-tone="warning"')
    expect(row({ ...mailbox, quota_bytes: 1000, usage: { ...usage, used_bytes: 1000, nearly_full: true } })).toMatch(/<h3[^>]*>.*>Full<.*<\/h3>/)
    expect(row({ ...mailbox, quota_bytes: 1000, usage: { ...usage, used_bytes: 500, nearly_full: false } })).not.toContain('full')
    expect(row({ ...mailbox, quota_bytes: 0, usage: { ...usage, used_bytes: 5000 } })).not.toContain('full')
  })
})

const status: MailStatus = {
  mail_host: 'mail.example.net',
  service_set_up: true,
  reachable: true,
  in_sync: true,
  problem: '',
  listeners: [],
  certificate_expires: null,
  queue_length: 0,
  client: { server: 'mail.example.net', imap_port: 993, smtp_port: 465, smtp_starttls_port: 587, user_name_is_address: true },
}

function connect(active: boolean, data: MailStatus = status) {
  const client = createTestQueryClient()
  client.setQueryData(mailKeys.status, data)
  return renderToStaticMarkup(withQuery(<ConnectSteps mailbox={mailbox} active={active} onDone={noop} />, client))
}

describe('connecting a device', () => {
  it('offers the Apple setup and the settings with the address as user name', () => {
    const html = connect(true)
    expect(html).toContain('/api/mail/mailboxes/7/apple-profile')
    expect(html).toContain('<code>info@example.com</code>')
    expect(html).toContain('Copy<span class="visually-hidden"> the user name</span>')
    expect(html).not.toContain('receives mail here')
  })

  it('says it works once the domain receives mail', () => {
    expect(connect(false)).toContain('Works once example.com receives mail here.')
  })

  it('says devices cannot connect while the server has no name', () => {
    const html = connect(true, { ...status, client: { ...status.client, server: '' } })
    expect(html).toContain('the mail server has no name')
    expect(html).not.toContain('<dl')
  })
})

describe('adding a domain', () => {
  it('asks for the domain and fills in one from the address', () => {
    const html = renderToStaticMarkup(withQuery(<AddDomainDialog open onOpenChange={noop} initialDomain="example.org" onSubmit={later} />))
    expect(html).toContain('value="example.org"')
    expect(html).toContain('Add domain')
  })
})
