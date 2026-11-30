import { Button } from '@ui-sdk/react/button'
import { DialogClose } from '@ui-sdk/react/dialog'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { ADD } from '../../shared/areas/index.ts'
import { PASSWORD_MIN, validateEmail, validatePassword } from '../../shared/session/index.ts'
import { FormDialog, PasswordField } from '../../shared/ui/index.ts'

type Errors = { email?: string; password?: string; form?: string }

function AddAdminForm({ onSubmit }: { onSubmit: (email: string, password: string) => Promise<void> }) {
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [errors, setErrors] = useState<Errors>({})
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const found: Errors = {}
    const emailError = validateEmail(email)
    if (emailError) found.email = emailError
    const passwordError = validatePassword(password)
    if (passwordError) found.password = passwordError
    if (found.email || found.password) {
      setErrors(found)
      return
    }
    setErrors({})
    setBusy(true)
    try {
      await onSubmit(email.trim(), password)
    } catch (error) {
      setErrors({ form: errorMessage(error) })
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      <Field name="email" invalid={errors.email ? true : undefined}>
        <FieldLabel>E-mail address</FieldLabel>
        <Input
          type="email"
          value={email}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          autoFocus
          onValueChange={(value) => {
            setEmail(value)
            setErrors((current) => ({ ...current, email: undefined, form: undefined }))
          }}
        />
        <FieldDescription>They sign in with this.</FieldDescription>
        {errors.email ? <FieldError match>{errors.email}</FieldError> : null}
      </Field>
      <PasswordField
        name="password"
        label="Initial password"
        autoComplete="new-password"
        value={password}
        description={`At least ${PASSWORD_MIN} characters. Share it with them; they can change it after signing in.`}
        error={errors.password}
        onValueChange={(value) => {
          setPassword(value)
          setErrors((current) => ({ ...current, password: undefined, form: undefined }))
        }}
      />
      {errors.form ? (
        <p className="form-error" role="alert">
          {errors.form}
        </p>
      ) : null}
      <div className="form-actions">
        <DialogClose disabled={busy}>Cancel</DialogClose>
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? 'Adding…' : ADD.admin}
        </Button>
      </div>
    </form>
  )
}

export function AddAdminDialog({
  open,
  onOpenChange,
  onSubmit,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  onSubmit: (email: string, password: string) => Promise<void>
}) {
  return (
    <FormDialog
      open={open}
      onOpenChange={onOpenChange}
      title={ADD.admin}
      description="Administrators manage every domain, mailbox and setting of this mail server."
    >
      <AddAdminForm onSubmit={onSubmit} />
    </FormDialog>
  )
}
