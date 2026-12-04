import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { DialogClose } from '@ui-sdk/react/dialog'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/react/radio'
import { toast } from '@ui-sdk/react/toast'
import { useState, type FormEvent } from 'react'
import { errorMessage, isSavedButNotApplied } from '../../shared/api/index.ts'
import { useMutation, useQuery, wentThrough } from '../../shared/query/index.ts'
import { ErrorState, FormDialog, LoadingState, Section } from '../../shared/ui/index.ts'
import {
  createOrganisation,
  deleteOrganisation,
  listOrganisations,
  renameOrganisation,
  setDomainOrganisation,
} from './api.ts'
import { InlineTextForm } from './InlineText.tsx'
import { mailKeys } from './queries.ts'
import {
  ORGANISATION_NAME_MAX,
  organisationDomainsText,
  organisationSentence,
  validateOrganisationName,
  boundaryText,
} from './rules.ts'
import type { MailDomain, MailOrganisation } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

// The choice in the dialog: "" stands alone, "new" creates one, anything else is an organisation's id.
const NEW = 'new'

function FormError({ message }: { message?: string }) {
  return message ? (
    <p className="form-error" role="alert">
      {message}
    </p>
  ) : null
}

function organisationHint(organisation: MailOrganisation, domain: string): string {
  const others = organisation.domains.filter((name) => name !== domain)
  return others.length > 0 ? `With ${others.join(', ')}.` : t({ defaultMessage: 'No other domains yet.' })
}

function ChooseForm({ mail, onSubmit }: { mail: MailDomain; onSubmit: (organisation: string) => Promise<void> }) {
  const organisations = useQuery({ queryKey: mailKeys.organisations, queryFn: listOrganisations })
  const [choice, setChoice] = useState(mail.organisation?.id ?? '')
  const [name, setName] = useState('')
  // An organisation created by an earlier try whose grouping failed; used again instead of a second one.
  const [created, setCreated] = useState<{ name: string; id: string } | null>(null)
  const [errors, setErrors] = useState<{ name?: string; form?: string }>({})
  const [busy, setBusy] = useState(false)
  const addOrganisation = useMutation({ mutationFn: createOrganisation })
  // Joining shares with every domain of an organisation, so only those the person may change are offered;
  // the current one stays shown.
  const list = (organisations.status === 'success' ? organisations.data : []).filter(
    (organisation) => organisation.own !== false || organisation.id === mail.organisation?.id,
  )

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (choice === NEW) {
      const found = validateOrganisationName(name)
      if (found) {
        setErrors({ name: found })
        return
      }
    }
    setErrors({})
    setBusy(true)
    try {
      let id = choice
      if (choice === NEW) {
        const wanted = name.trim()
        if (created && created.name === wanted) {
          id = created.id
        } else {
          const organisation = await addOrganisation.mutateAsync(wanted)
          setCreated({ name: wanted, id: organisation.id })
          id = organisation.id
        }
      }
      await onSubmit(id)
    } catch (failure) {
      setErrors({ form: errorMessage(failure) })
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      {organisations.status === 'pending' ? <LoadingState label={t({ defaultMessage: 'Loading organisations…' })} /> : null}
      {organisations.status === 'error' ? (
        <ErrorState
          title={t({ defaultMessage: "Couldn't load the organisations" })}
          message={errorMessage(organisations.error)}
          onRetry={() => organisations.refetch()}
        />
      ) : null}
      {organisations.status === 'success' ? (
        <Field>
          <FieldLabel>{t({ defaultMessage: '{domain} belongs to' }, { domain: mail.domain })}</FieldLabel>
          <RadioGroup value={choice} onValueChange={(value) => typeof value === 'string' && setChoice(value)}>
            <Field>
              <Radio value="">
                <RadioIndicator />
              </Radio>
              <div className="choice-text">
                <FieldLabel>{t({ defaultMessage: 'Stands alone' })}</FieldLabel>
                <FieldDescription>{t({ defaultMessage: 'Its mailboxes share only with each other.' })}</FieldDescription>
              </div>
            </Field>
            {list.map((organisation) => (
              <Field key={organisation.id}>
                <Radio value={organisation.id}>
                  <RadioIndicator />
                </Radio>
                <div className="choice-text">
                  <FieldLabel>{organisation.name}</FieldLabel>
                  <FieldDescription>{organisationHint(organisation, mail.domain)}</FieldDescription>
                </div>
              </Field>
            ))}
            <Field>
              <Radio value={NEW}>
                <RadioIndicator />
              </Radio>
              <div className="choice-text">
                <FieldLabel>{t({ defaultMessage: 'A new organisation' })}</FieldLabel>
                <FieldDescription>{t({ defaultMessage: 'Other domains can join it later.' })}</FieldDescription>
              </div>
            </Field>
          </RadioGroup>
        </Field>
      ) : null}
      {choice === NEW ? (
        <Field name="organisation_name" invalid={errors.name ? true : undefined}>
          <FieldLabel>{t({ defaultMessage: 'Name of the organisation' })}</FieldLabel>
          <Input
            value={name}
            placeholder={t({ defaultMessage: 'Example Ltd' })}
            maxLength={ORGANISATION_NAME_MAX}
            autoComplete="off"
            onValueChange={(value) => {
              setName(value)
              setErrors({})
            }}
          />
          <FieldDescription>{t({ defaultMessage: 'Usually the name of the company.' })}</FieldDescription>
          {errors.name ? <FieldError match>{errors.name}</FieldError> : null}
        </Field>
      ) : null}
      <FormError message={errors.form} />
      <div className="form-actions">
        <DialogClose disabled={busy}>{t({ defaultMessage: 'Cancel' })}</DialogClose>
        <Button type="submit" data-variant="solid" disabled={busy || organisations.status !== 'success'}>
          {busy ? t({ defaultMessage: 'Saving…' }) : t({ defaultMessage: 'Save' })}
        </Button>
      </div>
    </form>
  )
}

