import { Button } from '@ui-sdk/react/button'
import { Checkbox, CheckboxIndicator } from '@ui-sdk/react/checkbox'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/react/radio'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@ui-sdk/react/select'
import { toast } from '@ui-sdk/react/toast'
import { useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { useMutation, useQuery } from '../shared/query/index.ts'
import { AddressPicker, ArrowLeftIcon, ErrorState, LoadingState, PageHeader, Section } from '../shared/ui/index.ts'
import {
  AccountError,
  accountErrorMessage,
  isSessionEnded,
  loadFilters,
  setFilterRules,
  type FilterField,
  type FilterOp,
  type FilterRule,
} from './api.ts'
import { confirmReplace } from './confirmReplace.ts'
import { filtersKey } from './queries.ts'
import { leavePage, replaceAllowed, RULES_GROUP, rulesGroupHref } from './router.ts'
import { usePeopleSuggestions } from './usePeopleSuggestions.ts'
import {
  addCondition,
  CONDITIONS_MAX,
  fieldLabel,
  FIELDS,
  folderLabel,
  hasRuleErrors,
  moveTargets,
  newRuleDraft,
  opLabel,
  OPS,
  RULE_NAME_MAX,
  RULES_MAX,
  ruleDraft,
  ruleErrors,
  ruleFromDraft,
  ruleTitle,
  VALUE_MAX,
  withRule,
  type ConditionDraft,
  type RuleDraft,
  type RuleErrors,
} from './filters.ts'
import { t } from '../shared/i18n/index.ts'

function CheckChoice({
  label,
  description,
  checked,
  disabled,
  onCheckedChange,
}: {
  label: string
  description?: ReactNode
  checked: boolean
  disabled?: boolean
  onCheckedChange: (checked: boolean) => void
}) {
  return (
    <Field className="account-choice" disabled={disabled}>
      <Checkbox checked={checked} onCheckedChange={(next) => onCheckedChange(next === true)}>
        <CheckboxIndicator />
      </Checkbox>
      <div className="choice-text">
        <FieldLabel>{label}</FieldLabel>
        {description ? <FieldDescription>{description}</FieldDescription> : null}
      </div>
    </Field>
  )
}

function ConditionRow({
  condition,
  number,
  error,
  removable,
  onChange,
  onRemove,
}: {
  condition: ConditionDraft
  number: number
  error?: string
  removable: boolean
  onChange: (change: Partial<ConditionDraft>) => void
  onRemove: () => void
}) {
  return (
    <li className="filter-condition">
      <Field className="filter-condition-field">
        <FieldLabel className="visually-hidden">{t({ defaultMessage: 'Part of the mail, condition {number}' }, { number })}</FieldLabel>
        <Select value={condition.field} onValueChange={(value) => value && onChange({ field: value as FilterField })}>
          <SelectTrigger>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {FIELDS.map((field) => (
              <SelectItem key={field} value={field}>
                {fieldLabel(field)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </Field>
      <Field className="filter-condition-op">
        <FieldLabel className="visually-hidden">{t({ defaultMessage: 'How it compares, condition {number}' }, { number })}</FieldLabel>
        <Select value={condition.op} onValueChange={(value) => value && onChange({ op: value as FilterOp })}>
          <SelectTrigger>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {OPS.map((op) => (
              <SelectItem key={op} value={op}>
                {opLabel(op)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </Field>
      <Field className="filter-condition-value" invalid={error ? true : undefined}>
        <FieldLabel className="visually-hidden">{t({ defaultMessage: 'Text to look for, condition {number}' }, { number })}</FieldLabel>
        <Input
          value={condition.value}
          maxLength={VALUE_MAX}
          autoComplete="off"
          placeholder={condition.field === 'subject' ? 'Invoice' : 'news@example.com'}
          onValueChange={(value) => onChange({ value })}
        />
        {error ? <FieldError match>{error}</FieldError> : null}
      </Field>
      {removable ? (
        <Button className="filter-condition-remove" onClick={onRemove}>
          {t({ defaultMessage: 'Remove' })}<span className="visually-hidden"> condition {number}</span>
        </Button>
      ) : null}
    </li>
  )
}

export function RuleForm({
  rule,
  folders,
  mayForward,
  disabled = false,
  onSubmit,
  onCancel,
}: {
  rule: FilterRule | null
  folders: string[]
  mayForward: boolean
  disabled?: boolean
  // Saves the rule; throws what the form shows.
  onSubmit: (rule: FilterRule) => Promise<void>
  onCancel: () => void
}) {
  const [draft, setDraft] = useState<RuleDraft>(() => (rule ? ruleDraft(rule, folders) : newRuleDraft(folders)))
  const [errors, setErrors] = useState<RuleErrors>({})
  const [form, setForm] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const targets = moveTargets(folders, rule?.folder)
  const suggestions = usePeopleSuggestions()

  function change(next: Partial<RuleDraft>) {
    setDraft((current) => ({ ...current, ...next }))
    setErrors({})
    setForm(null)
  }

  function changeCondition(key: string, next: Partial<ConditionDraft>) {
    change({
      conditions: draft.conditions.map((condition) => (condition.key === key ? { ...condition, ...next } : condition)),
    })
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const found = ruleErrors(draft)
    if (hasRuleErrors(found)) {
      setErrors(found)
      return
    }
    setBusy(true)
    setForm(null)
    try {
      await onSubmit(ruleFromDraft(draft))
    } catch (failure) {
      setForm(accountErrorMessage(failure))
      setBusy(false)
    }
  }

  return (
    <form className="form filter-rule-form" onSubmit={submit} noValidate>
      <fieldset className="mailrules-fieldset" disabled={disabled || busy}>
      <Field name="name" invalid={errors.name ? true : undefined}>
        <FieldLabel>{t({ defaultMessage: 'Name' })}</FieldLabel>
        <Input
          value={draft.name}
          maxLength={RULE_NAME_MAX}
          placeholder={t({ defaultMessage: 'Newsletters' })}
          autoComplete="off"
          onValueChange={(name) => change({ name })}
        />
        <FieldDescription>{t({ defaultMessage: 'Optional, to tell your rules apart.' })}</FieldDescription>
        {errors.name ? <FieldError match>{errors.name}</FieldError> : null}
      </Field>

      <fieldset className="filter-group">
        <legend>{t({ defaultMessage: 'When mail fits' })}</legend>
        {draft.conditions.length > 1 ? (
          <RadioGroup
            aria-label={t({ defaultMessage: 'Which conditions must fit' })}
            value={draft.matchAny ? 'any' : 'all'}
            onValueChange={(value) => value && change({ matchAny: value === 'any' })}
          >
            <Field>
              <Radio value="all">
                <RadioIndicator />
              </Radio>
              <FieldLabel>{t({ defaultMessage: 'All conditions' })}</FieldLabel>
            </Field>
            <Field>
              <Radio value="any">
                <RadioIndicator />
              </Radio>
              <FieldLabel>{t({ defaultMessage: 'Any condition' })}</FieldLabel>
            </Field>
          </RadioGroup>
        ) : null}
        <ul className="filter-conditions">
          {draft.conditions.map((condition, index) => (
            <ConditionRow
              key={condition.key}
              condition={condition}
              number={index + 1}
              error={errors.conditions?.[condition.key]}
              removable={draft.conditions.length > 1}
              onChange={(next) => changeCondition(condition.key, next)}
              onRemove={() => change({ conditions: draft.conditions.filter((other) => other.key !== condition.key) })}
            />
          ))}
        </ul>
        {draft.conditions.length < CONDITIONS_MAX ? (
          <div>
            <Button onClick={() => change({ conditions: addCondition(draft.conditions) })}>{t({ defaultMessage: 'Add condition' })}</Button>
          </div>
        ) : null}
      </fieldset>

      <fieldset className="filter-group">
        <legend>{t({ defaultMessage: 'Then' })}</legend>
        <CheckChoice
          label={t({ defaultMessage: 'Move to a folder' })}
          description={targets.length === 0 ? t({ defaultMessage: 'There are no folders yet. Create one in your mail program first.' }) : undefined}
          checked={draft.move}
          disabled={targets.length === 0}
          onCheckedChange={(move) => change(move ? { move, delete: false } : { move })}
        />
        {draft.move ? (
          <Field className="filter-indent" invalid={errors.folder ? true : undefined}>
            <FieldLabel>{t({ defaultMessage: 'Folder' })}</FieldLabel>
            <Select value={draft.folder || null} onValueChange={(value) => value && change({ folder: value })}>
              <SelectTrigger>
                <SelectValue placeholder={t({ defaultMessage: 'Choose a folder' })} />
              </SelectTrigger>
              <SelectContent>
                {targets.map((folder) => (
                  <SelectItem key={folder} value={folder}>
                    {folderLabel(folder)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            {errors.folder ? <FieldError match>{errors.folder}</FieldError> : null}
          </Field>
        ) : null}
        <CheckChoice label={t({ defaultMessage: 'Mark as read' })} checked={draft.markRead} onCheckedChange={(markRead) => change({ markRead })} />
        <CheckChoice
          label={t({ defaultMessage: 'Forward a copy' })}
          description={mayForward ? undefined : t({ defaultMessage: 'Forwarding is turned off for this mailbox by the people who manage it.' })}
          checked={draft.forward}
          disabled={!mayForward && !draft.forward}
          onCheckedChange={(forward) => change({ forward })}
        />
        {draft.forward ? (
          <div className="filter-indent">
            <AddressPicker
              label={t({ defaultMessage: 'Forward to' })}
              name="forward_to"
              value={draft.forwardTo ? [draft.forwardTo] : []}
              onChange={(next) => change({ forwardTo: next[0] ?? '' })}
              onTextChange={(forwardPending) => change({ forwardPending })}
              suggestions={suggestions}
              max={1}
              placeholder={t({ defaultMessage: 'Search or type an address, like anna@example.com' })}
              error={errors.forwardTo}
            />
          </div>
        ) : null}
        <CheckChoice
          label={t({ defaultMessage: 'Delete' })}
          description={t({ defaultMessage: 'The mail is deleted at once and never reaches a folder, not even the trash.' })}
          checked={draft.delete}
          onCheckedChange={(remove) => change(remove ? { delete: true, move: false } : { delete: false })}
        />
      </fieldset>
      </fieldset>
      {errors.actions ? (
        <p className="form-error" role="alert">
          {errors.actions}
        </p>
      ) : null}
      {form ? (
        <p className="form-error" role="alert">
          {form}
        </p>
      ) : null}
      <div className="form-actions filter-rule-actions">
        <Button type="submit" data-variant="solid" disabled={disabled || busy}>
          {busy ? t({ defaultMessage: 'Saving…' }) : rule ? t({ defaultMessage: 'Save rule' }) : t({ defaultMessage: 'Add rule' })}
        </Button>
        <Button onClick={onCancel} disabled={busy}>
          {t({ defaultMessage: 'Cancel' })}
        </Button>
      </div>
    </form>
  )
}

// The page of one filter rule (/rules/new, /rules/<position>). Saving puts the rule into the mailbox's
// filters at once and goes back to the rules of the account page.
export function FilterRulePage({ index, mailbox }: { index: number | null; mailbox?: string }) {
  const resource = useQuery({
    queryKey: filtersKey(mailbox),
    queryFn: () => loadFilters(mailbox),
    // The form takes its first values from the answer: a page opened again asks afresh.
    gcTime: 0,
  })
  const [replace, setReplace] = useState(replaceAllowed)
  const saveRules = useMutation({
    mutationFn: ({ value, replace, mailbox }: { value: FilterRule[]; replace: boolean; mailbox?: string }) =>
      setFilterRules(value, replace, mailbox),
  })
  const leave = () => leavePage(RULES_GROUP, mailbox)

  // The page replaces the account page: keyboard and screen reader users continue from its title.
  useEffect(() => {
    const title = document.querySelector<HTMLElement>('.account-main h1')
    if (!title) return
    title.tabIndex = -1
    title.focus({ preventScroll: true })
  }, [])
  const adding = index === null
  const title = adding ? t({ defaultMessage: 'Add rule' }) : t({ defaultMessage: 'Change rule' })

  const back = (
    <a
      className="inline-link"
      href={rulesGroupHref}
      onClick={(event) => {
        event.preventDefault()
        leave()
      }}
    >
      <ArrowLeftIcon />
      {t({ defaultMessage: 'Rules' })}
    </a>
  )
  const description = mailbox
    ? t({ defaultMessage: 'What happens to new mail of {mailbox} that fits. Rules are tried from the top; only the first rule that fits is used.' }, { mailbox })
    : t({ defaultMessage: 'What happens to new mail that fits. Rules are tried from the top; only the first rule that fits is used.' })

  // The list had the filters already; the form waits for a fresh answer, so it never starts from an older one.
  if (resource.status === 'pending' || (resource.isFetching && !resource.isFetchedAfterMount)) {
    return (
      <>
        <PageHeader title={title} back={back} />
        <LoadingState label={t({ defaultMessage: 'Loading your filters…' })} />
      </>
    )
  }
  if (resource.status === 'error') {
    if (isSessionEnded(resource.error)) return null
    return (
      <>
        <PageHeader title={title} back={back} />
        <ErrorState
          title={t({ defaultMessage: "Couldn't load your filters" })}
          message={accountErrorMessage(resource.error)}
          onRetry={() => resource.refetch()}
        />
      </>
    )
  }

  const data = resource.data
  const rules = data.rules.filters ?? []
  const rule = index === null ? null : (rules[index] ?? null)
  if (index !== null && !rule) {
    return (
      <>
        <PageHeader title={title} back={back} />
        <p className="notice">{t({ defaultMessage: "This rule doesn't exist any more. It may have been deleted or moved in the meantime." })}</p>
      </>
    )
  }
  if (adding && rules.length >= RULES_MAX) {
    return (
      <>
        <PageHeader title={title} back={back} />
        <p className="notice">
          {t({ defaultMessage: 'There are already {count} rules, the most a mailbox can have. Delete one first.' }, { count: RULES_MAX })}
        </p>
      </>
    )
  }
  const locked = !data.rules.managed && !replace

  async function save(next: FilterRule) {
    try {
      await saveRules.mutateAsync({ value: withRule(rules, index, next), replace: !data.rules.managed, mailbox })
    } catch (error) {
      if (isSessionEnded(error)) return
      // Filters from a mail program arrived meanwhile: show the current state, which locks the form again.
      if (error instanceof AccountError && error.status === 409) {
        setReplace(false)
        void resource.refetch()
      }
      throw error
    }
    const name = ruleTitle(next, index ?? rules.length)
    toast.success(adding ? t({ defaultMessage: 'The rule “{name}” was added.' }, { name }) : t({ defaultMessage: 'The rule “{name}” was saved.' }, { name }))
    leave()
  }

  return (
    <>
      <PageHeader title={rule ? t({ defaultMessage: 'Change “{rule}”' }, { rule: ruleTitle(rule, index ?? 0) }) : title} description={description} back={back} />
      {data.rules.managed ? null : (
        <Section
          title={t({ defaultMessage: 'Filters from a mail program' })}
          description={t({ defaultMessage: 'The out-of-office reply, forwarding and filters of this mailbox were set up in a mail program.' })}
        >
          {replace ? (
            <p className="notice account-notice-first">
              {t({ defaultMessage: 'Saving this rule replaces them: the filters from the mail program stop working.' })}
            </p>
          ) : (
            <div className="record-actions">
              <Button onClick={async () => setReplace(await confirmReplace())}>{t({ defaultMessage: 'Replace them' })}</Button>
            </div>
          )}
        </Section>
      )}
      <RuleForm
        rule={rule}
        folders={data.folders ?? []}
        mayForward={data.may_forward}
        disabled={locked}
        onSubmit={save}
        onCancel={leave}
      />
    </>
  )
}
