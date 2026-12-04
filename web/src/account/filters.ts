import { validForwardAddress } from '../shared/mailrules/index.ts'
import type { FilterCondition, FilterField, FilterOp, FilterRule, MailboxAccess } from './api.ts'
import { t } from '../shared/i18n/index.ts'

// The simple filter editor. Limits are the mail server's (internal/mail/config/rules.go).
export const RULES_MAX = 50
export const CONDITIONS_MAX = 10
export const VALUE_MAX = 256
export const RULE_NAME_MAX = 64

export const FIELDS: FilterField[] = ['from', 'to', 'subject', 'list']
export const OPS: FilterOp[] = ['contains', 'is']

export function fieldLabel(field: FilterField): string {
  switch (field) {
    case 'from':
      return t({ defaultMessage: 'From', description: 'A filter condition looks at the sender' })
    case 'to':
      return t({ defaultMessage: 'To or Cc' })
    case 'subject':
      return t({ defaultMessage: 'Subject' })
    case 'list':
      return t({ defaultMessage: 'Mailing list' })
  }
  return field
}

export function opLabel(op: FilterOp): string {
  return op === 'is'
    ? t({ defaultMessage: 'is', description: 'A filter condition: the field is exactly the value' })
    : t({ defaultMessage: 'contains', description: 'A filter condition: the field contains the value' })
}

let counter = 0
function nextKey(): string {
  counter += 1
  return `k${counter}`
}

export type ConditionDraft = FilterCondition & { key: string }

export type RuleDraft = {
  name: string
  matchAny: boolean
  conditions: ConditionDraft[]
  move: boolean
  folder: string
  markRead: boolean
  forward: boolean
  forwardTo: string
  // Text typed into the forwarding address field that isn't an address yet.
  forwardPending?: string
  delete: boolean
}

export function folderLabel(folder: string): string {
  return folder.toUpperCase() === 'INBOX' ? 'Inbox' : folder
}

// Folders a rule can move mail to; the inbox is where mail goes anyway.
export function moveTargets(folders: string[], current = ''): string[] {
  const list = folders.filter((folder) => folder.toUpperCase() !== 'INBOX')
  if (current && !list.includes(current)) list.push(current)
  return list
}

export function newCondition(): ConditionDraft {
  return { key: nextKey(), field: 'from', op: 'contains', value: '' }
}

export function newRuleDraft(folders: string[]): RuleDraft {
  return {
    name: '',
    matchAny: false,
    conditions: [newCondition()],
    move: false,
    folder: moveTargets(folders)[0] ?? '',
    markRead: false,
    forward: false,
    forwardTo: '',
    delete: false,
  }
}

export function ruleDraft(rule: FilterRule, folders: string[]): RuleDraft {
  return {
    name: rule.name,
    matchAny: rule.match_any,
    conditions: (rule.conditions.length > 0 ? rule.conditions : [{ field: 'from', op: 'contains', value: '' }]).map(
      (condition) => ({ ...condition, key: nextKey() }) as ConditionDraft,
    ),
    move: Boolean(rule.folder),
    folder: rule.folder || moveTargets(folders)[0] || '',
    markRead: Boolean(rule.mark_read),
    forward: Boolean(rule.forward_to),
    forwardTo: rule.forward_to ?? '',
    delete: Boolean(rule.delete),
  }
}

// Exactly the fields the server knows; actions only when they're on.
export function ruleFromDraft(draft: RuleDraft): FilterRule {
  const rule: FilterRule = {
    name: draft.name.trim(),
    match_any: draft.matchAny,
    conditions: draft.conditions.map(({ field, op, value }) => ({ field, op, value: value.trim() })),
  }
  if (draft.move && draft.folder && !draft.delete) rule.folder = draft.folder
  if (draft.markRead) rule.mark_read = true
  if (draft.forward && draft.forwardTo.trim()) rule.forward_to = draft.forwardTo.trim().toLowerCase()
  if (draft.delete) rule.delete = true
  return rule
}

export type RuleErrors = {
  name?: string
  conditions?: Record<string, string>
  actions?: string
  folder?: string
  forwardTo?: string
}

