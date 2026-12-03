import { Button } from '@ui-sdk/react/button'
import { toast } from '@ui-sdk/react/toast'
import { useState } from 'react'
import { errorMessage, isSavedButNotApplied } from '../../shared/api/index.ts'
import { ADD, AREA } from '../../shared/areas/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useMutation, useQuery } from '../../shared/query/index.ts'
import { clearQuery, hrefFor, navigate, prefilledDomain, useSearchParams } from '../../shared/routing/index.ts'
import { useSession } from '../../shared/session/index.ts'
import { EmptyState, ErrorState, LoadingState, PageHeader, StatusBadge } from '../../shared/ui/index.ts'
import { AddDomainDialog } from './AddDomainDialog.tsx'
import { enableMailDomain, listMailDomains } from './api.ts'
import { mailKeys } from './queries.ts'
import { domainState } from './rules.ts'

const plural = (count: number, one: string, many: string) => `${count} ${count === 1 ? one : many}`

export function MailDomainsList() {
  const domains = useQuery({ queryKey: mailKeys.domains, queryFn: listMailDomains })
  const addDomain = useMutation({ mutationFn: enableMailDomain })
  const [open, setOpen] = useState(false)
  const query = useSearchParams()
  const wantsNew = query.has('new')
  const prefilled = wantsNew ? prefilledDomain(query) : undefined
  // Domains are added by administrators of the whole server; the others manage the domains they were given.
  const addsDomains = useSession().admin.all_domains
  usePageTitle(AREA.domains)

  async function add(domain: string) {
    try {
      await addDomain.mutateAsync(domain)
      toast.success(`${domain} was added. Enter its records next.`)
    } catch (error) {
      if (!isSavedButNotApplied(error)) throw error
      toast.warning(errorMessage(error))
    }
    setOpen(false)
    clearQuery()
    navigate('domains', domain, 'dns')
  }

  const addButton = (
    <Button data-variant="solid" onClick={() => setOpen(true)}>
      {ADD.domain}
    </Button>
  )
  const list = domains.status === 'success' ? domains.data : []

  return (
    <>
      <PageHeader
        title={AREA.domains}
        description={addsDomains ? 'The domains this server receives and sends mail for.' : 'The domains you manage on this server.'}
        actions={list.length > 0 && addsDomains ? addButton : null}
      />
      {domains.status === 'pending' ? <LoadingState label="Loading domains…" /> : null}
      {domains.status === 'error' ? (
        <ErrorState title="Couldn't load the domains" message={errorMessage(domains.error)} onRetry={() => domains.refetch()} />
      ) : null}
      {domains.status === 'success' && list.length === 0 ? (
        addsDomains ? (
          <EmptyState
            title="No domains yet"
            description="Add a domain of yours to create mailboxes like info@ or you@ on it."
            action={addButton}
          />
        ) : (
          <EmptyState
            title="No domains yet"
            description="An administrator of the whole server chooses the domains you manage. Ask them to give you one."
          />
        )
      ) : null}
      {list.length > 0 ? (
        <ul className="record-list" aria-label={AREA.domains}>
          {list.map((mail) => {
            const state = domainState(mail)
            return (
              <li className="record-row" key={mail.domain}>
                <div className="record-main">
                  <h2 className="record-title">
                    <a href={hrefFor('domains', mail.domain)}>{mail.domain}</a>
                  </h2>
                  <ul className="record-facts">
                    <li>{plural(mail.mailboxes, 'mailbox', 'mailboxes')}</li>
                    <li>{plural(mail.aliases, 'forwarding address', 'forwarding addresses')}</li>
                    {mail.organisation ? <li>{mail.organisation.name}</li> : null}
                  </ul>
                </div>
                <StatusBadge tone={state.tone}>{state.label}</StatusBadge>
              </li>
            )
          })}
        </ul>
      ) : null}
      <AddDomainDialog
        open={addsDomains && (open || wantsNew)}
        onOpenChange={(next) => {
          setOpen(next)
          if (!next) clearQuery()
        }}
        initialDomain={prefilled}
        onSubmit={add}
      />
    </>
  )
}
