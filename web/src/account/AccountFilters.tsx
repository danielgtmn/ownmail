import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from '@ui-sdk/react/collapsible'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/react/radio'
import { toast } from '@ui-sdk/react/toast'
import { useEffect, useState, type FormEvent } from 'react'
import { formatDateTime } from '../shared/format/index.ts'
import { useMutation, useQuery } from '../shared/query/index.ts'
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
  outOfOfficeWhen,
  setByText,
  type ForwardingDraft,
  type OutOfOfficeDraft,
  type OutOfOfficeErrors,
} from '../shared/mailrules/index.ts'
import { ErrorState, LoadingState, Section } from '../shared/ui/index.ts'
import {
  AccountError,
  accountErrorMessage,
  isSessionEnded,
  loadFilters,
  setFilterRules,
  setForwarding,
  setOutOfOffice,
  type FilterRule,
  type Filters,
  type ForwardingInput,
  type MailboxAccess,
  type OutOfOfficeInput,
} from './api.ts'
import { filtersKey } from './queries.ts'
import { confirmReplace } from './confirmReplace.ts'
import { chosenMailbox, FILTERS_SECTION, openPage, replaceAllowed, revealRules, ruleHref, RULES_GROUP } from './router.ts'
import { usePeopleSuggestions } from './usePeopleSuggestions.ts'
import { describeRule, moveRule, RULES_MAX, ruleTitle } from './filters.ts'

function FormError({ message }: { message?: string | null }) {
  return message ? (
    <p className="form-error" role="alert">
      {message}
    </p>
  ) : null
}

// Resolves with the server's answer, or null when the failure was already shown; throws what the form shows.
// "Your" for the person's own mailbox, else the address of the mailbox they manage ("team@example.com's").
function whose(data: Filters, own: 'Your' | 'your'): string {
  return data.mailbox ? `${data.mailbox}'s` : own
}

export type Save = (run: () => Promise<Filters>) => Promise<Filters | null>

// What the filter changes send: the new state, whether it replaces filters from a mail program, and for which mailbox.
type Change<T> = { value: T; replace: boolean; mailbox?: string }

// ---- out-of-office ----

export function OutOfOfficeSection({ data, locked, save }: { data: Filters; locked: boolean; save: Save }) {
  const saved = data.rules.out_of_office
  const [draft, setDraft] = useState<OutOfOfficeDraft>(() => outOfOfficeDraft(saved))
  const [errors, setErrors] = useState<OutOfOfficeErrors>({})
  const [form, setForm] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const saveReply = useMutation({
    mutationFn: ({ value, replace, mailbox }: Change<OutOfOfficeInput>) => setOutOfOffice(value, replace, mailbox),
  })
  const setBy = setByText(saved.set_by, saved.set_at, formatDateTime)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const found = outOfOfficeErrors(draft)
    if (hasErrors(found)) {
      setErrors(found)
      return
    }
    setBusy(true)
    setForm(null)
    let next: Filters | null = null
    try {
      next = await save(() =>
        saveReply.mutateAsync({ value: outOfOfficeBody(draft), replace: !data.rules.managed, mailbox: data.mailbox }),
      )
    } catch (failure) {
      setForm(accountErrorMessage(failure))
    }
    setBusy(false)
    if (!next) return
    const now = next.rules.out_of_office
    setDraft(outOfOfficeDraft(now))
    toast.success(
      now.enabled
        ? `${whose(data, 'Your')} out-of-office reply is on. ${outOfOfficeWhen(draft, formatDay)}.`
        : `${whose(data, 'Your')} out-of-office reply is off.`,
    )
  }

  return (
    <Section
      title="Out-of-office reply"
      description={
        data.mailbox
          ? `Answers mail to ${data.mailbox} automatically, for example during holidays.`
          : "Answers mail automatically while you're away, for example on holiday."
      }
    >
      <form className="form" onSubmit={submit} noValidate>
        {setBy ? (
          <p className="mailrules-set-by">
            {setBy}.{data.mailbox ? null : ' Saving here makes it yours.'}
          </p>
        ) : null}
        <fieldset className="mailrules-fieldset" disabled={locked || busy}>
          <OutOfOfficeFields
            draft={draft}
            errors={errors}
            switchLabel="Reply automatically"
            switchDescription={`People who write to ${data.mailbox ?? 'you'} get this reply, each of them once in the period set below.`}
            onChange={(change) => {
              setDraft((current) => ({ ...current, ...change }))
              setErrors({})
              setForm(null)
            }}
          />
        </fieldset>
        <FormError message={form} />
        <div className="record-actions">
          <Button type="submit" data-variant="solid" disabled={locked || busy}>
            {busy ? 'Saving…' : 'Save reply'}
          </Button>
        </div>
      </form>
    </Section>
  )
}

