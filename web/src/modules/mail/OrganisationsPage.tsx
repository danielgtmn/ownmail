import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { DialogClose } from '@ui-sdk/react/dialog'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { toast } from '@ui-sdk/react/toast'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { ADD, AREA } from '../../shared/areas/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useMutation, useQuery, wentThrough } from '../../shared/query/index.ts'
import { hrefFor } from '../../shared/routing/index.ts'
import { EmptyState, ErrorState, FormDialog, LoadingState, PageHeader, RowActions } from '../../shared/ui/index.ts'
import { createOrganisation, deleteOrganisation, listOrganisations, renameOrganisation } from './api.ts'
import { InlineTextForm } from './InlineText.tsx'
import { mailKeys } from './queries.ts'
import { boundaryText, ORGANISATION_NAME_MAX, validateOrganisationName } from './rules.ts'
import type { MailOrganisation } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

function AddForm({ onSubmit }: { onSubmit: (name: string) => Promise<void> }) {
  const [name, setName] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const problem = validateOrganisationName(name)
    if (problem) {
      setError(problem)
      return
    }
    setBusy(true)
    try {
      await onSubmit(name.trim())
    } catch (failure) {
      setError(errorMessage(failure))
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      <Field name="organisation_name" invalid={error ? true : undefined}>
        <FieldLabel>{t({ defaultMessage: 'Name of the organisation' })}</FieldLabel>
        <Input
          value={name}
          placeholder={t({ defaultMessage: 'Example Ltd' })}
          maxLength={ORGANISATION_NAME_MAX}
          autoComplete="off"
          autoFocus
          onValueChange={(value) => {
            setName(value)
            setError(null)
          }}
        />
        <FieldDescription>{t({ defaultMessage: "Usually the name of the company. Add domains to it on each domain's Settings page." })}</FieldDescription>
        {error ? <FieldError match>{error}</FieldError> : null}
      </Field>
      <div className="form-actions">
        <DialogClose disabled={busy}>{t({ defaultMessage: 'Cancel' })}</DialogClose>
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? t({ defaultMessage: 'Adding…' }) : ADD.organisation}
        </Button>
      </div>
    </form>
  )
}

export function OrganisationsPage() {
  const organisations = useQuery({ queryKey: mailKeys.organisations, queryFn: listOrganisations })
  const [adding, setAdding] = useState(false)
  const [renaming, setRenaming] = useState<MailOrganisation | null>(null)
  const addOrganisation = useMutation({ mutationFn: createOrganisation })
  const changeName = useMutation({ mutationFn: ({ id, name }: { id: string; name: string }) => renameOrganisation(id, name) })
  const removeOrganisation = useMutation({ mutationFn: deleteOrganisation, meta: { errorToast: true } })
  usePageTitle(AREA.organisations)

  async function add(name: string) {
    await addOrganisation.mutateAsync(name)
    setAdding(false)
    toast.success(t({ defaultMessage: '{name} was added.' }, { name }))
  }

  async function rename(name: string) {
    if (!renaming) return
    if (name !== renaming.name) {
      await changeName.mutateAsync({ id: renaming.id, name })
      toast.success(t({ defaultMessage: 'The organisation is now called {name}.' }, { name }))
    }
    setRenaming(null)
  }

  async function remove(organisation: MailOrganisation) {
    const yes = await confirm({
      title: t({ defaultMessage: 'Delete the organisation {name}?' }, { name: organisation.name }),
      description: t({ defaultMessage: 'Its domains then stand alone; their mailboxes can no longer share with each other.' }),
      confirmLabel: t({ defaultMessage: 'Delete organisation' }),
      cancelLabel: t({ defaultMessage: 'Cancel' }),
    })
    if (!yes) return
    if (await wentThrough(removeOrganisation.mutateAsync(organisation.id))) {
      toast.success(t({ defaultMessage: 'The organisation {name} was deleted.' }, { name: organisation.name }))
    }
  }

  const addButton = (
    <Button data-variant="solid" onClick={() => setAdding(true)}>
      {ADD.organisation}
    </Button>
  )
  const list = organisations.status === 'success' ? organisations.data : []

  return (
    <>
      <PageHeader title={AREA.organisations} description={boundaryText()} actions={list.length > 0 ? addButton : null} />
      {organisations.status === 'pending' ? <LoadingState label={t({ defaultMessage: 'Loading organisations…' })} /> : null}
      {organisations.status === 'error' ? (
        <ErrorState
          title={t({ defaultMessage: "Couldn't load the organisations" })}
          message={errorMessage(organisations.error)}
          onRetry={() => organisations.refetch()}
        />
      ) : null}
      {organisations.status === 'success' && list.length === 0 ? (
        <EmptyState
          title={t({ defaultMessage: 'No organisations yet' })}
          description={t({ defaultMessage: 'Group the domains of one company, so their mailboxes can share mail, calendars and contacts.' })}
          action={addButton}
        />
      ) : null}
      {list.length > 0 ? (
        <ul className="record-list" aria-label={AREA.organisations}>
          {list.map((organisation) => (
            <li className="record-row organisation-row" key={organisation.id}>
              <div className="record-main">
                {renaming?.id === organisation.id ? (
                  <InlineTextForm
                    label={t({ defaultMessage: 'Name of the organisation' })}
                    current={organisation.name}
                    maxLength={ORGANISATION_NAME_MAX}
                    description={t({ defaultMessage: 'The new name is shown for every domain of the organisation.' })}
                    validate={validateOrganisationName}
                    saveLabel={t({ defaultMessage: 'Rename' })}
                    onSave={rename}
                    onCancel={() => setRenaming(null)}
                  />
                ) : (
                  <h2 className="record-title">{organisation.name}</h2>
                )}
                {organisation.domains.length > 0 ? (
                  <ul className="record-facts">
                    {organisation.domains.map((domain) => (
                      <li key={domain}>
                        <a href={hrefFor('domains', domain, 'settings')}>{domain}</a>
                      </li>
                    ))}
                  </ul>
                ) : (
                  <p className="muted record-note">{t({ defaultMessage: "No domains yet. Add one on a domain's Settings page." })}</p>
                )}
                {organisation.own === false ? (
                  <p className="muted record-note">{t({ defaultMessage: "It also has domains you don't manage, so an administrator of the whole server changes it." })}</p>
                ) : null}
              </div>
              {organisation.own === false ? null : (
                <RowActions
                  subject={organisation.name}
                  more={[{ id: 'delete', label: t({ defaultMessage: 'Delete organisation' }), destructive: true, onSelect: () => remove(organisation) }]}
                >
                  {renaming?.id === organisation.id ? null : (
                    <Button onClick={() => setRenaming(organisation)}>
                      {t({ defaultMessage: 'Rename' })}<span className="visually-hidden"> {organisation.name}</span>
                    </Button>
                  )}
                </RowActions>
              )}
            </li>
          ))}
        </ul>
      ) : null}
      <FormDialog open={adding} onOpenChange={setAdding} title={ADD.organisation} description={boundaryText()}>
        <AddForm onSubmit={add} />
      </FormDialog>
    </>
  )
}
