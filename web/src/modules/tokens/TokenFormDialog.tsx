import { Button } from '@ui-sdk/react/button'
import { Checkbox, CheckboxIndicator } from '@ui-sdk/react/checkbox'
import { DialogClose } from '@ui-sdk/react/dialog'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/react/radio'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@ui-sdk/react/select'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { ADD } from '../../shared/areas/index.ts'
import { FormDialog } from '../../shared/ui/index.ts'
import { DEFAULT_EXPIRY, EXPIRY_OPTIONS, toNewToken, validateTokenDraft, type TokenDraftErrors, type TokenExpiry } from './rules.ts'
import type { NewToken, TokenAccess } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

type FormErrors = TokenDraftErrors & { form?: string }

function TokenForm({ onSubmit }: { onSubmit: (token: NewToken) => Promise<void> }) {
  const [name, setName] = useState('')
  const [access, setAccess] = useState<TokenAccess>('read')
  const [expiry, setExpiry] = useState<TokenExpiry>(DEFAULT_EXPIRY)
  const [forwardOutside, setForwardOutside] = useState(false)
  const [errors, setErrors] = useState<FormErrors>({})
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const draft = { name, access, expiry, forwardOutside }
    const found = validateTokenDraft(draft)
    if (found.name) {
      setErrors(found)
      return
    }
    setErrors({})
    setBusy(true)
    try {
      await onSubmit(toNewToken(draft))
    } catch (error) {
      setErrors({ form: errorMessage(error) })
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      <Field name="name" invalid={errors.name ? true : undefined}>
        <FieldLabel>{t({ defaultMessage: 'Token name' })}</FieldLabel>
        <Input
          value={name}
          autoComplete="off"
          spellCheck={false}
          placeholder={t({ defaultMessage: 'AI assistant' })}
          autoFocus
          onValueChange={(value) => {
            setName(value)
            setErrors((current) => ({ ...current, name: undefined, form: undefined }))
          }}
        />
        <FieldDescription>{t({ defaultMessage: 'Helps you remember which program uses it. It shows in the activity log.' })}</FieldDescription>
        {errors.name ? <FieldError match>{errors.name}</FieldError> : null}
      </Field>

      <Field>
        <FieldLabel>{t({ defaultMessage: 'What it may do' })}</FieldLabel>
        <RadioGroup value={access} onValueChange={(value) => value && setAccess(value as TokenAccess)}>
          <Field>
            <Radio value="read">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>{t({ defaultMessage: 'Read only' })}</FieldLabel>
              <FieldDescription>{t({ defaultMessage: "Can look at domains, mailboxes, settings and the activity, but can't change anything." })}</FieldDescription>
            </div>
          </Field>
          <Field>
            <Radio value="write">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>{t({ defaultMessage: 'Read and change' })}</FieldLabel>
              <FieldDescription>
                {t({ defaultMessage: "Can also add and delete domains and mailboxes and change settings, like you. It can't read or move mail, set or see passwords, or add administrators." })}
              </FieldDescription>
            </div>
          </Field>
        </RadioGroup>
      </Field>

      {access === 'write' ? (
        <Field className="token-outside">
          <Checkbox checked={forwardOutside} onCheckedChange={(next) => setForwardOutside(next === true)}>
            <CheckboxIndicator />
          </Checkbox>
          <div className="choice-text">
            <FieldLabel>{t({ defaultMessage: 'May forward mail to outside addresses' })}</FieldLabel>
            <FieldDescription>
              {t({ defaultMessage: 'Lets it make mailboxes and forwarding addresses send mail on to addresses outside this server. Leave this off unless the program needs it: someone who gets hold of the token could otherwise redirect mail to themselves.' })}
            </FieldDescription>
          </div>
        </Field>
      ) : null}

      <Field name="expiry">
        <FieldLabel>{t({ defaultMessage: 'Stops working after' })}</FieldLabel>
        <Select value={expiry} onValueChange={(value) => value && setExpiry(value as TokenExpiry)}>
          <SelectTrigger>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {EXPIRY_OPTIONS().map((option) => (
              <SelectItem key={option.value} value={option.value}>
                {option.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <FieldDescription>
          {expiry === 'never'
            ? t({ defaultMessage: 'Works until you delete it. A token that expires limits the damage if it leaks.' })
            : t({ defaultMessage: 'After that, programs using it are turned away. Add a new token then.' })}
        </FieldDescription>
      </Field>

      {errors.form ? (
        <p className="form-error" role="alert">
          {errors.form}
        </p>
      ) : null}
      <div className="form-actions">
        <DialogClose disabled={busy}>{t({ defaultMessage: 'Cancel' })}</DialogClose>
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? t({ defaultMessage: 'Adding…' }) : ADD.token}
        </Button>
      </div>
    </form>
  )
}

type TokenFormDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  onSubmit: (token: NewToken) => Promise<void>
}

export function TokenFormDialog({ open, onOpenChange, onSubmit }: TokenFormDialogProps) {
  return (
    <FormDialog
      open={open}
      onOpenChange={onOpenChange}
      title={ADD.token}
      description={t({ defaultMessage: "Make a token for an AI assistant or a script. You'll see it once, right after you add it." })}
    >
      <TokenForm onSubmit={onSubmit} />
    </FormDialog>
  )
}
