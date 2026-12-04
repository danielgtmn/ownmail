import { Button } from '@ui-sdk/react/button'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { toast } from '@ui-sdk/react/toast'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { holdReload } from '../api/index.ts'
import { useMutation, useQuery } from '../query/index.ts'
import { copyText, ErrorState, LoadingState, Section } from '../ui/index.ts'
import { backupCodesLeft, groupSecret, qrPath } from './format.ts'
import { FormattedMessage, t } from '../i18n/index.ts'
import './twofactor.css'

// Two-factor sign-in of whoever is signed in: an admin in the administration, a person in their mailbox's
// area. After the password, a code from an authenticator app or one of the backup codes.

export type TwoFactorStatus = {
  enabled: boolean
  backup_codes_left: number
}

export type TwoFactorSetup = {
  // The key to type into the app by hand.
  secret: string
  // The link the app reads from the QR code.
  uri: string
  // The QR code, one string per row, "1" for a dark square.
  qr: string[]
}

// How one area talks to its server.
export type TwoFactorApi = {
  queryKey: readonly unknown[]
  status: () => Promise<TwoFactorStatus>
  start: () => Promise<TwoFactorSetup>
  enable: (code: string) => Promise<string[]>
  disable: (code: string) => Promise<void>
  newBackupCodes: (code: string) => Promise<string[]>
  // What went wrong, for people; codeErrorMessage for a code that didn't work.
  errorMessage: (error: unknown) => string
  codeErrorMessage: (error: unknown) => string
}

// What the page shows besides the state from the server: the setup of the app, or backup codes shown once.
type Step = { kind: 'status' } | { kind: 'setup'; setup: TwoFactorSetup } | { kind: 'codes'; codes: string[]; first: boolean }

// The sections of a two-factor page: turn it on (set up the app), turn it off and make new backup codes.
export function TwoFactorSettings({ api }: { api: TwoFactorApi }) {
  const status = useQuery({ queryKey: api.queryKey, queryFn: api.status })
  const [step, setStep] = useState<Step>({ kind: 'status' })
  // Ends the hold on reloading for a newer OwnMail version that keeps backup codes on screen.
  const releaseReload = useRef<(() => void) | null>(null)
  // Backup codes are shown once from the step, never kept with the mutations.
  const turnOn = useMutation({ mutationFn: api.enable, gcTime: 0 })
  const makeNewCodes = useMutation({ mutationFn: api.newBackupCodes, gcTime: 0 })

  useEffect(
    () => () => {
      releaseReload.current?.()
      releaseReload.current = null
    },
    [],
  )

  // Fetches new backup codes and shows them. A newer OwnMail version must not reload the page before they were
  // seen: the hold starts before the request, as the reload is planned as soon as its answer arrives.
  async function showNewCodes(fetchCodes: () => Promise<string[]>, first: boolean) {
    const release = holdReload()
    try {
      const codes = await fetchCodes()
      releaseReload.current?.()
      releaseReload.current = release
      setStep({ kind: 'codes', codes, first })
    } catch (error) {
      release()
      throw error
    }
  }

  function savedCodes() {
    releaseReload.current?.()
    releaseReload.current = null
    setStep({ kind: 'status' })
  }

  if (step.kind === 'codes') return <BackupCodes codes={step.codes} first={step.first} onDone={savedCodes} />
  if (step.kind === 'setup') {
    return (
      <ConfirmForm
        api={api}
        setup={step.setup}
        onEnable={(code) => showNewCodes(() => turnOn.mutateAsync(code), true)}
        onCancel={() => setStep({ kind: 'status' })}
      />
    )
  }
  if (status.status === 'pending') return <LoadingState label={t({ defaultMessage: 'Loading…' })} />
  if (status.status === 'error') {
    return (
      <ErrorState
        title={t({ defaultMessage: "Couldn't load your two-factor sign-in" })}
        message={api.errorMessage(status.error)}
        onRetry={() => status.refetch()}
      />
    )
  }
  if (status.data.enabled) {
    return (
      <EnabledForm
        api={api}
        status={status.data}
        onNewCodes={(code) => showNewCodes(() => makeNewCodes.mutateAsync(code), false)}
      />
    )
  }
  return <StartForm api={api} onStarted={(setup) => setStep({ kind: 'setup', setup })} />
}

