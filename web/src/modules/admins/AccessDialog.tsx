import { Button } from '@ui-sdk/react/button'
import { DialogClose } from '@ui-sdk/react/dialog'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import type { Admin } from '../../shared/session/index.ts'
import { FormDialog } from '../../shared/ui/index.ts'
import { AccessChoice } from './AccessChoice.tsx'
import { accessProblem } from './access.ts'
import type { AdminAccess } from './api.ts'
import { t } from '../../shared/i18n/index.ts'

function AccessForm({ admin, onSubmit }: { admin: Admin; onSubmit: (access: AdminAccess) => Promise<void> }) {
  const [access, setAccess] = useState<AdminAccess>({ all_domains: admin.all_domains, domains: admin.domains })
  const [errors, setErrors] = useState<{ access?: string; form?: string }>({})
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const problem = accessProblem(access)
    if (problem) {
      setErrors({ access: problem })
      return
    }
    setErrors({})
    setBusy(true)
    try {
      await onSubmit(access)
    } catch (failure) {
      setErrors({ form: errorMessage(failure) })
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      <AccessChoice
        value={access}
        error={errors.access}
        disabled={busy}
        onChange={(next) => {
          setAccess(next)
          setErrors({})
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
          {busy ? t({ defaultMessage: 'Saving…' }) : t({ defaultMessage: 'Save' })}
        </Button>
      </div>
    </form>
  )
}

// Changes what another administrator manages; it applies to them at once.
export function AccessDialog({
  admin,
  onOpenChange,
  onSubmit,
}: {
  admin: Admin | null
  onOpenChange: (open: boolean) => void
  onSubmit: (admin: Admin, access: AdminAccess) => Promise<void>
}) {
  return (
    <FormDialog
      open={admin !== null}
      onOpenChange={onOpenChange}
      title={admin ? t({ defaultMessage: 'What {email} manages' }, { email: admin.email }) : t({ defaultMessage: 'What they manage' })}
      description={t({ defaultMessage: 'The change applies at once, also to their access tokens.' })}
    >
      {admin ? <AccessForm key={admin.id} admin={admin} onSubmit={(access) => onSubmit(admin, access)} /> : null}
    </FormDialog>
  )
}
