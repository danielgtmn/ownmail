import { Button } from '@ui-sdk/react/button'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { toast } from '@ui-sdk/react/toast'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { errorMessage, holdReload } from '../../shared/api/index.ts'
import { AREA } from '../../shared/areas/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useMutation, useQuery } from '../../shared/query/index.ts'
import {
  codeErrorMessage,
  disableTwoFactor,
  enableTwoFactor,
  newBackupCodes,
  startTwoFactor,
  twoFactorKey,
  twoFactorStatus,
  type TwoFactorSetup,
  type TwoFactorStatus,
  useSession,
} from '../../shared/session/index.ts'
import { ArrowLeftIcon, copyText, ErrorState, LoadingState, PageHeader, Section } from '../../shared/ui/index.ts'
import { ADMINS_HREF, backupCodesLeft, groupSecret, qrPath } from './twoFactor.ts'

// What the page shows besides the state from the server: the setup of the app, or backup codes shown once.
type Step = { kind: 'status' } | { kind: 'setup'; setup: TwoFactorSetup } | { kind: 'codes'; codes: string[]; first: boolean }

const TITLE = 'Two-factor sign-in'

// #/admins/two-factor: the signed-in admin turns two-factor sign-in on or off and makes new backup codes.
export function TwoFactorPage() {
  // An administrator of some domains has no list of administrators to go back to.
  const { admin } = useSession()
  usePageTitle(TITLE)
  const status = useQuery({ queryKey: twoFactorKey, queryFn: twoFactorStatus })
  const [step, setStep] = useState<Step>({ kind: 'status' })
  // Ends the hold on reloading for a newer OwnMail version that keeps backup codes on screen.
  const releaseReload = useRef<(() => void) | null>(null)
  // Backup codes are shown once from the step, never kept with the mutations.
  const turnOn = useMutation({ mutationFn: enableTwoFactor, gcTime: 0 })
  const makeNewCodes = useMutation({ mutationFn: newBackupCodes, gcTime: 0 })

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

  let body
  if (step.kind === 'codes') {
    body = <BackupCodes codes={step.codes} first={step.first} onDone={savedCodes} />
  } else if (step.kind === 'setup') {
    body = (
      <ConfirmForm
        setup={step.setup}
        onEnable={(code) => showNewCodes(() => turnOn.mutateAsync(code), true)}
        onCancel={() => setStep({ kind: 'status' })}
      />
    )
  } else if (status.status === 'pending') {
    body = <LoadingState label="Loading…" />
  } else if (status.status === 'error') {
    body = <ErrorState title="Couldn't load your two-factor sign-in" message={errorMessage(status.error)} onRetry={() => status.refetch()} />
  } else if (status.data.enabled) {
    body = <EnabledForm status={status.data} onNewCodes={(code) => showNewCodes(() => makeNewCodes.mutateAsync(code), false)} />
  } else {
    body = <StartForm onStarted={(setup) => setStep({ kind: 'setup', setup })} />
  }

  return (
    <>
      <PageHeader
        back={
          admin.all_domains ? (
            <a className="inline-link" href={ADMINS_HREF}>
              <ArrowLeftIcon />
              {AREA.admins}
            </a>
          ) : undefined
        }
        title={TITLE}
        description="After your password, OwnMail also asks for a code from an app on your phone. Someone who learns your password still can't sign in."
      />
      {body}
    </>
  )
}

function StartForm({ onStarted }: { onStarted: (setup: TwoFactorSetup) => void }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  // The new key is shown from the step, never kept with the mutation.
  const startSetup = useMutation({ mutationFn: startTwoFactor, gcTime: 0 })

  async function start() {
    setBusy(true)
    setError(null)
    try {
      onStarted(await startSetup.mutateAsync())
    } catch (caught) {
      setError(errorMessage(caught))
      setBusy(false)
    }
  }

  return (
    <Section title="Off" description="You sign in with your e-mail address and password alone.">
      <div className="form twofactor-form">
        <p className="muted">
          To turn it on you need an authenticator app on your phone, for example Google Authenticator, Microsoft
          Authenticator, Aegis or a password manager that shows sign-in codes.
        </p>
        {error ? (
          <p className="form-error" role="alert">
            {error}
          </p>
        ) : null}
        <div className="form-actions">
          <Button data-variant="solid" disabled={busy} onClick={() => void start()}>
            {busy ? 'Preparing…' : 'Set up'}
          </Button>
        </div>
      </div>
    </Section>
  )
}

type ConfirmFormProps = {
  setup: TwoFactorSetup
  onEnable: (code: string) => Promise<void>
  onCancel: () => void
}

