import { hrefFor, hrefWithQuery, replaceHash } from '../../shared/routing/index.ts'
import type { MailAlias, Mailbox } from './types.ts'

type MailboxRef = Pick<Mailbox, 'domain' | 'local_part'>

// The address of a mailbox's own page.
export const mailboxHref = (mailbox: MailboxRef) => hrefFor('domains', mailbox.domain, 'mailboxes', mailbox.local_part)

// The pages of a mailbox for importing mail and connecting a device. upload: a file that was read already,
// to choose its folders; created: the mailbox was just created, so the page says it is ready.
export const importHref = (mailbox: MailboxRef, upload?: string) =>
  upload
    ? hrefWithQuery(['domains', mailbox.domain, 'mailboxes', mailbox.local_part, 'import'], { upload })
    : hrefFor('domains', mailbox.domain, 'mailboxes', mailbox.local_part, 'import')

export const connectHref = (mailbox: MailboxRef, created = false) =>
  created
    ? hrefWithQuery(['domains', mailbox.domain, 'mailboxes', mailbox.local_part, 'connect'], { created: '1' })
    : hrefFor('domains', mailbox.domain, 'mailboxes', mailbox.local_part, 'connect')

// A forwarding's page is named by its whole address (the catch-all is *@domain), so no address can be
// mistaken for "new". The @ stays readable in the address bar.
export const forwardingHref = (alias: Pick<MailAlias, 'domain' | 'address'>) =>
  `${hrefFor('domains', alias.domain, 'forwarding')}/${encodeURIComponent(alias.address).replaceAll('%40', '@')}`

export const newForwardingHref = (domain: string) => hrefFor('domains', domain, 'forwarding', 'new')

// Whether someone got here by moving around in the app, so going back stays in it. Changes the app makes
// to the address itself (clearQuery, replaceHash) are not trusted events and don't count.
let movedInApp = false
if (typeof window !== 'undefined') {
  window.addEventListener('hashchange', (event) => {
    if (event.isTrusted) movedInApp = true
  })
}

type NavigationLike = { canGoBack?: boolean }

// goBack leaves a page of its own (a form with an address) the way someone came: back in the history when
// they came from within the app, otherwise to the page it belongs to, without a new history entry.
export function goBack(fallback: string) {
  const navigation = (window as unknown as { navigation?: NavigationLike }).navigation
  const canGoBack = navigation?.canGoBack ?? true
  if (movedInApp && canGoBack) window.history.back()
  else replaceHash(fallback)
}
