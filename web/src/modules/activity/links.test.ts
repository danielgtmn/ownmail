import { describe, expect, it } from 'vitest'
import { activityLink, splitAtTarget } from './links.ts'

describe('activityLink', () => {
  it('links what still exists', () => {
    expect(activityLink({ action: 'mail.mailbox.create', target: 'anna@shop.example.co.uk' })).toBe('#/domains/shop.example.co.uk')
    expect(activityLink({ action: 'mail.domain.enable', target: 'example.org' })).toBe('#/domains/example.org')
    expect(activityLink({ action: 'mail.alias.create', target: '*@example.org' })).toBe('#/domains/example.org')
    expect(activityLink({ action: 'mail.delivery.not-forwarded', target: 'a@example.org' })).toBe('#/domains/example.org')
    expect(activityLink({ action: 'mail.organisation.rename', target: 'Acme' })).toBe('#/organisations')
    expect(activityLink({ action: 'admin.create', target: 'anna@example.org' })).toBe('#/admins')
  })

  it('links nothing that was removed or has no page', () => {
    expect(activityLink({ action: 'mail.mailbox.delete', target: 'a@example.org' })).toBeNull()
    expect(activityLink({ action: 'admin.delete', target: 'anna@example.org' })).toBeNull()
    expect(activityLink({ action: 'mail.blocklist.refused', target: 'zen.spamhaus.org' })).toBeNull()
    expect(activityLink({ action: 'mail.listener.failed', target: 'smtp' })).toBeNull()
    expect(activityLink({ action: 'mail.mailbox.blocked', target: '0c4f9a2e' })).toBeNull()
    expect(activityLink({ action: 'session.create', target: '' })).toBeNull()
  })
})

describe('splitAtTarget', () => {
  it('finds the target after the actor', () => {
    expect(splitAtTarget('blog created the site blog', 'blog', 4)).toEqual(['blog created the site ', 'blog', ''])
    expect(splitAtTarget('root changed the forwarding of all other addresses @x.org', '*@x.org')).toEqual([
      'root changed the forwarding of ',
      'all other addresses @x.org',
      '',
    ])
    expect(splitAtTarget('root made a change', 'blog')).toBeNull()
  })
})