function StartForm({ api, onStarted }: { api: TwoFactorApi; onStarted: (setup: TwoFactorSetup) => void }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  // The new key is shown from the step, never kept with the mutation.
  const startSetup = useMutation({ mutationFn: api.start, gcTime: 0 })

  async function start() {
    setBusy(true)
    setError(null)
    try {
      onStarted(await startSetup.mutateAsync())
    } catch (caught) {
      setError(api.errorMessage(caught))
      setBusy(false)
    }
  }

  return (
    <Section title={t({ defaultMessage: 'Off' })} description={t({ defaultMessage: 'You sign in with your e-mail address and password alone.' })}>
      <div className="form twofactor-form">
        <p className="muted">
          {t({ defaultMessage: 'To turn it on you need an authenticator app on your phone, for example Google Authenticator, Microsoft Authenticator, Aegis or a password manager that shows sign-in codes.' })}
        </p>
        {error ? (
          <p className="form-error" role="alert">
            {error}
          </p>
        ) : null}
        <div className="form-actions">
          <Button data-variant="solid" disabled={busy} onClick={() => void start()}>
            {busy ? t({ defaultMessage: 'Preparing…' }) : t({ defaultMessage: 'Set up' })}
          </Button>
        </div>
      </div>
    </Section>
  )
}

type ConfirmFormProps = {
  api: TwoFactorApi
  setup: TwoFactorSetup
  onEnable: (code: string) => Promise<void>
  onCancel: () => void
}

function ConfirmForm({ api, setup, onEnable, onCancel }: ConfirmFormProps) {
  const [code, setCode] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!code.trim()) {
      setError(t({ defaultMessage: 'Enter the 6-digit code your app shows.' }))
      return
    }
    setBusy(true)
    setError(null)
    try {
      await onEnable(code.trim())
      toast.success(t({ defaultMessage: 'Two-factor sign-in is on.' }))
    } catch (caught) {
      setError(api.codeErrorMessage(caught))
      setBusy(false)
    }
  }

  return (
    <Section title={t({ defaultMessage: 'Set up' })}>
      <form className="form twofactor-form" onSubmit={submit} noValidate>
        <ol className="twofactor-steps">
          <li>
            <p>{t({ defaultMessage: 'Scan this code with your authenticator app.' })}</p>
            <QrCode rows={setup.qr} />
          </li>
          <li>
            <p>{t({ defaultMessage: "Can't scan it? Add an account in the app by hand with this key:" })}</p>
            <p className="twofactor-secret">
              <code>{groupSecret(setup.secret)}</code>
              <Button data-variant="ghost" onClick={() => void copyText(setup.secret)}>
                {t({ defaultMessage: 'Copy key' })}
              </Button>
            </p>
          </li>
        </ol>
        <Field name="code" invalid={error ? true : undefined}>
          <FieldLabel>{t({ defaultMessage: 'Code from the app' })}</FieldLabel>
          <Input
            value={code}
            inputMode="numeric"
            autoComplete="one-time-code"
            autoFocus
            onValueChange={(value) => {
              setCode(value)
              setError(null)
            }}
          />
          <FieldDescription>{t({ defaultMessage: "Enter the 6-digit code the app shows for OwnMail, to confirm it's set up." })}</FieldDescription>
          {error ? <FieldError match>{error}</FieldError> : null}
        </Field>
        <div className="form-actions">
          <Button disabled={busy} onClick={onCancel}>
            {t({ defaultMessage: 'Cancel' })}
          </Button>
          <Button type="submit" data-variant="solid" disabled={busy}>
            {busy ? t({ defaultMessage: 'Checking…' }) : t({ defaultMessage: 'Turn on' })}
          </Button>
        </div>
      </form>
    </Section>
  )
}

