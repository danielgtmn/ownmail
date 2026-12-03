import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { CopyAll } from './RecordsSection.tsx'
import type { MailRecords } from './types.ts'

const records: MailRecords = {
  domain: 'example.com',
  mail_host: 'mail.example.com',
  records: [],
  ptr: { id: 'ptr', state: 'ok', found: [], expected: [], detail: '' },
  can_apply: false,
  zone_file: '$ORIGIN example.com.\n',
  agent_instructions: 'Set up the DNS records…',
}

describe('copying every record that needs a change', () => {
  it('offers both, and warns that an import can replace the zone', () => {
    const html = renderToStaticMarkup(<CopyAll data={records} />)
    expect(html).toContain('Copy for an AI assistant')
    expect(html).toContain('Copy as zone file')
    expect(html).toContain('replace every existing record')
  })

  it('offers only what there is', () => {
    const html = renderToStaticMarkup(<CopyAll data={{ ...records, zone_file: '' }} />)
    expect(html).toContain('Copy for an AI assistant')
    expect(html).not.toContain('Copy as zone file')
  })

  it('shows nothing when every record is in place', () => {
    expect(renderToStaticMarkup(<CopyAll data={{ ...records, zone_file: '', agent_instructions: '' }} />)).toBe('')
  })
})
