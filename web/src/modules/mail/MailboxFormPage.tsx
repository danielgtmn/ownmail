import type { ReactNode } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useQuery } from '../../shared/query/index.ts'
import { hrefFor } from '../../shared/routing/index.ts'
import { ArrowLeftIcon, EmptyState, ErrorState, LoadingState, PageHeader } from '../../shared/ui/index.ts'
import { getMailDomain, listMailboxes } from './api.ts'
import { mailboxHref } from './links.ts'
import { mailKeys } from './queries.ts'
import type { MailDomain, Mailbox } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

// The frame of a page of its own about one mailbox (importing mail, connecting a device): it loads the
// mailbox, links back to its page and holds the form in one card.
export function MailboxFormPage({
  domain,
  localPart,
  title,
  description,
  children,
}: {
  domain: string
  localPart: string
  title: (mailbox: Mailbox) => string
  description: (mailbox: Mailbox) => string
  children: (loaded: { mailbox: Mailbox; mail: MailDomain }) => ReactNode
}) {
  const resource = useQuery({ queryKey: mailKeys.domain(domain), queryFn: () => getMailDomain(domain) })
  const mailboxes = useQuery({ queryKey: mailKeys.mailboxes(domain), queryFn: () => listMailboxes(domain) })
  const address = `${localPart}@${domain}`
  const mailbox = mailboxes.status === 'success' ? mailboxes.data.find((candidate) => candidate.local_part === localPart) : undefined
  const heading = mailbox ? title(mailbox) : null
  usePageTitle(heading ? `${heading} · ${address}` : address)

  if (resource.status === 'pending' || mailboxes.status === 'pending') return <LoadingState label={t({ defaultMessage: 'Loading the mailbox…' })} />
  if (resource.status === 'error' || mailboxes.status === 'error') {
    const failed = resource.status === 'error' ? resource : mailboxes
    return (
      <ErrorState
        title={t({ defaultMessage: "Couldn't load the mailbox" })}
        message={errorMessage(failed.error)}
        onRetry={() => {
          void resource.refetch()
          void mailboxes.refetch()
        }}
      />
    )
  }
  if (!mailbox) {
    return (
      <EmptyState
        title={t({ defaultMessage: 'No such mailbox' })}
        description={t({ defaultMessage: '{address} has no mailbox on this server.' }, { address })}
        action={<a href={hrefFor('domains', domain)}>Show the mailboxes of {domain}</a>}
      />
    )
  }
  return (
    <>
      <PageHeader
        back={
          <a className="inline-link" href={mailboxHref(mailbox)}>
            <ArrowLeftIcon />
            {mailbox.address}
          </a>
        }
        title={title(mailbox)}
        description={description(mailbox)}
      />
      <div className="section mail-page-form">{children({ mailbox, mail: resource.data })}</div>
    </>
  )
}
