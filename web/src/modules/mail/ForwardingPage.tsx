import { Button } from '@ui-sdk/react/button'
import { Checkbox, CheckboxIndicator } from '@ui-sdk/react/checkbox'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input, InputGroup } from '@ui-sdk/react/input'
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/react/radio'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useMutation, useQuery } from '../../shared/query/index.ts'
import { hrefFor } from '../../shared/routing/index.ts'
import { AddressPicker, ArrowLeftIcon, EmptyState, ErrorState, LoadingState, PageHeader } from '../../shared/ui/index.ts'
import { createAlias, listAliases, updateAlias } from './api.ts'
import { goBack } from './links.ts'
import { saved } from './mailboxActions.tsx'
import { mailKeys } from './queries.ts'
import { checkTargets, PENDING_ADDRESS, SENDER_POLICIES, TARGETS_MAX, validateLocalPart } from './rules.ts'
import type { AliasOptions, MailAlias, SenderPolicy } from './types.ts'
import { useAddressSuggestions } from './useAddressSuggestions.ts'

type Errors = { local?: string; targets?: string; form?: string }
type Scope = 'one' | 'all'

export function AliasForm({
  domain,
  existing,
  catchAllTaken,
  onSubmit,
  onCancel,
}: {
  domain: string
  existing: MailAlias | null
  catchAllTaken: boolean
  onSubmit: (localPart: string, targets: string[], options: AliasOptions) => Promise<void>
  onCancel: () => void
}) {
  const [scope, setScope] = useState<Scope>(existing?.catch_all ? 'all' : 'one')
  const [local, setLocal] = useState(existing && !existing.catch_all ? existing.local_part : '')
  const [targets, setTargets] = useState<string[]>(existing ? existing.targets : [])
  const [pendingText, setPendingText] = useState('')
  const suggestions = useAddressSuggestions()
  const [policy, setPolicy] = useState<SenderPolicy>(existing?.sender_policy ?? 'anyone')
  const [hidden, setHidden] = useState(existing?.hide_from_directory ?? false)
  const [errors, setErrors] = useState<Errors>({})
  const [busy, setBusy] = useState(false)
  const allDisabled = catchAllTaken && !existing?.catch_all

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const found: Errors = {}
    if (scope === 'one') {
      const problem = validateLocalPart(local)
      if (problem) found.local = problem
    }
    const problem = pendingText.trim() ? PENDING_ADDRESS : checkTargets(targets)
    if (problem) found.targets = problem
    if (found.local || found.targets) {
      setErrors(found)
      return
    }
    setErrors({})
    setBusy(true)
    try {
      // Mail to every other address can't be limited to some senders.
      const options: AliasOptions =
        scope === 'all' ? { sender_policy: 'anyone', hide_from_directory: false } : { sender_policy: policy, hide_from_directory: hidden }
      await onSubmit(scope === 'all' ? '*' : local.trim().toLowerCase(), targets, options)
    } catch (failure) {
      setErrors({ form: errorMessage(failure) })
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      <Field>
        <FieldLabel>Mail sent to</FieldLabel>
        <RadioGroup value={scope} onValueChange={(value) => value && setScope(value as Scope)}>
          <Field>
            <Radio value="one">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>One address</FieldLabel>
              <FieldDescription>For example sales@{domain}.</FieldDescription>
            </div>
          </Field>
          <Field disabled={allDisabled}>
            <Radio value="all" disabled={allDisabled}>
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>All other addresses</FieldLabel>
              <FieldDescription>
                {allDisabled
                  ? 'There is one for this domain already; edit that one instead.'
                  : `Every address on ${domain} that has no mailbox or forwarding of its own.`}
              </FieldDescription>
            </div>
          </Field>
        </RadioGroup>
      </Field>
      {scope === 'one' ? (
        <Field name="local_part" invalid={errors.local ? true : undefined}>
          <FieldLabel>Address</FieldLabel>
          <InputGroup className="address-input">
            <Input
              value={local}
              placeholder="sales"
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              onValueChange={(value) => {
                setLocal(value)
                setErrors((current) => ({ ...current, local: undefined, form: undefined }))
              }}
            />
            <span className="address-suffix" aria-hidden="true">
              @{domain}
            </span>
          </InputGroup>
          {errors.local ? <FieldError match>{errors.local}</FieldError> : null}
        </Field>
      ) : null}
      <AddressPicker
        label="Deliver to"
        name="targets"
        value={targets}
        onChange={(next) => {
          setTargets(next)
          setErrors((current) => ({ ...current, targets: undefined, form: undefined }))
        }}
        onTextChange={setPendingText}
        suggestions={suggestions}
        exclude={existing && !existing.catch_all ? [existing.address] : local.trim() ? [`${local.trim().toLowerCase()}@${domain}`] : []}
        max={TARGETS_MAX}
        placeholder={`Search or type an address, like info@${domain}`}
        description={`Mailboxes here or addresses anywhere else. Up to ${TARGETS_MAX}.`}
        error={errors.targets}
      />
      {scope === 'one' ? (
        <>
          <Field>
            <FieldLabel>Who may write to this address</FieldLabel>
            <RadioGroup
              value={policy}
              onValueChange={(value) => {
                const found = SENDER_POLICIES.find((option) => option.value === value)
                if (found) setPolicy(found.value)
              }}
            >
              {SENDER_POLICIES.map((option) => (
                <Field key={option.value}>
                  <Radio value={option.value}>
                    <RadioIndicator />
                  </Radio>
                  <div className="choice-text">
                    <FieldLabel>{option.label}</FieldLabel>
                    <FieldDescription>{option.hint}</FieldDescription>
                  </div>
                </Field>
              ))}
            </RadioGroup>
          </Field>
          <Field className="mail-choice">
            <Checkbox checked={hidden} onCheckedChange={(next) => setHidden(next === true)}>
              <CheckboxIndicator />
            </Checkbox>
            <div className="choice-text">
              <FieldLabel>Hide from the address book</FieldLabel>
              <FieldDescription>
                People of the organisation don’t see this address when they look up addresses. Mail still arrives.
              </FieldDescription>
            </div>
          </Field>
        </>
      ) : null}
      {errors.form ? (
        <p className="form-error" role="alert">
          {errors.form}
        </p>
      ) : null}
      <div className="form-actions">
        <Button disabled={busy} onClick={onCancel}>
          Cancel
        </Button>
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? 'Saving…' : existing ? 'Save' : 'Add forwarding'}
        </Button>
      </div>
    </form>
  )
}

