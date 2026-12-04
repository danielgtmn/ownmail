import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { toast } from '@ui-sdk/react/toast'
import { useState, type FormEvent } from 'react'
import { ApiError, errorMessage } from '../../shared/api/index.ts'
import { formatDateTime } from '../../shared/format/index.ts'
import { useMutation, useQuery, wentThrough } from '../../shared/query/index.ts'
import {
  formatDay,
  forwardingBody,
  forwardingDraft,
  forwardingError,
  ForwardingFields,
  hasErrors,
  outOfOfficeBody,
  outOfOfficeDraft,
  outOfOfficeErrors,
  OutOfOfficeFields,
  SwitchChoice,
  type ForwardingDraft,
  type OutOfOfficeDraft,
  type OutOfOfficeErrors,
} from '../../shared/mailrules/index.ts'
import { ErrorState, LoadingState } from '../../shared/ui/index.ts'
import {
  getMailboxRules,
  setMailboxForwarding,
  setMailboxMayForward,
  setMailboxOutOfOffice,
  type ForwardingRequest,
  type OutOfOfficeRequest,
} from './api.ts'
import { mailKeys } from './queries.ts'
import { forwardingStatus, outOfOfficeStatus } from './rules.ts'
import type { Mailbox, MailboxRules } from './types.ts'
import { useAddressSuggestions } from './useAddressSuggestions.ts'
import { t } from '../../shared/i18n/index.ts'

function FormError({ message }: { message?: string | null }) {
  return message ? (
    <p className="form-error" role="alert">
      {message}
    </p>
  ) : null
}

// Sends a change; filters the person wrote in a mail program are only replaced after asking. Resolves with the
// new state, or null when the person cancelled.
async function withReplace(
  mailbox: Mailbox,
  rules: MailboxRules,
  send: (replace: boolean) => Promise<MailboxRules>,
): Promise<MailboxRules | null> {
  const ask = () =>
    confirm({
      title: t({ defaultMessage: 'Replace the filters of {address}?' }, { address: mailbox.address }),
      description:
        t({ defaultMessage: "Its filters were written in a mail program. Saving here replaces them: they stop sorting, answering or forwarding the person's mail, and only what is set here is used." }),
      confirmLabel: t({ defaultMessage: 'Replace them' }),
      cancelLabel: t({ defaultMessage: 'Cancel' }),
    })
  if (rules.hand_written) return (await ask()) ? send(true) : null
  try {
    return await send(false)
  } catch (error) {
    // Written in a mail program since this was loaded.
    if (error instanceof ApiError && error.status === 409 && error.code === 'hand_written_filters') {
      return (await ask()) ? send(true) : null
    }
    throw error
  }
}

