import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { DialogClose } from '@ui-sdk/react/dialog'
import { Meter, MeterIndicator, MeterTrack } from '@ui-sdk/react/meter'
import { toast } from '@ui-sdk/react/toast'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { formatDateTime } from '../../shared/format/index.ts'
import { useMutation, useQuery, wentThrough } from '../../shared/query/index.ts'
import { FormDialog, PasswordField, StatusBadge } from '../../shared/ui/index.ts'
import { cancelImport, continueImport, getImport, listImports } from './api.ts'
import { mailKeys } from './queries.ts'
import { isActive, isFinished, jobCounts, jobShare, jobSource, jobState, needsPassword } from './transfer.ts'
import type { MailImport, Mailbox } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

type Target = Pick<Mailbox, 'domain' | 'local_part' | 'address'>

// How often the list is asked again while an import runs.
const POLL_MS = 3000

function ContinueForm({ job, onSubmit }: { job: MailImport; onSubmit: (password: string) => Promise<void> }) {
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!password) {
      setError(t({ defaultMessage: 'Enter the password of the other account.' }))
      return
    }
    setBusy(true)
    try {
      await onSubmit(password)
    } catch (failure) {
      setError(errorMessage(failure))
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      <PasswordField
        name="password"
        label={t({ defaultMessage: 'Password of {account}' }, { account: job.username ?? t({ defaultMessage: 'the other account' }) })}
        value={password}
        autoComplete="current-password"
        autoFocus
        description={t({ defaultMessage: "It isn't saved; that's why it is needed again." })}
        error={error}
        onValueChange={(value) => {
          setPassword(value)
          setError(null)
        }}
      />
      <div className="form-actions">
        <DialogClose disabled={busy}>{t({ defaultMessage: 'Cancel' })}</DialogClose>
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? t({ defaultMessage: 'Continuing…' }) : t({ defaultMessage: 'Continue' })}
        </Button>
      </div>
    </form>
  )
}

function Failures({ target, job }: { target: Target; job: MailImport }) {
  const detail = useQuery({
    queryKey: mailKeys.import(target, job.id),
    queryFn: () => getImport(target.domain, target.local_part, job.id),
  })
  if (detail.status === 'pending') return <p className="muted">{t({ defaultMessage: 'Loading…' })}</p>
  if (detail.status === 'error') return <p className="form-error">{errorMessage(detail.error)}</p>
  const failures = detail.data.failures ?? []
  if (failures.length === 0) return <p className="muted">{t({ defaultMessage: 'No messages were left out.' })}</p>
  return (
    <ul className="import-failures">
      {failures.map((failure, index) => (
        <li key={index}>
          <span>{failure.subject || t({ defaultMessage: '(no subject)' })}</span>
          <span className="muted">
            {failure.folder}
            {failure.date ? ` · ${formatDateTime(failure.date)}` : ''} · {failure.reason}
          </span>
        </li>
      ))}
    </ul>
  )
}

function ImportRow({
  target,
  job,
  onCancel,
  onContinue,
  onChoose,
}: {
  target: Target
  job: MailImport
  onCancel: (job: MailImport) => Promise<void>
  onContinue: (job: MailImport) => void
  onChoose: (job: MailImport) => void
}) {
  const [showFailures, setShowFailures] = useState(false)
  const state = jobState(job)
  const share = jobShare(job)
  return (
    <li className="import-job">
      <div className="import-job-head">
        <span className="import-job-source">{t({ defaultMessage: 'From {source}' }, { source: jobSource(job) })}</span>
        <StatusBadge tone={state.tone}>{state.label}</StatusBadge>
      </div>
      {share !== null && !isFinished(job) ? (
        <Meter value={share} aria-label={t({ defaultMessage: 'Progress of the import from {value}' }, { value: jobSource(job) })}>
          <MeterTrack>
            <MeterIndicator />
          </MeterTrack>
        </Meter>
      ) : null}
      <p className="muted import-job-counts">
        {job.state === 'uploading' ? state.sentence : jobCounts(job)}
        {' · '}
        {job.finished
          ? t({ defaultMessage: 'ended {when}' }, { when: formatDateTime(job.finished) })
          : t({ defaultMessage: 'started {when}' }, { when: formatDateTime(job.started || job.created) })}
      </p>
      {job.error ? <p className="notice import-job-error">{job.error}</p> : null}
      {!job.error && (job.state === 'paused' || job.state === 'interrupted' || job.state === 'waiting') ? (
        <p className="muted import-job-error">{state.sentence}</p>
      ) : null}
      <div className="record-actions">
        {needsPassword(job) ? <Button onClick={() => onContinue(job)}>{t({ defaultMessage: 'Continue' })}</Button> : null}
        {job.state === 'ready' ? <Button onClick={() => onChoose(job)}>{t({ defaultMessage: 'Choose folders and start' })}</Button> : null}
        {job.failed > 0 ? (
          <Button onClick={() => setShowFailures((open) => !open)} aria-expanded={showFailures}>
            {showFailures ? t({ defaultMessage: 'Hide messages not copied' }) : t({ defaultMessage: 'Show messages not copied' })}
          </Button>
        ) : null}
        <Button
          data-variant={isFinished(job) ? undefined : 'destructive'}
          pendingAnnouncement={isFinished(job) ? t({ defaultMessage: 'Removing' }) : t({ defaultMessage: 'Cancelling' })}
          onClick={() => onCancel(job)}
        >
          {isFinished(job) ? t({ defaultMessage: 'Remove from list' }) : t({ defaultMessage: 'Cancel import' })}
        </Button>
      </div>
      {showFailures ? <Failures target={target} job={job} /> : null}
    </li>
  )
}

