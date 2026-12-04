import { Button } from '@ui-sdk/react/button'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent, type ReactNode } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { t } from '../../shared/i18n/index.ts'

// Changing one value that is already shown on the page happens where it is shown, not in a dialog.

type FormProps = {
  label: string
  current: string
  maxLength?: number
  placeholder?: string
  description?: string
  // A problem with the value, or null; checked before saving.
  validate?: (value: string) => string | null
  saveLabel?: string
  // Saves the trimmed value; a thrown error is shown next to the field.
  onSave: (value: string) => Promise<void>
  onCancel: () => void
}

// InlineTextForm is the editing state: one field with Save and Cancel. Escape cancels.
export function InlineTextForm({
  label,
  current,
  maxLength,
  placeholder,
  description,
  validate,
  saveLabel = t({ defaultMessage: 'Save' }),
  onSave,
  onCancel,
}: FormProps) {
  const [value, setValue] = useState(current)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const problem = validate?.(value) ?? null
    if (problem) {
      setError(problem)
      return
    }
    setBusy(true)
    try {
      await onSave(value.trim())
    } catch (failure) {
      setError(errorMessage(failure))
      setBusy(false)
    }
  }

  function keyDown(event: KeyboardEvent<HTMLFormElement>) {
    if (event.key === 'Escape' && !busy) {
      event.preventDefault()
      onCancel()
    }
  }

  return (
    <form className="inline-edit" onSubmit={submit} onKeyDown={keyDown} noValidate>
      <Field name="value" invalid={error ? true : undefined}>
        <FieldLabel>{label}</FieldLabel>
        <div className="inline-edit-row">
          <Input
            value={value}
            maxLength={maxLength}
            placeholder={placeholder}
            autoComplete="off"
            autoFocus
            disabled={busy}
            onValueChange={(next) => {
              setValue(next)
              setError(null)
            }}
          />
          <Button type="submit" data-variant="solid" disabled={busy}>
            {busy ? t({ defaultMessage: 'Saving…' }) : saveLabel}
          </Button>
          <Button disabled={busy} onClick={onCancel}>
            {t({ defaultMessage: 'Cancel' })}
          </Button>
        </div>
        {description ? <FieldDescription>{description}</FieldDescription> : null}
        {error ? <FieldError match>{error}</FieldError> : null}
      </Field>
    </form>
  )
}

// InlineText shows a value with a button to change it in place.
export function InlineText({
  label,
  value,
  empty,
  editLabel = t({ defaultMessage: 'Change' }),
  subject,
  editing,
  onEditingChange,
  ...form
}: Omit<FormProps, 'current' | 'onCancel'> & {
  value: string
  // Shown while there is no value.
  empty: ReactNode
  editLabel?: string
  // Read out after the button's label, so it is clear what it changes.
  subject: string
  editing: boolean
  onEditingChange: (editing: boolean) => void
}) {
  // Once the field closes (saved or cancelled), focus goes back to the button that opened it.
  const button = useRef<HTMLButtonElement>(null)
  const wasEditing = useRef(editing)
  useEffect(() => {
    if (wasEditing.current && !editing) button.current?.focus()
    wasEditing.current = editing
  }, [editing])
  if (editing) {
    return <InlineTextForm label={label} current={value} {...form} onCancel={() => onEditingChange(false)} />
  }
  return (
    <div className="inline-text">
      <div className="inline-text-value">
        <span className="inline-text-label">{label}</span>
        <span>{value || <span className="muted">{empty}</span>}</span>
      </div>
      <Button ref={button} onClick={() => onEditingChange(true)}>
        {editLabel}
        <span className="visually-hidden"> {subject}</span>
      </Button>
    </div>
  )
}
