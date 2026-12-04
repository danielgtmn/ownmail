import { Button } from '@ui-sdk/react/button'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { useMutation } from '../../shared/query/index.ts'
import { announceSaved, saveSettings, testRelay, type RelayCheck, type RelayInput, type ServerSettings } from '../../shared/settings/index.ts'
import { PasswordField } from '../../shared/ui/index.ts'
import { cancelOnEscape } from './inline.ts'
import { relayDraftErrors, relayInput, type RelayDraft, type RelayErrors } from './relay.ts'
import { t } from '../../shared/i18n/index.ts'

type Props = { settings: ServerSettings; onSaved: (settings: ServerSettings) => void; onDone: () => void }

// RelayForm sets the server all mail to other servers goes through, tests the connection to it, or removes it.
export function RelayForm({ settings, onSaved, onDone }: Props) {
  const saved = settings.mail_relay
  const [draft, setDraft] = useState<RelayDraft>({
    host: saved?.host ?? '',
    port: String(saved?.port ?? 465),
    username: saved?.username ?? '',
    password: '',
  })
  const [errors, setErrors] = useState<RelayErrors>({})
  const [check, setCheck] = useState<RelayCheck | null>(null)
  const save = useMutation({ mutationFn: saveSettings })
  const test = useMutation({ mutationFn: testRelay })

  function change(next: Partial<RelayDraft>) {
    setDraft((current) => ({ ...current, ...next }))
    setErrors({})
    setCheck(null)
  }

  function input(): RelayInput | null {
    const found = relayDraftErrors(draft, saved)
    if (Object.keys(found).length > 0) {
      setErrors(found)
      return null
    }
    return relayInput(draft)
  }

  async function runTest() {
    const relay = input()
    if (!relay) return
    try {
      setCheck(await test.mutateAsync(relay))
    } catch (caught) {
      setErrors({ form: errorMessage(caught) })
    }
  }

  async function submit(event: FormEvent) {
    event.preventDefault()
    const relay = input()
    if (!relay) return
    try {
      const result = await save.mutateAsync({ mail_relay: relay })
      onSaved(result.settings)
      announceSaved(result, t({ defaultMessage: 'Mail to other servers now goes through {host}.' }, { host: relay.host }))
      onDone()
    } catch (caught) {
      setErrors({ form: errorMessage(caught) })
    }
  }

  async function remove() {
    try {
      const result = await save.mutateAsync({ mail_relay: { host: '', port: 0, username: '' } })
      onSaved(result.settings)
      announceSaved(result, t({ defaultMessage: 'Mail to other servers is sent directly again.' }))
      onDone()
    } catch (caught) {
      setErrors({ form: errorMessage(caught) })
    }
  }

  const busy = save.isPending || test.isPending
  return (
    <form className="form setting-form" onSubmit={submit} onKeyDown={cancelOnEscape(onDone)} noValidate>
      <Field invalid={errors.host ? true : undefined}>
        <FieldLabel>{t({ defaultMessage: 'Server' })}</FieldLabel>
        <Input
          value={draft.host}
          placeholder={t({ defaultMessage: 'smtp.example.com' })}
          autoComplete="off"
          spellCheck={false}
          autoFocus
          onValueChange={(host) => change({ host })}
        />
        <FieldDescription>{t({ defaultMessage: 'The server name your mail provider gives for sending.' })}</FieldDescription>
        {errors.host ? <FieldError match>{errors.host}</FieldError> : null}
      </Field>
      <Field invalid={errors.port ? true : undefined}>
        <FieldLabel>{t({ defaultMessage: 'Port' })}</FieldLabel>
        <Input inputMode="numeric" value={draft.port} onValueChange={(port) => change({ port })} />
        <FieldDescription>
          {t({ defaultMessage: '465 is encrypted from the start; on 587 and others the server must offer encryption.' })}
        </FieldDescription>
        {errors.port ? <FieldError match>{errors.port}</FieldError> : null}
      </Field>
      <Field>
        <FieldLabel>{t({ defaultMessage: 'User name' })}</FieldLabel>
        <Input value={draft.username} autoComplete="off" spellCheck={false} onValueChange={(username) => change({ username })} />
      </Field>
      <PasswordField
        name="relay-password"
        label={t({ defaultMessage: 'Password' })}
        value={draft.password}
        onValueChange={(password) => change({ password })}
        autoComplete="new-password"
        description={
          saved?.password_set && draft.host.trim().toLowerCase() === saved.host && draft.username.trim() === saved.username
            ? t({ defaultMessage: 'Leave it empty to keep the saved password.' })
            : undefined
        }
        error={errors.password}
      />
      {check ? (
        <p className={check.ok ? 'notice' : 'form-error'} role="status">
          {check.ok ? t({ defaultMessage: 'The server accepted the connection and the sign-in.' }) : t({ defaultMessage: 'It did not work: {error}' }, { error: check.error })}
        </p>
      ) : null}
      {errors.form ? (
        <p className="form-error" role="alert">
          {errors.form}
        </p>
      ) : null}
      <div className="form-actions">
        {saved ? (
          <Button data-variant="destructive" disabled={busy} onClick={remove}>
            {t({ defaultMessage: 'Send directly' })}
          </Button>
        ) : null}
        <Button disabled={busy} pendingAnnouncement={t({ defaultMessage: 'Testing' })} onClick={runTest}>
          {test.isPending ? t({ defaultMessage: 'Testing…' }) : t({ defaultMessage: 'Test connection' })}
        </Button>
        <Button onClick={onDone} disabled={busy}>
          {t({ defaultMessage: 'Cancel' })}
        </Button>
        <Button type="submit" data-variant="solid" disabled={busy}>
          {save.isPending ? t({ defaultMessage: 'Saving…' }) : 'Save'}
        </Button>
      </div>
    </form>
  )
}
