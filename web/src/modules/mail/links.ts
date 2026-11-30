import { hrefFor } from '../../shared/routing/index.ts'
import type { Mailbox } from './types.ts'

// The address of a mailbox's own page.
export const mailboxHref = (mailbox: Pick<Mailbox, 'domain' | 'local_part'>) =>
  hrefFor('domains', mailbox.domain, 'mailboxes', mailbox.local_part)