// MailboxImports lists a mailbox's imports and asks again while one runs.
export function MailboxImports({
  target,
  onChoose,
  onSettled,
}: {
  target: Target
  onChoose: (job: MailImport) => void
  // Called when the last running import ended (the mailbox holds more now).
  onSettled: () => void
}) {
  const imports = useQuery({
    queryKey: mailKeys.imports(target),
    queryFn: () => listImports(target.domain, target.local_part),
    refetchInterval: (query) => ((query.state.data ?? []).some(isActive) ? POLL_MS : false),
  })
  const [continuing, setContinuing] = useState<MailImport | null>(null)
  const stopImport = useMutation({
    mutationFn: (id: string) => cancelImport(target.domain, target.local_part, id),
    meta: { errorToast: true },
  })
  // The password is sent once and not kept.
  const resumeImport = useMutation({
    mutationFn: ({ id, password }: { id: string; password: string }) =>
      continueImport(target.domain, target.local_part, id, password),
    gcTime: 0,
  })
  const list = imports.status === 'success' ? imports.data : []
  const active = list.some(isActive)

  const [wasActive, setWasActive] = useState(active)
  if (active !== wasActive) {
    setWasActive(active)
    if (!active) onSettled()
  }

  async function cancel(job: MailImport) {
    if (!isFinished(job)) {
      const yes = await confirm({
        title: t({ defaultMessage: 'Cancel this import?' }),
        description: t({ defaultMessage: 'Copying stops. Mail copied until now stays in the mailbox.' }),
        confirmLabel: t({ defaultMessage: 'Cancel import' }),
        cancelLabel: t({ defaultMessage: 'Keep going' }),
      })
      if (!yes) return
    }
    if ((await wentThrough(stopImport.mutateAsync(job.id))) && !isFinished(job)) toast.success(t({ defaultMessage: 'The import was cancelled.' }))
  }

  async function resume(password: string) {
    if (!continuing) return
    await resumeImport.mutateAsync({ id: continuing.id, password })
    toast.success(t({ defaultMessage: 'The import goes on where it stopped.' }))
    setContinuing(null)
  }

  if (list.length === 0) return null
  return (
    <div className="import-jobs">
      <h4>{t({ defaultMessage: 'Imports' })}</h4>
      <ul aria-label={t({ defaultMessage: 'Imports into {address}' }, { address: target.address })}>
        {list.map((job) => (
          <ImportRow key={job.id} target={target} job={job} onCancel={cancel} onContinue={setContinuing} onChoose={onChoose} />
        ))}
      </ul>
      <FormDialog
        open={continuing !== null}
        onOpenChange={(open) => {
          if (!open) setContinuing(null)
        }}
        title={t({ defaultMessage: 'Continue the import' })}
        description={
          continuing ? t({ defaultMessage: 'Copying from {value} goes on where it stopped. Mail that arrived meanwhile is copied too.' }, { value: jobSource(continuing) }) : ''
        }
      >
        {continuing ? <ContinueForm job={continuing} onSubmit={resume} /> : <span />}
      </FormDialog>
    </div>
  )
}