function OutOfOfficeForm({
  mailbox,
  rules,
  onSaved,
}: {
  mailbox: Mailbox
  rules: MailboxRules
  onSaved: (next: MailboxRules) => void
}) {
  const reply = rules.out_of_office
  const [draft, setDraft] = useState<OutOfOfficeDraft>(() => outOfOfficeDraft(reply))
  const [errors, setErrors] = useState<OutOfOfficeErrors>({})
  const [form, setForm] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const saveReply = useMutation({
    mutationFn: ({ id, body, replace }: { id: string; body: OutOfOfficeRequest; replace: boolean }) =>
      setMailboxOutOfOffice(id, body, replace),
  })

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const found = outOfOfficeErrors(draft)
    if (hasErrors(found)) {
      setErrors(found)
      return
    }
    setBusy(true)
    setForm(null)
    try {
      const next = await withReplace(mailbox, rules, (replace) =>
        saveReply.mutateAsync({ id: mailbox.id, body: outOfOfficeBody(draft), replace }),
      )
      if (next) {
        setDraft(outOfOfficeDraft(next.out_of_office))
        onSaved(next)
        toast.success(
          next.out_of_office.enabled
            ? t({ defaultMessage: '{address} now answers with an out-of-office reply.' }, { address: mailbox.address })
            : t({ defaultMessage: '{address} no longer answers with an out-of-office reply.' }, { address: mailbox.address }),
        )
      }
    } catch (error) {
      setForm(errorMessage(error))
    }
    setBusy(false)
  }

  return (
    <form className="form mail-rules-part" onSubmit={submit} noValidate>
      <h5>{t({ defaultMessage: 'Out-of-office reply' })}</h5>
      <p className="mailrules-set-by">{outOfOfficeStatus(reply, formatDay, formatDateTime)}</p>
      {reply.enabled && !reply.set_by ? (
        <p className="muted mail-rules-note">{t({ defaultMessage: 'Saving here replaces the reply the person wrote.' })}</p>
      ) : null}
      <fieldset className="mailrules-fieldset" disabled={busy}>
        <OutOfOfficeFields
          draft={draft}
          errors={errors}
          switchLabel={t({ defaultMessage: 'Answer mail with an out-of-office reply' })}
          onChange={(change) => {
            setDraft((current) => ({ ...current, ...change }))
            setErrors({})
            setForm(null)
          }}
        />
      </fieldset>
      <FormError message={form} />
      <div className="record-actions">
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? t({ defaultMessage: 'Saving…' }) : t({ defaultMessage: 'Save reply' })}
          <span className="visually-hidden"> {t({ defaultMessage: 'of {address}', description: 'Hidden words after a button label, for screen readers' }, { address: mailbox.address })}</span>
        </Button>
      </div>
    </form>
  )
}

function ForwardingForm({
  mailbox,
  rules,
  onSaved,
}: {
  mailbox: Mailbox
  rules: MailboxRules
  onSaved: (next: MailboxRules) => void
}) {
  const forwarding = rules.forwarding
  const [draft, setDraft] = useState<ForwardingDraft>(() => forwardingDraft(forwarding))
  const [error, setError] = useState<string | null>(null)
  const [form, setForm] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const suggestions = useAddressSuggestions()
  const saveForwarding = useMutation({
    mutationFn: ({ id, body, replace }: { id: string; body: ForwardingRequest; replace: boolean }) =>
      setMailboxForwarding(id, body, replace),
  })

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const found = forwardingError(draft)
    if (found) {
      setError(found)
      return
    }
    setBusy(true)
    setForm(null)
    try {
      const next = await withReplace(mailbox, rules, (replace) =>
        saveForwarding.mutateAsync({ id: mailbox.id, body: forwardingBody(draft), replace }),
      )
      if (next) {
        setDraft(forwardingDraft(next.forwarding))
        onSaved(next)
        toast.success(
          next.forwarding.enabled
            ? t({ defaultMessage: 'Mail to {address} is now forwarded to {to}.' }, { address: mailbox.address, to: next.forwarding.to })
            : t({ defaultMessage: 'Mail to {address} is no longer forwarded.' }, { address: mailbox.address }),
        )
      }
    } catch (failure) {
      setForm(errorMessage(failure))
    }
    setBusy(false)
  }

  return (
    <form className="form mail-rules-part" onSubmit={submit} noValidate>
      <h5>{t({ defaultMessage: 'Forwarding' })}</h5>
      <p className="mailrules-set-by">{forwardingStatus(forwarding, formatDateTime)}</p>
      {forwarding.enabled && !forwarding.set_by ? (
        <p className="muted mail-rules-note">{t({ defaultMessage: 'Saving here replaces the forwarding the person set up.' })}</p>
      ) : null}
      {!rules.may_forward ? (
        <p className="notice mail-rules-note">
          {t({ defaultMessage: 'Forwarding is turned off for this mailbox. Allow it below before forwarding its mail.' })}
        </p>
      ) : null}
      <fieldset className="mailrules-fieldset" disabled={busy}>
        <ForwardingFields
          draft={draft}
          error={error}
          switchLabel={t({ defaultMessage: 'Forward its mail' })}
          suggestions={suggestions}
          exclude={[mailbox.address]}
          onChange={(change) => {
            setDraft((current) => ({ ...current, ...change }))
            setError(null)
            setForm(null)
          }}
        />
      </fieldset>
      <FormError message={form} />
      <div className="record-actions">
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? t({ defaultMessage: 'Saving…' }) : t({ defaultMessage: 'Save forwarding' })}
          <span className="visually-hidden"> {t({ defaultMessage: 'of {address}', description: 'Hidden words after a button label, for screen readers' }, { address: mailbox.address })}</span>
        </Button>
      </div>
    </form>
  )
}