// ---- forwarding ----

export function ForwardingSection({ data, locked, save }: { data: Filters; locked: boolean; save: Save }) {
  const saved = data.rules.forwarding
  const [draft, setDraft] = useState<ForwardingDraft>(() => forwardingDraft(saved))
  const [error, setError] = useState<string | null>(null)
  const [form, setForm] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const saveForwarding = useMutation({
    mutationFn: ({ value, replace, mailbox }: Change<ForwardingInput>) => setForwarding(value, replace, mailbox),
  })
  const setBy = setByText(saved.set_by, saved.set_at, formatDateTime)
  const off = !data.may_forward
  const suggestions = usePeopleSuggestions()

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const found = forwardingError(draft)
    if (found) {
      setError(found)
      return
    }
    setBusy(true)
    setForm(null)
    let next: Filters | null = null
    try {
      next = await save(() =>
        saveForwarding.mutateAsync({ value: forwardingBody(draft), replace: !data.rules.managed, mailbox: data.mailbox }),
      )
    } catch (failure) {
      setForm(accountErrorMessage(failure))
    }
    setBusy(false)
    if (!next) return
    const now = next.rules.forwarding
    setDraft(forwardingDraft(now))
    const mail = `${whose(data, 'Your')} mail`
    toast.success(now.enabled ? `${mail} is now forwarded to ${now.to}.` : `${mail} is no longer forwarded.`)
  }

  return (
    <Section
      title="Forwarding"
      description={
        data.mailbox
          ? `Sends all new mail of ${data.mailbox} on to another address.`
          : 'Sends all your new mail on to another address.'
      }
    >
      <form className="form" onSubmit={submit} noValidate>
        {off ? (
          <p className="notice account-notice-first">
            Forwarding is turned off for this mailbox by the people who manage it.
          </p>
        ) : null}
        {setBy ? (
          <p className="mailrules-set-by">
            {setBy}.{data.mailbox ? null : ' Saving here makes it yours.'}
          </p>
        ) : null}
        <fieldset className="mailrules-fieldset" disabled={locked || off || busy}>
          <ForwardingFields
            draft={draft}
            error={error}
            switchLabel={data.mailbox ? 'Forward its mail' : 'Forward my mail'}
            suggestions={suggestions}
            exclude={data.mailbox ? [data.mailbox] : []}
            onChange={(change) => {
              setDraft((current) => ({ ...current, ...change }))
              setError(null)
              setForm(null)
            }}
          />
        </fieldset>
        <FormError message={form} />
        <div className="record-actions">
          <Button type="submit" data-variant="solid" disabled={locked || off || busy}>
            {busy ? 'Saving…' : 'Save forwarding'}
          </Button>
        </div>
      </form>
    </Section>
  )
}

// ---- filters ----