type AliasChange = { existing: MailAlias | null; localPart: string; targets: string[]; options: AliasOptions }

// #/domains/<domain>/forwarding/new and #/domains/<domain>/forwarding/<address>: adding or editing one
// forwarding. address is null for a new one.
export function ForwardingPage({ domain, address }: { domain: string; address: string | null }) {
  const aliases = useQuery({ queryKey: mailKeys.aliases(domain), queryFn: () => listAliases(domain) })
  const saveAlias = useMutation({
    mutationFn: ({ existing, localPart, targets, options }: AliasChange) =>
      existing ? updateAlias(existing.id, localPart, targets, options) : createAlias(domain, localPart, targets, options),
  })
  const domainHref = hrefFor('domains', domain)
  const leave = () => goBack(domainHref)
  const list = aliases.status === 'success' ? aliases.data : []
  const existing = address ? (list.find((alias) => alias.address === address) ?? null) : null
  const title = address ? 'Edit forwarding' : 'Add forwarding'
  usePageTitle(`${title} · ${domain}`)

  async function save(localPart: string, targets: string[], options: AliasOptions) {
    const label = localPart === '*' ? `Mail to all other addresses on ${domain}` : `Mail to ${localPart}@${domain}`
    await saved(() => saveAlias.mutateAsync({ existing, localPart, targets, options }), `${label} now goes to ${targets.join(', ')}.`)
    leave()
  }

  const header = (
    <PageHeader
      back={
        <a className="inline-link" href={domainHref}>
          <ArrowLeftIcon />
          {domain}
        </a>
      }
      title={title}
      description="Mail to an address without a mailbox of its own goes on to the addresses you list."
    />
  )

  if (aliases.status === 'pending') return <LoadingState label="Loading forwarding…" />
  if (aliases.status === 'error') {
    return <ErrorState title="Couldn't load the forwarding" message={errorMessage(aliases.error)} onRetry={() => aliases.refetch()} />
  }
  if (address && !existing) {
    return (
      <EmptyState
        title="No such forwarding"
        description={`${address.startsWith('*@') ? `All other addresses @${domain}` : address} isn't passed on anywhere.`}
        action={<a href={domainHref}>Show the addresses of {domain}</a>}
      />
    )
  }
  return (
    <>
      {header}
      <div className="section mail-page-form">
        <AliasForm
          key={existing?.id ?? 'new'}
          domain={domain}
          existing={existing}
          catchAllTaken={list.some((alias) => alias.catch_all)}
          onSubmit={save}
          onCancel={leave}
        />
      </div>
    </>
  )
}
