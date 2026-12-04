import { Button } from '@ui-sdk/react/button'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { useRef, useState, type FormEvent, type KeyboardEvent } from 'react'
import { accountErrorMessage, isSessionEnded } from './api.ts'
import { NAME_MAX, validateDisplayName } from './rules.ts'
import { t } from '../shared/i18n/index.ts'

// The person's name in the summary at the top of the page, changed right there: "Change" turns it into a field
// with Save and Cancel.
export function DisplayName({
  current,
  editing: startEditing = false,
  onSubmit,
}: {
  current: string
  // Starts as the field (tests).
  editing?: boolean
  // Saves the name; throws what the field shows.
  onSubmit: (name: string) => Promise<void>
}) {
  const [editing, setEditing] = useState(startEditing)
  const [name, setName] = useState(current)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const changeButton = useRef<HTMLButtonElement>(null)

  function start() {
    setName(current)
    setError(null)
    setEditing(true)
  }

  function stop() {
    setEditing(false)
    setBusy(false)
    // Keyboard users continue where they started.
    requestAnimationFrame(() => changeButton.current?.focus())
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const found = validateDisplayName(name)
    if (found) {
      setError(found)
      return
    }
    if (name.trim() === current) {
      stop()
      return
    }
    setError(null)
    setBusy(true)
    try {
      await onSubmit(name.trim())
      stop()
    } catch (failure) {
      setBusy(false)
      if (!isSessionEnded(failure)) setError(accountErrorMessage(failure))
    }
  }

  function onKeyDown(event: KeyboardEvent) {
    if (event.key === 'Escape' && !busy) {
      event.preventDefault()
      stop()
    }
  }

  if (!editing) {
    return (
      <>
        {current ? <span>{current}</span> : <span className="muted">{t({ defaultMessage: 'No name set' })}</span>}
        <Button ref={changeButton} className="link-button" onClick={start}>
          {t({ defaultMessage: 'Change' })}<span className="visually-hidden"> {t({ defaultMessage: 'name' })}</span>
        </Button>
      </>
    )
  }

  return (
    <form className="account-name-form" onSubmit={submit} onKeyDown={onKeyDown} noValidate>
      <Field name="display_name" invalid={error ? true : undefined} className="account-name-field">
        <FieldLabel className="visually-hidden">{t({ defaultMessage: 'Your name' })}</FieldLabel>
        <Input
          value={name}
          placeholder={t({ defaultMessage: 'Anna Example' })}
          maxLength={NAME_MAX}
          autoComplete="name"
          autoFocus
          disabled={busy}
          onValueChange={(value) => {
            setName(value)
            setError(null)
          }}
        />
        <FieldDescription>
          {t({ defaultMessage: 'The name people see with the mail you send. Leave it empty to send without a name.' })}
        </FieldDescription>
        {error ? <FieldError match>{error}</FieldError> : null}
      </Field>
      <div className="account-name-actions">
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? t({ defaultMessage: 'Saving…' }) : 'Save'}
          <span className="visually-hidden"> {t({ defaultMessage: 'name' })}</span>
        </Button>
        <Button onClick={stop} disabled={busy}>
          {t({ defaultMessage: 'Cancel' })}
        </Button>
      </div>
    </form>
  )
}
