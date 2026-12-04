import { Button } from '@ui-sdk/react/button'
import { DialogClose } from '@ui-sdk/react/dialog'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { ADD } from '../../shared/areas/index.ts'
import { PASSWORD_MIN, validateEmail, validatePassword } from '../../shared/session/index.ts'
import { FormDialog, PasswordField } from '../../shared/ui/index.ts'
import { AccessChoice } from './AccessChoice.tsx'
import { accessProblem } from './access.ts'
import type { AdminAccess } from './api.ts'
import { t } from '../../shared/i18n/index.ts'

type Errors = { email?: string; password?: string; access?: string; form?: string }

export type NewAdmin = { email: string; password: string; access: AdminAccess }

function AddAdminForm({ onSubmit }: { onSubmit: (admin: NewAdmin) => Promise<void> }) {
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [access, setAccess] = useState<AdminAccess>({ all_domains: true, domains: [] })
  const [errors, setErrors] = useState<Errors>({})
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const found: Errors = {}
    const emailError = validateEmail(email)
    if (emailError) found.email = emailError
    const passwordError = validatePassword(password)
    if (passwordError) found.password = passwordError
    const problem = accessProblem(access)
    if (problem) found.access = problem
    if (found.email || found.password || found.access) {
      setErrors(found)
      return
    }
    setErrors({})
    setBusy(true)
    try {
      await onSubmit({ email: email.trim(), password, access })
    } catch (error) {
      setErrors({ form: errorMessage(error) })
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      <Field name="email" invalid={errors.email ? true : undefined}>
        <FieldLabel>{t({ defaultMessage: 'E-mail address' })}</FieldLabel>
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
        <FieldDescription>{t({ defaultMessage: 'They sign in with this.' })}</FieldDescription>
        {errors.email ? <FieldError match>{errors.email}</FieldError> : null}
      </Field>
      <PasswordField
        name="password"
        label={t({ defaultMessage: 'Initial password' })}
        autoComplete="new-password"
        value={password}
        description={t({ defaultMessage: 'At least {PASSWORD_MIN} characters. Share it with them; they can change it after signing in.' }, { PASSWORD_MIN })}
        error={errors.password}
        onValueChange={(value) => {
          setPassword(value)
          setErrors((current) => ({ ...current, password: undefined, form: undefined }))
        }}
      />
      <AccessChoice
        value={access}
        error={errors.access}
        disabled={busy}
        onChange={(next) => {
          setAccess(next)
          setErrors((current) => ({ ...current, access: undefined, form: undefined }))
        }}
      />
      {errors.form ? (
        <p className="form-error" role="alert">
          {errors.form}
        </p>
      ) : null}
      <div className="form-actions">
        <DialogClose disabled={busy}>{t({ defaultMessage: 'Cancel' })}</DialogClose>
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? t({ defaultMessage: 'Adding…' }) : ADD.admin}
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
  onSubmit: (admin: NewAdmin) => Promise<void>
}) {
  return (
    <FormDialog
      open={open}
      onOpenChange={onOpenChange}
      title={ADD.admin}
      description={t({ defaultMessage: 'Someone who can sign in here to manage the whole server or only some domains.' })}
    >
      <AddAdminForm onSubmit={onSubmit} />
    </FormDialog>
  )
}
