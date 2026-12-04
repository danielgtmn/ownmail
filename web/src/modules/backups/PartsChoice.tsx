import type { ReactNode } from 'react'
import { Checkbox, CheckboxIndicator } from '@ui-sdk/react/checkbox'
import { Field, FieldDescription, FieldLabel } from '@ui-sdk/react/field'
import { AREA } from '../../shared/areas/index.ts'
import { guideHref, hrefFor } from '../../shared/routing/index.ts'
import { ALL_PARTS, type BackupPart } from './api.ts'
import { normalParts, PART_INFO } from './rules.ts'
import { FormattedMessage, t } from '../../shared/i18n/index.ts'

// How to bring back a whole server: OwnMail's documentation (it can't happen here, the server may be
// the thing that's gone).
const RESTORE_GUIDE = guideHref('Backups')

// Where single mailboxes are left out of every backup.
export function LeaveOutHint() {
  return (
    <p className="muted backup-fine">
      <FormattedMessage
        defaultMessage="Single mailboxes can be left out of every backup on their own pages, under <a>{area}</a>."
        values={{
          area: AREA.domains,
          a: (c) => (
            <a className="inline-link" href={hrefFor('domains')}>
              {c}
            </a>
          ),
        }}
      />
    </p>
  )
}

export function GuideLink({ children }: { children: ReactNode }) {
  return (
    <a className="inline-link" href={RESTORE_GUIDE} target="_blank" rel="noreferrer noopener">
      {children}
      <span className="visually-hidden"> {t({ defaultMessage: '(opens in a new tab)' })}</span>
    </a>
  )
}

// Single mailboxes are restored on their own pages; the whole server from the guide.
export function RestoreHint() {
  return (
    <p className="muted backup-fine">
      <FormattedMessage
        defaultMessage="The mail of a single mailbox comes back from the mailbox's page. To bring back the whole server, on this one or a new one, follow <guide>the guide to restoring a server</guide>."
        values={{ guide: (c) => <GuideLink>{c}</GuideLink> }}
      />
    </p>
  )
}

function markAutofocus(element: HTMLElement | null) {
  element?.setAttribute('autofocus', '')
}

// What a place backs up. The server's settings and accounts are always part
// of it: they are shown ticked and can't be unticked. autoFocus puts the
// focus (and so the scroll position of the dialog) on the first part that
// can be chosen: the dialog focuses an element with the autofocus attribute
// when it opens, which React's autoFocus doesn't write, so the ref sets it.
export function PartsChoice({
  value,
  disabled,
  autoFocus,
  quietLegend,
  onChange,
}: {
  value: readonly BackupPart[]
  disabled?: boolean
  autoFocus?: boolean
  /** The section around it already says "What is backed up": the legend is only read out. */
  quietLegend?: boolean
  onChange: (parts: BackupPart[]) => void
}) {
  const first = ALL_PARTS.find((part) => part !== 'server')
  return (
    <fieldset className="backup-fieldset backup-parts">
      <legend className={quietLegend ? 'visually-hidden' : undefined}>{t({ defaultMessage: 'What is backed up' })}</legend>
      {ALL_PARTS.map((part) => {
        const always = part === 'server'
        return (
          <Field key={part} className="backup-part" disabled={disabled || always}>
            <Checkbox
              checked={always || value.includes(part)}
              disabled={disabled || always}
              autoFocus={autoFocus && part === first ? true : undefined}
              ref={autoFocus && part === first ? markAutofocus : undefined}
              onCheckedChange={(next) =>
                onChange(normalParts(next === true ? [...value, part] : value.filter((p) => p !== part)))
              }
            >
              <CheckboxIndicator />
            </Checkbox>
            <div className="choice-text">
              <FieldLabel>{PART_INFO()[part].label}</FieldLabel>
              <FieldDescription>{PART_INFO()[part].description}</FieldDescription>
            </div>
          </Field>
        )
      })}
      <LeaveOutHint />
    </fieldset>
  )
}