// The list of rules. Each change (order, deleting) is saved at once; a rule itself is added and changed on its
// own page (FilterRulePage), which saves it too.
export function FiltersSection({ data, locked, save }: { data: Filters; locked: boolean; save: Save }) {
  const rules = data.rules.filters ?? []
  const [busy, setBusy] = useState(false)
  const [form, setForm] = useState<string | null>(null)
  const saveRules = useMutation({
    mutationFn: ({ value, replace, mailbox }: Change<FilterRule[]>) => setFilterRules(value, replace, mailbox),
  })
  // Opening a rule's page keeps the permission to replace the filters from a mail program.
  const replace = !locked && !data.rules.managed

  useEffect(() => {
    // Back from a rule's page: the list the rule is in, not only the top of the group.
    revealRules(true)
  }, [])

  // Back from the page, the focus goes to the rule's Change link (for a new rule: the one it got at the end).
  function open(index: number | null) {
    const focus = `[data-rule-focus="${index ?? rules.length}"]`
    openPage(ruleHref(index, data.mailbox), RULES_GROUP, { replace, mailbox: data.mailbox, focus })
  }

  // The list's buttons stay focusable while it saves; afterwards the focus follows the rule that moved.
  function focusRow(selector: string) {
    requestAnimationFrame(() => document.querySelector<HTMLElement>(`#${FILTERS_SECTION} ${selector}`)?.focus())
  }

  async function store(next: FilterRule[], done: string) {
    setBusy(true)
    setForm(null)
    let saved: Filters | null = null
    try {
      saved = await save(() => saveRules.mutateAsync({ value: next, replace: !data.rules.managed, mailbox: data.mailbox }))
    } catch (failure) {
      setForm(accountErrorMessage(failure))
    }
    setBusy(false)
    if (saved) toast.success(done)
    return saved !== null
  }

  async function remove(rule: FilterRule, index: number) {
    const title = ruleTitle(rule, index)
    const yes = await confirm({
      title: `Delete “${title}”?`,
      description: 'Mail is no longer sorted by this rule.',
      confirmLabel: 'Delete rule',
      cancelLabel: 'Keep it',
    })
    if (!yes) return
    const next = rules.filter((_, at) => at !== index)
    const deleted = await store(
      next,
      next.length === 0
        ? `The rule “${title}” was deleted. No rules sort ${whose(data, 'your')} mail now.`
        : `The rule “${title}” was deleted.`,
    )
    // The rule that took its place, else the one above it, else the button that adds one.
    if (deleted) {
      const at = Math.min(index, next.length - 1)
      focusRow(at >= 0 ? `[data-rule-delete="${at}"]` : '[data-rule-add]')
    }
  }

  function move(index: number, by: -1 | 1) {
    // Rules without a name are called by their place, so the toast uses the new one.
    const title = ruleTitle(rules[index], index + by)
    const direction = by < 0 ? 'up' : 'down'
    void store(moveRule(rules, index, by), `“${title}” was moved ${direction}.`).then((moved) => {
      if (moved) focusRow(`[data-rule-move="${direction}-${index + by}"]`)
    })
  }

  const addRule = (
    <Button data-rule-add="" disabled={locked || busy || rules.length >= RULES_MAX} onClick={() => open(null)}>
      Add rule
    </Button>
  )

  return (
    <Section
      id={FILTERS_SECTION}
      title="Filters"
      description="Sort new mail as it arrives. Rules are tried from the top; only the first rule that fits is used."
      actions={rules.length > 0 ? addRule : null}
    >
      <div className="account-filters">
        {rules.length === 0 ? (
          <div className="account-sharing-empty">
            <p className="muted account-empty">No rules yet. Add one to move newsletters into a folder, for example.</p>
            <div className="record-actions">{addRule}</div>
          </div>
        ) : (
          <ol aria-label={data.mailbox ? `Filter rules of ${data.mailbox}` : 'Your filter rules'} className="account-rules">
            {rules.map((rule, index) => {
              const title = ruleTitle(rule, index)
              const text = describeRule(rule)
              return (
                <li className="account-rule" key={index}>
                  <div className="account-app-main">
                    <strong>{title}</strong>
                    <span className="muted account-rule-text">{text.when}</span>
                    <span className="account-rule-text">{text.then}</span>
                  </div>
                  <div className="account-rule-actions">
                    <Button
                      data-rule-move={`up-${index}`}
                      focusableWhenDisabled
                      disabled={locked || busy || index === 0}
                      onClick={() => move(index, -1)}
                    >
                      Up<span className="visually-hidden"> {title}</span>
                    </Button>
                    <Button
                      data-rule-move={`down-${index}`}
                      focusableWhenDisabled
                      disabled={locked || busy || index === rules.length - 1}
                      onClick={() => move(index, 1)}
                    >
                      Down<span className="visually-hidden"> {title}</span>
                    </Button>
                    {locked ? (
                      <Button disabled>
                        Change<span className="visually-hidden"> {title}</span>
                      </Button>
                    ) : (
                      <Button
                        render={
                          <a
                            data-rule-focus={index}
                            href={ruleHref(index, data.mailbox)}
                            onClick={(event) => {
                              if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
                              event.preventDefault()
                              open(index)
                            }}
                          />
                        }
                        disabled={busy}
                      >
                        Change<span className="visually-hidden"> {title}</span>
                      </Button>
                    )}
                    <Button
                      data-variant="destructive"
                      data-rule-delete={index}
                      focusableWhenDisabled
                      disabled={locked || busy}
                      onClick={() => remove(rule, index)}
                    >
                      Delete<span className="visually-hidden"> {title}</span>
                    </Button>
                  </div>
                </li>
              )
            })}
          </ol>
        )}
        <FormError message={form} />
        {data.rules.script ? (
          <Collapsible className="account-advanced">
            <CollapsibleTrigger>Advanced</CollapsibleTrigger>
            <CollapsiblePanel>
              <p className="muted account-dialog-note">
                {data.rules.managed
                  ? `What this page sets up, as the mail server runs it. Mail programs that manage filters show it under the name “${data.rules.active_script}”.`
                  : `The filters written in a mail program, saved there as “${data.rules.active_script}”, as the mail server runs them.`}
              </p>
              <pre className="mailrules-script">{data.rules.script}</pre>
            </CollapsiblePanel>
          </Collapsible>
        ) : null}
      </div>
    </Section>
  )
}