export function ruleErrors(draft: RuleDraft): RuleErrors {
  const errors: RuleErrors = {}
  const name = draft.name.trim()
  if ([...name].length > RULE_NAME_MAX) errors.name = t({ defaultMessage: 'Use at most {count} characters.' }, { count: RULE_NAME_MAX })
  else if (/[<>"\r\n]/.test(name)) errors.name = t({ defaultMessage: 'Use a single line without < > and ".' })

  const conditions: Record<string, string> = {}
  for (const condition of draft.conditions) {
    const value = condition.value.trim()
    if (!value) conditions[condition.key] = t({ defaultMessage: 'Enter what to look for.' })
    else if ([...value].length > VALUE_MAX) conditions[condition.key] = t({ defaultMessage: 'Use at most {count} characters.' }, { count: VALUE_MAX })
    else if (/[\r\n]/.test(value)) conditions[condition.key] = t({ defaultMessage: 'Use a single line.' })
  }
  if (Object.keys(conditions).length > 0) errors.conditions = conditions

  if (draft.move && !draft.folder) errors.folder = t({ defaultMessage: 'Choose a folder.' })
  if (draft.forward && draft.forwardPending?.trim()) errors.forwardTo = t({ defaultMessage: 'Add the address you started typing, or remove it.' })
  else if (draft.forward && !draft.forwardTo.trim()) errors.forwardTo = t({ defaultMessage: 'Enter the address to forward to.' })
  else if (draft.forward && !validForwardAddress(draft.forwardTo)) {
    errors.forwardTo = t({ defaultMessage: 'Enter a whole e-mail address, like anna@example.com.' })
  }
  if (draft.conditions.length === 0) errors.actions = t({ defaultMessage: 'Add at least one condition.' })
  else if (!draft.move && !draft.markRead && !draft.forward && !draft.delete) {
    errors.actions = t({ defaultMessage: 'Choose at least one thing to do with the mail.' })
  } else if (draft.move && draft.delete) errors.actions = t({ defaultMessage: 'Mail can be moved or deleted, not both.' })
  return errors
}

export function hasRuleErrors(errors: RuleErrors): boolean {
  return Boolean(errors.name || errors.conditions || errors.actions || errors.folder || errors.forwardTo)
}

export function addCondition(conditions: ConditionDraft[]): ConditionDraft[] {
  return conditions.length >= CONDITIONS_MAX ? conditions : [...conditions, newCondition()]
}

// ---- the list of rules ----

export function moveRule<T>(list: T[], index: number, by: -1 | 1): T[] {
  const to = index + by
  if (index < 0 || index >= list.length || to < 0 || to >= list.length) return list
  const next = [...list]
  ;[next[index], next[to]] = [next[to], next[index]]
  return next
}

// The rules with the one at index replaced, or with a new one at the end (index null).
export function withRule(rules: FilterRule[], index: number | null, rule: FilterRule): FilterRule[] {
  if (index === null || index >= rules.length) return [...rules, rule]
  return rules.map((existing, at) => (at === index ? rule : existing))
}

function conditionText(condition: FilterCondition): string {
  return t(
    {
      defaultMessage:
        '{field, select, from {from} to {to or Cc} subject {subject} list {mailing list} other {{field}}} {op, select, is {is} other {contains}} “{value}”',
      description: 'One condition of a filter rule, after “When”',
    },
    { field: condition.field, op: condition.op, value: condition.value },
  )
}

// "From contains “shop”" and "Move to Archive, mark as read", for the list.
export function describeRule(rule: FilterRule): { when: string; then: string } {
  const when = rule.conditions.map(conditionText).join(' ' + (rule.match_any ? t({ defaultMessage: 'or', description: 'Between two conditions of a filter rule' }) : t({ defaultMessage: 'and', description: 'Between two conditions of a filter rule' })) + ' ')
  const actions: string[] = []
  if (rule.delete) actions.push(t({ defaultMessage: 'Delete' }))
  if (rule.folder) actions.push(t({ defaultMessage: 'Move to {folder}' }, { folder: folderLabel(rule.folder) }))
  if (rule.mark_read) actions.push(actions.length > 0 ? t({ defaultMessage: 'mark as read' }) : t({ defaultMessage: 'Mark as read' }))
  if (rule.forward_to) actions.push(actions.length > 0 ? t({ defaultMessage: 'forward to {forward_to}' }, { forward_to: rule.forward_to }) : t({ defaultMessage: 'Forward to {forward_to}' }, { forward_to: rule.forward_to }))
  return { when: t({ defaultMessage: 'When {when}' }, { when }), then: actions.join(', ') }
}

export function ruleTitle(rule: FilterRule, index: number): string {
  return rule.name || t({ defaultMessage: 'Rule {number}' }, { number: index + 1 })
}

// ---- other mailboxes ----

// The other mailboxes whose out-of-office reply, forwarding and filters the person may change (the Manage right).
export function managedMailboxes(access: MailboxAccess[]): MailboxAccess[] {
  return access.filter((entry) => entry.rights.includes('manage'))
}