export function OrganisationSection({ mail }: { mail: MailDomain }) {
  const [open, setOpen] = useState(false)
  const [renaming, setRenaming] = useState(false)
  const organisation = mail.organisation
  // An organisation that also has domains of others is changed by an administrator of the whole server.
  const manages = organisation !== null && organisation.own
  const changeName = useMutation({
    mutationFn: ({ id, name }: { id: string; name: string }) => renameOrganisation(id, name),
  })
  const removeOrganisation = useMutation({ mutationFn: deleteOrganisation, meta: { errorToast: true } })
  const chooseOrganisation = useMutation({
    mutationFn: ({ domain, organisation }: { domain: string; organisation: string }) =>
      setDomainOrganisation(domain, organisation),
  })

  async function rename(name: string) {
    if (!organisation) return
    if (name !== organisation.name) {
      await changeName.mutateAsync({ id: organisation.id, name })
      toast.success(t({ defaultMessage: 'The organisation is now called {name}.' }, { name }))
    }
    setRenaming(false)
  }

  async function remove() {
    if (!organisation) return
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

  async function save(id: string) {
    if (id === (organisation?.id ?? '')) {
      setOpen(false)
      return
    }
    try {
      const next = await chooseOrganisation.mutateAsync({ domain: mail.domain, organisation: id })
      toast.success(
        next.organisation ? t({ defaultMessage: '{domain} is now part of {name}.' }, { domain: mail.domain, name: next.organisation.name }) : t({ defaultMessage: '{domain} now stands alone.' }, { domain: mail.domain }),
      )
    } catch (error) {
      if (!isSavedButNotApplied(error)) throw error
      toast.warning(errorMessage(error))
    }
    setOpen(false)
  }

  return (
    <Section
      title={t({ defaultMessage: 'Organisation' })}
      description={boundaryText()}
      actions={
        <>
          <Button onClick={() => setOpen(true)}>
            {t({ defaultMessage: 'Change' })}
            <span className="visually-hidden"> {t({ defaultMessage: 'the organisation of {domain}' }, { domain: mail.domain })}</span>
          </Button>
          {manages && !renaming ? (
            <>
              <Button onClick={() => setRenaming(true)}>
                {t({ defaultMessage: 'Rename' })}<span className="visually-hidden"> {t({ defaultMessage: 'the organisation {name}', description: 'Hidden words after a button label, for screen readers' }, { name: organisation.name })}</span>
              </Button>
              <Button data-variant="destructive" pendingAnnouncement={t({ defaultMessage: 'Deleting' })} onClick={remove}>
                {t({ defaultMessage: 'Delete organisation' })}
              </Button>
            </>
          ) : null}
        </>
      }
    >
      <div className="mail-organisation">
        {organisation && renaming ? (
          <InlineTextForm
            label={t({ defaultMessage: 'Name of the organisation' })}
            current={organisation.name}
            maxLength={ORGANISATION_NAME_MAX}
            description={t({ defaultMessage: 'The new name is shown for every domain of the organisation.' })}
            validate={validateOrganisationName}
            saveLabel={t({ defaultMessage: 'Rename' })}
            onSave={rename}
            onCancel={() => setRenaming(false)}
          />
        ) : (
          <p>{organisationSentence(organisation)}</p>
        )}
        {organisation ? <p className="muted">{organisationDomainsText(organisation)}</p> : null}
      </div>
      <FormDialog
        open={open}
        onOpenChange={setOpen}
        title={t({ defaultMessage: 'Organisation of {domain}' }, { domain: mail.domain })}
        description={boundaryText()}
      >
        <ChooseForm mail={mail} onSubmit={save} />
      </FormDialog>
    </Section>
  )
}