// ---- the three together ----

// The person's own settings and, with a choice above them, those of the mailboxes they manage (above all
// shared ones, which nobody signs in to). managed comes from managedMailboxes.
export function AccountFilters({ managed = [] }: { managed?: MailboxAccess[] }) {
  // Coming back from a rule's page shows the mailbox it belonged to again.
  const [chosen, setChosen] = useState(chosenMailbox)
  // A mailbox that is no longer managed falls back to the person's own.
  const mailbox = managed.some((entry) => entry.address === chosen) ? chosen : ''
  return (
    <>
      {managed.length > 0 ? (
        <Section
          title="Out-of-office and filters of other mailboxes"
          description="You may also change the out-of-office reply, forwarding and filters of these mailboxes."
        >
          <RadioGroup
            aria-label="Whose settings to show"
            value={mailbox}
            onValueChange={(value) => setChosen(typeof value === 'string' ? value : '')}
          >
            <Field>
              <Radio value="">
                <RadioIndicator />
              </Radio>
              <FieldLabel>Your mailbox</FieldLabel>
            </Field>
            {managed.map((entry) => (
              <Field key={entry.address}>
                <Radio value={entry.address}>
                  <RadioIndicator />
                </Radio>
                <FieldLabel>
                  {entry.address}
                  {entry.shared ? <span className="muted"> · Shared mailbox</span> : null}
                </FieldLabel>
              </Field>
            ))}
          </RadioGroup>
          {mailbox ? (
            <p className="notice account-notice">
              The settings below are those of {mailbox}. Changes apply to all mail it receives, and you are shown as
              the person who set the out-of-office reply and forwarding.
            </p>
          ) : null}
        </Section>
      ) : null}
      <MailboxFilters key={mailbox} mailbox={mailbox || undefined} />
    </>
  )
}

function MailboxFilters({ mailbox }: { mailbox?: string }) {
  const resource = useQuery({
    queryKey: filtersKey(mailbox),
    queryFn: () => loadFilters(mailbox),
    // The forms take their first values from the answer, so a page opened again asks afresh instead of
    // starting from an older answer.
    gcTime: 0,
  })
  const [latest, setLatest] = useState<Filters | null>(null)
  const [replace, setReplace] = useState(replaceAllowed)
  const data = latest ?? (resource.status === 'success' ? resource.data : null)

  if (!data) {
    if (resource.status === 'error') {
      if (isSessionEnded(resource.error)) return null
      return (
        <Section title="Out-of-office reply, forwarding and filters">
          <ErrorState
            title="Couldn't load your filters"
            message={accountErrorMessage(resource.error)}
            onRetry={() => resource.refetch()}
          />
        </Section>
      )
    }
    return (
      <Section title="Out-of-office reply, forwarding and filters">
        <LoadingState label="Loading your filters…" />
      </Section>
    )
  }

  const locked = !data.rules.managed && !replace

  // Saves, keeps the server's answer, and on a conflict shows the current state (filters from a mail program
  // arrived meanwhile). Throws other failures for the form to show.
  const save: Save = async (run) => {
    try {
      const next = await run()
      setLatest(next)
      setReplace(false)
      return next
    } catch (error) {
      if (isSessionEnded(error)) return null
      if (error instanceof AccountError && error.status === 409) {
        toast.error(error.message)
        try {
          setLatest(await loadFilters(mailbox))
        } catch {
          // The message above already says what happened.
        }
        setReplace(false)
        return null
      }
      throw error
    }
  }

  async function allowReplace() {
    if (await confirmReplace()) setReplace(true)
  }

  return (
    <>
      {!data.rules.managed ? (
        <Section
          title="Filters from a mail program"
          description="Your out-of-office reply, forwarding and filters were set up in a mail program, so they can't be changed here."
        >
          {replace ? (
            <p className="notice account-notice-first">
              You can change them below now. The filters from your mail program stop working when you save.
            </p>
          ) : (
            <div className="record-actions">
              <Button onClick={allowReplace}>Replace them</Button>
            </div>
          )}
        </Section>
      ) : null}
      <OutOfOfficeSection data={data} locked={locked} save={save} />
      <ForwardingSection data={data} locked={locked} save={save} />
      <FiltersSection data={data} locked={locked} save={save} />
    </>
  )
}