function ConfirmForm({ setup, onEnable, onCancel }: ConfirmFormProps) {
  const [code, setCode] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!code.trim()) {
      setError('Enter the 6-digit code your app shows.')
      return
    }
    setBusy(true)
    setError(null)
    try {
      await onEnable(code.trim())
      toast.success('Two-factor sign-in is on.')
    } catch (caught) {
      setError(codeErrorMessage(caught))
      setBusy(false)
    }
  }

  return (
    <Section title="Set up">
      <form className="form twofactor-form" onSubmit={submit} noValidate>
        <ol className="twofactor-steps">
          <li>
            <p>Scan this code with your authenticator app.</p>
            <QrCode rows={setup.qr} />
          </li>
          <li>
            <p>Can't scan it? Add an account in the app by hand with this key:</p>
            <p className="twofactor-secret">
              <code>{groupSecret(setup.secret)}</code>
              <Button data-variant="ghost" onClick={() => void copyText(setup.secret)}>
                Copy key
              </Button>
            </p>
          </li>
        </ol>
        <Field name="code" invalid={error ? true : undefined}>
          <FieldLabel>Code from the app</FieldLabel>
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
          <FieldDescription>Enter the 6-digit code the app shows for OwnMail, to confirm it's set up.</FieldDescription>
          {error ? <FieldError match>{error}</FieldError> : null}
        </Field>
        <div className="form-actions">
          <Button disabled={busy} onClick={onCancel}>
            Cancel
          </Button>
          <Button type="submit" data-variant="solid" disabled={busy}>
            {busy ? 'Checking…' : 'Turn on'}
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
      aria-label="Code to scan with your authenticator app"
      shapeRendering="crispEdges"
    >
      <rect x={-4} y={-4} width={size} height={size} fill="#fff" />
      <path d={qrPath(rows)} fill="#000" />
    </svg>
  )
}

function EnabledForm({ status, onNewCodes }: { status: TwoFactorStatus; onNewCodes: (code: string) => Promise<void> }) {
  const [code, setCode] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState<'codes' | 'off' | null>(null)
  const turnOff = useMutation({ mutationFn: disableTwoFactor })

  async function run(action: 'codes' | 'off') {
    if (!code.trim()) {
      setError('Enter a code from your app or one of your backup codes.')
      return
    }
    setBusy(action)
    setError(null)
    try {
      if (action === 'codes') {
        await onNewCodes(code.trim())
      } else {
        await turnOff.mutateAsync(code.trim())
        toast.success('Two-factor sign-in is off. You sign in with your password alone.')
      }
    } catch (caught) {
      setError(codeErrorMessage(caught))
      setBusy(null)
    }
  }

  return (
    <Section title="On" description={backupCodesLeft(status.backup_codes_left)}>
      {/* Enter picks neither action: the two do very different things with the same code. */}
      <form className="form twofactor-form" noValidate onSubmit={(event) => event.preventDefault()}>
        <Field name="code" invalid={error ? true : undefined}>
          <FieldLabel>Code from your app or a backup code</FieldLabel>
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
          <FieldDescription>Needed for these changes, so nobody else can make them at a computer you left signed in.</FieldDescription>
          {error ? <FieldError match>{error}</FieldError> : null}
        </Field>
        <div className="form-actions">
          <Button data-variant="destructive" disabled={busy !== null} onClick={() => void run('off')}>
            {busy === 'off' ? 'Turning off…' : 'Turn off'}
          </Button>
          <Button data-variant="solid" disabled={busy !== null} onClick={() => void run('codes')}>
            {busy === 'codes' ? 'Making codes…' : 'New backup codes'}
          </Button>
        </div>
      </form>
    </Section>
  )
}

function BackupCodes({ codes, first, onDone }: { codes: string[]; first: boolean; onDone: () => void }) {
  return (
    <Section title="Your backup codes">
      <div className="form twofactor-form">
        <p>
          <strong>Save these backup codes now.</strong> They are shown only this once. If you lose your phone, each code
          signs you in one time instead of a code from the app.
          {first ? '' : ' Your old backup codes no longer work.'}
        </p>
        <ul className="twofactor-codes" aria-label="Backup codes">
          {codes.map((code) => (
            <li key={code}>
              <code>{code}</code>
            </li>
          ))}
        </ul>
        <p className="muted">Keep them somewhere safe apart from your phone, for example in a password manager or printed out.</p>
        <div className="form-actions">
          <Button onClick={() => void copyText(codes.join('\n'))}>Copy codes</Button>
          <Button data-variant="solid" onClick={onDone}>
            I've saved them
          </Button>
        </div>
      </div>
    </Section>
  )
}