function QrCode({ rows }: { rows: string[] }) {
  const size = rows.length + 8
  return (
    <svg
      className="twofactor-qr"
      viewBox={`-4 -4 ${size} ${size}`}
      role="img"
      aria-label={t({ defaultMessage: 'Code to scan with your authenticator app' })}
      shapeRendering="crispEdges"
    >
      <rect x={-4} y={-4} width={size} height={size} fill="#fff" />
      <path d={qrPath(rows)} fill="#000" />
    </svg>
  )
}

type EnabledFormProps = {
  api: TwoFactorApi
  status: TwoFactorStatus
  onNewCodes: (code: string) => Promise<void>
}

function EnabledForm({ api, status, onNewCodes }: EnabledFormProps) {
  const [code, setCode] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState<'codes' | 'off' | null>(null)
  const turnOff = useMutation({ mutationFn: api.disable })

  async function run(action: 'codes' | 'off') {
    if (!code.trim()) {
      setError(t({ defaultMessage: 'Enter a code from your app or one of your backup codes.' }))
      return
    }
    setBusy(action)
    setError(null)
    try {
      if (action === 'codes') {
        await onNewCodes(code.trim())
      } else {
        await turnOff.mutateAsync(code.trim())
        toast.success(t({ defaultMessage: 'Two-factor sign-in is off. You sign in with your password alone.' }))
      }
    } catch (caught) {
      setError(api.codeErrorMessage(caught))
      setBusy(null)
    }
  }

  return (
    <Section title={t({ defaultMessage: 'On' })} description={backupCodesLeft(status.backup_codes_left)}>
      {/* Enter picks neither action: the two do very different things with the same code. */}
      <form className="form twofactor-form" noValidate onSubmit={(event) => event.preventDefault()}>
        <Field name="code" invalid={error ? true : undefined}>
          <FieldLabel>{t({ defaultMessage: 'Code from your app or a backup code' })}</FieldLabel>
          <Input
            value={code}
            autoComplete="one-time-code"
            autoCapitalize="none"
            spellCheck={false}
            onValueChange={(value) => {
              setCode(value)
              setError(null)
            }}
          />
          <FieldDescription>{t({ defaultMessage: 'Needed for these changes, so nobody else can make them at a computer you left signed in.' })}</FieldDescription>
          {error ? <FieldError match>{error}</FieldError> : null}
        </Field>
        <div className="form-actions">
          <Button data-variant="destructive" disabled={busy !== null} onClick={() => void run('off')}>
            {busy === 'off' ? t({ defaultMessage: 'Turning off…' }) : t({ defaultMessage: 'Turn off' })}
          </Button>
          <Button data-variant="solid" disabled={busy !== null} onClick={() => void run('codes')}>
            {busy === 'codes' ? t({ defaultMessage: 'Making codes…' }) : t({ defaultMessage: 'New backup codes' })}
          </Button>
        </div>
      </form>
    </Section>
  )
}

function BackupCodes({ codes, first, onDone }: { codes: string[]; first: boolean; onDone: () => void }) {
  return (
    <Section title={t({ defaultMessage: 'Your backup codes' })}>
      <div className="form twofactor-form">
        <p>
          <FormattedMessage
            defaultMessage="<b>Save these backup codes now.</b> They are shown only this once. If you lose your phone, each code signs you in one time instead of a code from the app."
            values={{ b: (chunks) => <strong>{chunks}</strong> }}
          />
          {first ? '' : ' ' + t({ defaultMessage: 'Your old backup codes no longer work.' })}
        </p>
        <ul className="twofactor-codes" aria-label={t({ defaultMessage: 'Backup codes' })}>
          {codes.map((code) => (
            <li key={code}>
              <code>{code}</code>
            </li>
          ))}
        </ul>
        <p className="muted">{t({ defaultMessage: 'Keep them somewhere safe apart from your phone, for example in a password manager or printed out.' })}</p>
        <div className="form-actions">
          <Button onClick={() => void copyText(codes.join('\n'))}>{t({ defaultMessage: 'Copy codes' })}</Button>
          <Button data-variant="solid" onClick={onDone}>
            {t({ defaultMessage: "I've saved them" })}
          </Button>
        </div>
      </div>
    </Section>
  )
}
