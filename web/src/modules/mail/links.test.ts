import { describe, expect, it } from 'vitest'
import { parseRoute } from '../../shared/routing/index.ts'
import { connectHref, forwardingHref, importHref, newForwardingHref } from './links.ts'

const mailbox = { domain: 'example.com', local_part: 'anna' }

describe('the pages of their own', () => {
  it('give importing mail and connecting a device an address under the mailbox', () => {
    expect(importHref(mailbox)).toBe('#/domains/example.com/mailboxes/anna/import')
    expect(importHref(mailbox, 'job1')).toBe('#/domains/example.com/mailboxes/anna/import?upload=job1')
    expect(connectHref(mailbox)).toBe('#/domains/example.com/mailboxes/anna/connect')
    expect(connectHref(mailbox, true)).toBe('#/domains/example.com/mailboxes/anna/connect?created=1')
  })

  it('name a forwarding by its address, the catch-all included, and read it back', () => {
    expect(newForwardingHref('example.com')).toBe('#/domains/example.com/forwarding/new')
    const one = forwardingHref({ domain: 'example.com', address: 'sales@example.com' })
    expect(one).toBe('#/domains/example.com/forwarding/sales@example.com')
    expect(parseRoute(one).segments).toEqual(['domains', 'example.com', 'forwarding', 'sales@example.com'])
    const all = forwardingHref({ domain: 'example.com', address: '*@example.com' })
    expect(parseRoute(all).segments).toEqual(['domains', 'example.com', 'forwarding', '*@example.com'])
    // An address that looks like a path or a query stays one segment.
    const odd = forwardingHref({ domain: 'example.com', address: 'a?b/c@example.com' })
    expect(parseRoute(odd).segments).toEqual(['domains', 'example.com', 'forwarding', 'a?b/c@example.com'])
    // Every @ stays readable, also in a quoted local part.
    const quoted = forwardingHref({ domain: 'example.com', address: '"a@b"@example.com' })
    expect(quoted).not.toContain('%40')
    expect(parseRoute(quoted).segments).toEqual(['domains', 'example.com', 'forwarding', '"a@b"@example.com'])
  })
})