export function MailboxRulesForms({
  mailbox,
  rules,
  onRules,
}: {
  mailbox: Mailbox
  rules: MailboxRules
  onRules: (next: MailboxRules) => void
}) {
  const [switching, setSwitching] = useState(false)
  const allowForwarding = useMutation({
    mutationFn: ({ id, allowed }: { id: string; allowed: boolean }) => setMailboxMayForward(id, allowed),
    meta: { errorToast: true },
  })

  async function setMayForward(allowed: boolean) {
    if (!allowed) {
      const yes = await confirm({
        title: t({ defaultMessage: 'Stop {address} from forwarding mail?' }, { address: mailbox.address }),
        description:
          t({ defaultMessage: "Neither the person's own filters nor forwarding set here send its mail on to other addresses any more. The mail stays in the mailbox." }),
        confirmLabel: t({ defaultMessage: 'Turn off forwarding' }),
        cancelLabel: t({ defaultMessage: 'Cancel' }),
      })
      if (!yes) return
    }
    setSwitching(true)
    if (await wentThrough(allowForwarding.mutateAsync({ id: mailbox.id, allowed }))) {
      onRules({ ...rules, may_forward: allowed })
      toast.success(
        allowed ? t({ defaultMessage: '{address} may forward mail again.' }, { address: mailbox.address }) : t({ defaultMessage: '{address} no longer forwards mail.' }, { address: mailbox.address }),
      )
    }
    setSwitching(false)
  }

  return (
    <div className="mail-rules">
      <p className="muted mail-rules-note">
        {t({ defaultMessage: "For example for someone who left: answer their mail and send it on to a colleague. The person sees in their mailbox's settings who set it, and the activity log records it." })}
      </p>
      {rules.hand_written ? (
        <p className="notice mail-rules-note">
          {t({ defaultMessage: "The person's filters were written in a mail program. Saving here replaces them; you're asked first." })}
        </p>
      ) : null}
      <OutOfOfficeForm mailbox={mailbox} rules={rules} onSaved={onRules} />
      <ForwardingForm mailbox={mailbox} rules={rules} onSaved={onRules} />
      <div className="mail-rules-part">
        <SwitchChoice
          label={t({ defaultMessage: 'Filters of this mailbox may forward mail' })}
          description={t({ defaultMessage: 'When off, nothing sends its mail on to other addresses, not even filters the person set up.' })}
          checked={rules.may_forward}
          disabled={switching}
          onCheckedChange={(next) => void setMayForward(next)}
        />
      </div>
    </div>
  )
}

// The out-of-office reply and forwarding of a mailbox, for the domain owner (opened below its actions).
export function MailboxRulesPanel({ mailbox }: { mailbox: Mailbox }) {
  const resource = useQuery({
    queryKey: mailKeys.rules(mailbox.id),
    queryFn: () => getMailboxRules(mailbox.id),
    // The forms take their first values from the answer, so a panel opened again asks afresh instead of
    // starting from an older answer.
    gcTime: 0,
  })
  const [latest, setLatest] = useState<MailboxRules | null>(null)
  const rules = latest ?? (resource.status === 'success' ? resource.data : null)

  if (!rules) {
    if (resource.status === 'error') {
      return (
        <ErrorState
          title={t({ defaultMessage: "Couldn't load the out-of-office reply and forwarding" })}
          message={errorMessage(resource.error)}
          onRetry={() => resource.refetch()}
        />
      )
    }
    return <LoadingState label={t({ defaultMessage: 'Loading…' })} />
  }

  return (
    <MailboxRulesForms
      mailbox={mailbox}
      rules={rules}
      onRules={setLatest}
    />
  )
}
