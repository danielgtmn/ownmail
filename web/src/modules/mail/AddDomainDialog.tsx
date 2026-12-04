import { Button } from '@ui-sdk/react/button'
import { DialogClose } from '@ui-sdk/react/dialog'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { ADD } from '../../shared/areas/index.ts'
import { FormDialog } from '../../shared/ui/index.ts'
import { validateMailDomain } from './rules.ts'
import { t } from '../../shared/i18n/index.ts'

function AddDomainForm({ initial, onSubmit }: { initial: string; onSubmit: (domain: string) => Promise<void> }) {
  const [domain, setDomain] = useState(initial)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const problem = validateMailDomain(domain)
    if (problem) {
      setError(problem)
      return
    }
    setBusy(true)
    try {
      await onSubmit(domain.trim().toLowerCase().replace(/\.$/, ''))
    } catch (failure) {
      setError(errorMessage(failure))
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      <Field name="domain" invalid={error ? true : undefined}>
        <FieldLabel>{t({ defaultMessage: 'Domain' })}</FieldLabel>
        <Input
          value={domain}
          placeholder={t({ defaultMessage: 'example.com' })}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          autoFocus
          onValueChange={(value) => {
            setDomain(value)
            setError(null)
          }}
        />
        <FieldDescription>
          {t({ defaultMessage: "The part after the @. Afterwards you get the records to enter at the provider where the domain's DNS is managed; mail arrives here once they are in place." })}
        </FieldDescription>
        {error ? <FieldError match>{error}</FieldError> : null}
      </Field>
      <div className="form-actions">
        <DialogClose disabled={busy}>{t({ defaultMessage: 'Cancel' })}</DialogClose>
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? t({ defaultMessage: 'Adding…' }) : ADD.domain}
        </Button>
      </div>
    </form>
  )
}

export function AddDomainDialog({
  open,
  onOpenChange,
  initialDomain = '',
  onSubmit,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  initialDomain?: string
  onSubmit: (domain: string) => Promise<void>
}) {
  return (
    <FormDialog
      open={open}
      onOpenChange={onOpenChange}
      title={ADD.domain}
      description={t({ defaultMessage: 'Receive and send mail for addresses on a domain of yours.' })}
    >
      <AddDomainForm initial={initialDomain} onSubmit={onSubmit} />
    </FormDialog>
  )
}
