import type { ModuleProps } from '../types.ts'
import { MailboxPage } from './MailboxPage.tsx'
import { MailDomainPage, type DomainTab } from './MailDomainPage.tsx'
import { MailDomainsList } from './MailDomainsList.tsx'

const TABS: DomainTab[] = ['dns', 'settings']

// #/domains, #/domains/<domain>[/dns|/settings], #/domains/<domain>/mailboxes/<local part>
export function MailPage({ segments }: ModuleProps) {
  const [raw, sub, localPart] = segments
  if (!raw) return <MailDomainsList />
  const domain = raw.toLowerCase()
  if (sub === 'mailboxes' && localPart) {
    return <MailboxPage key={`${domain}/${localPart}`} domain={domain} localPart={localPart.toLowerCase()} />
  }
  const tab = TABS.find((candidate) => candidate === sub) ?? 'addresses'
  return <MailDomainPage key={domain} domain={domain} tab={tab} />
}
