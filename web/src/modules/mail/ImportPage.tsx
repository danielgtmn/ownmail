import { Button } from '@ui-sdk/react/button'
import { Checkbox, CheckboxIndicator } from '@ui-sdk/react/checkbox'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import {
  FileInput,
  FileInputDropzone,
  FileInputItem,
  FileInputList,
  FileInputTrigger,
  formatFileSize,
} from '@ui-sdk/react/file-input'
import { Input } from '@ui-sdk/react/input'
import { Progress, ProgressLabel, ProgressTrack, ProgressIndicator, ProgressValue } from '@ui-sdk/react/progress'
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/react/radio'
import { Switch, SwitchThumb } from '@ui-sdk/react/switch'
import { toast } from '@ui-sdk/react/toast'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { useMutation, useQuery } from '../../shared/query/index.ts'
import { LoadingState, PasswordField, UploadIcon } from '../../shared/ui/index.ts'
import { cancelImport, checkImport, createUpload, getImport, startFileImport, startImport, uploadPart } from './api.ts'
import { goBack, mailboxHref } from './links.ts'
import { MailboxFormPage } from './MailboxFormPage.tsx'
import { mailKeys } from './queries.ts'
import { formatBytes } from './rules.ts'
import {
  canImport,
  choicesFor,
  fileProblem,
  folderNote,
  hasErrors,
  initialSelection,
  kindSelected,
  normaliseHost,
  providerHint,
  quotaText,
  SECURE_PORT,
  selectionTotals,
  suggestServer,
  UPGRADE_PORT,
  uploadInParts,
  validateSource,
  withKind,
  type SourceErrors,
} from './transfer.ts'
import type { ImportCheck, ImportChoices, ImportSource, MailImport, Mailbox } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

type Target = Pick<Mailbox, 'domain' | 'local_part' | 'address'>
type Way = 'account' | 'file'

// ---- choosing folders (both ways end here) ----

function FolderChoice({
  check,
  busy,
  error,
  startLabel,
  onBack,
  onCancel,
  onStart,
}: {
  check: ImportCheck
  busy: boolean
  error: string | null
  startLabel: string
  onBack: (() => void) | null
  onCancel: () => void
  onStart: (folders: string[]) => void
}) {
  const [selected, setSelected] = useState(() => initialSelection(check))
  const totals = selectionTotals(check, selected)
  const has = (note: string) => check.folders.some((f) => f.note === note && canImport(f))
  const toggle = (name: string, on: boolean) =>
    setSelected((current) =>
      on ? check.folders.filter((f) => current.includes(f.remote) || f.remote === name).map((f) => f.remote) : current.filter((n) => n !== name),
    )

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (selected.length > 0) onStart(selected)
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      {check.folders.length === 0 ? (
        <p className="notice">{t({ defaultMessage: 'No mail was found to copy.' })}</p>
      ) : (
        <fieldset className="import-folders">
          <legend>{t({ defaultMessage: 'Folders to copy' })}</legend>
          <ul>
            {check.folders.map((folder) => (
              <li key={folder.remote}>
                <label data-slot="label">
                  <Checkbox
                    checked={selected.includes(folder.remote)}
                    disabled={!canImport(folder) || busy}
                    onCheckedChange={(next) => toggle(folder.remote, next === true)}
                  >
                    <CheckboxIndicator />
                  </Checkbox>
                  <span className="import-folder-name">{folder.remote}</span>
                  <span className="muted import-folder-size">
                    {t(
                      {
                        defaultMessage: '{count, plural, one {# message} other {# messages}}',
                      },
                      { count: folder.messages },
                    )}{' '}
                    · {formatBytes(folder.bytes)}
                  </span>
                </label>
                {folderNote(folder) ? <p className="muted import-folder-note">{folderNote(folder)}</p> : null}
              </li>
            ))}
          </ul>
        </fieldset>
      )}
      {has('junk') ? (
        <Field className="import-switch">
          <Switch
            checked={kindSelected(selected, check, 'junk')}
            disabled={busy}
            onCheckedChange={(next) => setSelected((current) => withKind(current, check, 'junk', next === true))}
          >
            <SwitchThumb />
          </Switch>
          <div className="choice-text">
            <FieldLabel>{t({ defaultMessage: 'Include junk mail' })}</FieldLabel>
            <FieldDescription>{t({ defaultMessage: 'Mail the other account sorted out as spam.' })}</FieldDescription>
          </div>
        </Field>
      ) : null}
      {has('trash') ? (
        <Field className="import-switch">
          <Switch
            checked={kindSelected(selected, check, 'trash')}
            disabled={busy}
            onCheckedChange={(next) => setSelected((current) => withKind(current, check, 'trash', next === true))}
          >
            <SwitchThumb />
          </Switch>
          <div className="choice-text">
            <FieldLabel>{t({ defaultMessage: 'Include deleted mail' })}</FieldLabel>
            <FieldDescription>{t({ defaultMessage: "Mail in the other account's trash." })}</FieldDescription>
          </div>
        </Field>
      ) : null}
      <p className="import-total">
        <strong>
          {t(
            {
              defaultMessage: '{count, plural, one {# message} other {# messages}}',
            },
            { count: totals.messages },
          )}
        </strong>{' '}
        · {quotaText(check, totals.bytes)}
      </p>
      {check.skipped_entries ? (
        <p className="muted import-note">
          {t(
            { defaultMessage: '{count, plural, one {# item in the file isn’t mail and is left out.} other {# items in the file aren’t mail and are left out.}}' },
            { count: check.skipped_entries },
          )}
        </p>
      ) : null}
      <p className="muted import-note">{t({ defaultMessage: 'Messages that are in the mailbox already are skipped, so you can run the same import again later.' })}</p>
      {error ? (
        <p className="form-error" role="alert">
          {error}
        </p>
      ) : null}
      <div className="form-actions">
        {onBack ? (
          <Button disabled={busy} onClick={onBack}>
            {t({ defaultMessage: 'Back' })}
          </Button>
        ) : (
          <Button disabled={busy} onClick={onCancel}>
            {t({ defaultMessage: 'Cancel' })}
          </Button>
        )}
        <Button type="submit" data-variant="solid" disabled={busy || selected.length === 0}>
          {busy ? t({ defaultMessage: 'Starting…' }) : startLabel}
        </Button>
      </div>
    </form>
  )
}

// ---- another mail account ----

function AccountForm({
  target,
  onStarted,
  onCancel,
}: {
  target: Target
  onStarted: (job: MailImport) => void
  onCancel: () => void
}) {
  const [host, setHost] = useState('')
  const [port, setPort] = useState(SECURE_PORT)
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [errors, setErrors] = useState<SourceErrors & { form?: string }>({})
  const [busy, setBusy] = useState(false)
  const [check, setCheck] = useState<ImportCheck | null>(null)
  // Both send the password of the other account: not kept after the answer.
  const checkAccount = useMutation({
    mutationFn: (source: ImportSource) => checkImport(target.domain, target.local_part, source),
    gcTime: 0,
  })
  const startCopying = useMutation({
    mutationFn: ({ source, choices }: { source: ImportSource; choices: ImportChoices }) =>
      startImport(target.domain, target.local_part, source, choices),
    gcTime: 0,
  })
  const hint = providerHint(username, host)
  const source = () => ({ host: normaliseHost(host), port, username: username.trim(), password })

  async function runCheck(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const found = validateSource({ host, port, username, password })
    setErrors(found)
    if (hasErrors(found)) return
    setBusy(true)
    try {
      setCheck(await checkAccount.mutateAsync(source()))
    } catch (failure) {
      setErrors({ form: errorMessage(failure) })
    } finally {
      setBusy(false)
    }
  }

  async function start(folders: string[]) {
    setBusy(true)
    setErrors({})
    try {
      onStarted(await startCopying.mutateAsync({ source: source(), choices: choicesFor(folders) }))
    } catch (failure) {
      setErrors({ form: errorMessage(failure) })
      setBusy(false)
    }
  }

  if (check) {
    return (
      <FolderChoice
        check={check}
        busy={busy}
        error={errors.form ?? null}
        startLabel={t({ defaultMessage: 'Start copying' })}
        onBack={() => {
          setCheck(null)
          setErrors({})
        }}
        onCancel={onCancel}
        onStart={start}
      />
    )
  }

  const clear = (key: keyof SourceErrors) => setErrors((current) => ({ ...current, [key]: undefined, form: undefined }))

  return (
    <form className="form" onSubmit={runCheck} noValidate>
      <Field name="username" invalid={errors.username ? true : undefined}>
        <FieldLabel>{t({ defaultMessage: 'User name' })}</FieldLabel>
        <Input
          value={username}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          placeholder={t({ defaultMessage: 'you@example.org' })}
          onValueChange={(value) => {
            setUsername(value)
            clear('username')
          }}
          onBlur={() => {
            if (!host.trim()) setHost(suggestServer(username))
          }}
        />
        <FieldDescription>{t({ defaultMessage: 'Usually the full e-mail address of the other account.' })}</FieldDescription>
        {errors.username ? <FieldError match>{errors.username}</FieldError> : null}
      </Field>
      <PasswordField
        name="password"
        label={t({ defaultMessage: 'Password' })}
        value={password}
        autoComplete="current-password"
        description={t({ defaultMessage: "Used only while mail is copied; it isn't saved." })}
        error={errors.password}
        onValueChange={(value) => {
          setPassword(value)
          clear('password')
        }}
      />
      {hint ? <p className="notice">{hint}</p> : null}
      <Field name="host" invalid={errors.host ? true : undefined}>
        <FieldLabel>{t({ defaultMessage: 'Server' })}</FieldLabel>
        <Input
          value={host}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          placeholder={t({ defaultMessage: 'imap.example.org' })}
          onValueChange={(value) => {
            setHost(value)
            clear('host')
          }}
        />
        <FieldDescription>{t({ defaultMessage: 'The incoming mail server your provider names for mail programs.' })}</FieldDescription>
        {errors.host ? <FieldError match>{errors.host}</FieldError> : null}
      </Field>
      <Field>
        <FieldLabel>{t({ defaultMessage: 'Connection' })}</FieldLabel>
        <RadioGroup value={String(port)} onValueChange={(value) => value && setPort(Number(value))}>
          <Field>
            <Radio value={String(SECURE_PORT)}>
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>{t({ defaultMessage: 'Encrypted from the start (port 993)' })}</FieldLabel>
              <FieldDescription>{t({ defaultMessage: 'What almost every provider offers.' })}</FieldDescription>
            </div>
          </Field>
          <Field>
            <Radio value={String(UPGRADE_PORT)}>
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>{t({ defaultMessage: 'Encrypted after connecting (port 143)' })}</FieldLabel>
              <FieldDescription>{t({ defaultMessage: 'Only if the provider says so. Signing in still happens encrypted.' })}</FieldDescription>
            </div>
          </Field>
        </RadioGroup>
      </Field>
      {errors.form ? (
        <p className="form-error" role="alert">
          {errors.form}
        </p>
      ) : null}
      <div className="form-actions">
        <Button disabled={busy} onClick={onCancel}>
          {t({ defaultMessage: 'Cancel' })}
        </Button>
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? t({ defaultMessage: 'Signing in…' }) : t({ defaultMessage: 'Check the account' })}
        </Button>
      </div>
    </form>
  )
}

// ---- a file ----

const wait = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms))

// waitUntilRead polls a job until its file was read.
async function waitUntilRead(target: Target, id: string, signal: AbortSignal): Promise<MailImport> {
  for (;;) {
    const job = await getImport(target.domain, target.local_part, id)
    if (job.state !== 'uploading' && job.state !== 'checking') return job
    if (signal.aborted) throw new DOMException('Stopped.', 'AbortError')
    await wait(1500)
  }
}

function FileForm({
  target,
  ready,
  onStarted,
  onBusyChange,
  onCancel,
}: {
  target: Target
  ready: MailImport | null
  onStarted: (job: MailImport) => void
  onBusyChange: (busy: boolean) => void
  onCancel: () => void
}) {
  const [files, setFiles] = useState<File[]>([])
  const [problem, setProblem] = useState<string | null>(null)
  const [phase, setPhase] = useState<'pick' | 'upload' | 'read' | 'choose'>(ready ? 'choose' : 'pick')
  const [sent, setSent] = useState(0)
  const [job, setJob] = useState<MailImport | null>(ready)
  const [busy, setBusy] = useState(false)
  const abort = useRef<AbortController | null>(null)
  const jobRef = useRef<MailImport | null>(ready)
  // Creates the upload and sends the file in parts; onCreated hears of the upload before the first part.
  const sendFile = useMutation({
    mutationFn: async ({
      file,
      signal,
      onCreated,
    }: {
      file: File
      signal: AbortSignal
      onCreated: (created: MailImport) => void
    }) => {
      const created = await createUpload(target.domain, target.local_part, file.name, file.size)
      onCreated(created)
      await uploadInParts({
        size: file.size,
        start: created.received ?? 0,
        signal,
        sendPart: (offset, end, onBytes) =>
          uploadPart(target.domain, target.local_part, created.id, offset, file.slice(offset, end), onBytes, signal),
        received: async () => (await getImport(target.domain, target.local_part, created.id)).received ?? 0,
        onProgress: setSent,
      })
      return created
    },
    // The variables hold the file: not kept once it is sent.
    gcTime: 0,
  })
  const startFile = useMutation({
    mutationFn: ({ id, choices }: { id: string; choices: ImportChoices }) =>
      startFileImport(target.domain, target.local_part, id, choices),
  })

  // Leaving the page during the upload stops it and drops the half file.
  useEffect(() => {
    return () => {
      const running = abort.current
      const current = jobRef.current
      if (running && !running.signal.aborted) {
        running.abort()
        if (current && current.state === 'uploading') void cancelImport(target.domain, target.local_part, current.id).catch(() => {})
      }
    }
  }, [target.domain, target.local_part])

  const file = files[0]

  async function upload() {
    if (!file) return
    const why = fileProblem(file)
    if (why) {
      setProblem(why)
      return
    }
    setProblem(null)
    const controller = new AbortController()
    abort.current = controller
    onBusyChange(true)
    setPhase('upload')
    try {
      const created = await sendFile.mutateAsync({
        file,
        signal: controller.signal,
        onCreated: (next) => {
          jobRef.current = next
        },
      })
      setPhase('read')
      const read = await waitUntilRead(target, created.id, controller.signal)
      jobRef.current = read
      if (read.state !== 'ready' || !read.check) {
        throw new Error(read.error || t({ defaultMessage: 'The file could not be read.' }))
      }
      setJob(read)
      setPhase('choose')
    } catch (failure) {
      if (controller.signal.aborted) return
      setProblem(failure instanceof Error && !('status' in failure) ? failure.message : errorMessage(failure))
      setPhase('pick')
    } finally {
      abort.current = null
      onBusyChange(false)
    }
  }

  async function start(folders: string[]) {
    if (!job) return
    setBusy(true)
    setProblem(null)
    try {
      onStarted(await startFile.mutateAsync({ id: job.id, choices: choicesFor(folders) }))
    } catch (failure) {
      setProblem(errorMessage(failure))
      setBusy(false)
    }
  }

  if (phase === 'choose' && job?.check) {
    return (
      <FolderChoice
        check={job.check}
        busy={busy}
        error={problem}
        startLabel={t({ defaultMessage: 'Start copying' })}
        onBack={null}
        onCancel={onCancel}
        onStart={start}
      />
    )
  }

  if (phase === 'upload' || phase === 'read') {
    const size = file?.size ?? 1
    const share = phase === 'read' ? 100 : Math.floor((sent / size) * 100)
    return (
      <div className="form">
        <Progress value={share}>
          <ProgressLabel>{phase === 'read' ? t({ defaultMessage: 'Reading the file…' }) : `Uploading ${file?.name ?? ''}`}</ProgressLabel>
          <ProgressValue />
          <ProgressTrack>
            <ProgressIndicator />
          </ProgressTrack>
        </Progress>
        <p className="muted">
          {phase === 'read'
            ? t({ defaultMessage: 'Looking at what the file holds. Nothing is copied yet.' })
            : t({ defaultMessage: '{value} of {value2}. If the connection breaks, the upload goes on where it stopped. Stay on this page until it is done.' }, { value: formatFileSize(sent), value2: formatFileSize(size) })}
        </p>
        <div className="form-actions">
          <Button onClick={onCancel}>{t({ defaultMessage: 'Stop' })}</Button>
        </div>
      </div>
    )
  }

  return (
    <div className="form">
      <FileInput
        value={files}
        onValueChange={(next) => {
          setFiles(next)
          setProblem(next[0] ? fileProblem(next[0]) : null)
        }}
      >
        <FileInputDropzone>
          <UploadIcon />
          <p>{t({ defaultMessage: 'Drop the file here' })}</p>
          <p className="muted">{t({ defaultMessage: '.mbox, .eml or .zip, up to 20 GB' })}</p>
          <FileInputTrigger>{file ? t({ defaultMessage: 'Choose a different file' }) : t({ defaultMessage: 'Choose a file' })}</FileInputTrigger>
        </FileInputDropzone>
        <FileInputList aria-label={t({ defaultMessage: 'Selected file' })}>
          <FileInputItem>
            {({ file: item }) => (
              <>
                <span>{item.name}</span>
                <span>{formatFileSize(item.size)}</span>
              </>
            )}
          </FileInputItem>
        </FileInputList>
      </FileInput>
      <ul className="muted import-hints">
        <li>{t({ defaultMessage: 'Google: export your mail with Google Takeout and choose the .zip format.' })}</li>
        <li>{t({ defaultMessage: "Thunderbird: export a folder as .mbox, or put the profile's mail folders into a .zip." })}</li>
        <li>{t({ defaultMessage: 'Apple Mail: Mailbox › Export Mailbox, then put the folder into a .zip.' })}</li>
        <li>{t({ defaultMessage: 'A file from “Download all mail” here brings back every folder as it was.' })}</li>
      </ul>
      {problem ? (
        <p className="form-error" role="alert">
          {problem}
        </p>
      ) : null}
      <div className="form-actions">
        <Button onClick={onCancel}>{t({ defaultMessage: 'Cancel' })}</Button>
        <Button data-variant="solid" disabled={!file || fileProblem(file) !== null} onClick={upload}>
          {t({ defaultMessage: 'Upload and check' })}
        </Button>
      </div>
    </div>
  )
}

// ---- the page ----

function ImportForms({ target, ready, onDone }: { target: Target; ready: MailImport | null; onDone: () => void }) {
  const [way, setWay] = useState<Way>('account')
  const [uploading, setUploading] = useState(false)

  function started() {
    toast.success(t({ defaultMessage: 'Copying mail into {address} started. You can leave this page; it goes on.' }, { address: target.address }))
    onDone()
  }

  if (ready) return <FileForm target={target} ready={ready} onStarted={started} onBusyChange={setUploading} onCancel={onDone} />
  return (
    <div className="import-dialog">
      {!uploading ? (
        <RadioGroup className="import-ways" value={way} onValueChange={(value) => value && setWay(value as Way)}>
          <Field>
            <Radio value="account">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>{t({ defaultMessage: 'From another mail account' })}</FieldLabel>
              <FieldDescription>{t({ defaultMessage: 'Signs in to your old provider and copies the folders you choose.' })}</FieldDescription>
            </div>
          </Field>
          <Field>
            <Radio value="file">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>{t({ defaultMessage: 'From a file' })}</FieldLabel>
              <FieldDescription>{t({ defaultMessage: 'Mail you exported from a mail program or provider.' })}</FieldDescription>
            </div>
          </Field>
        </RadioGroup>
      ) : null}
      {way === 'account' ? (
        <AccountForm target={target} onStarted={started} onCancel={onDone} />
      ) : (
        <FileForm target={target} ready={null} onStarted={started} onBusyChange={setUploading} onCancel={onDone} />
      )}
    </div>
  )
}

// A file that was uploaded and read already (?upload=<id>): straight to choosing its folders.
function ReadyImport({ target, id, onDone }: { target: Target; id: string; onDone: () => void }) {
  const job = useQuery({
    queryKey: mailKeys.import(target, id),
    queryFn: () => getImport(target.domain, target.local_part, id),
  })
  if (job.status === 'pending') return <LoadingState label={t({ defaultMessage: 'Loading the file…' })} />
  if (job.status === 'success' && job.data.state === 'ready' && job.data.check) {
    return <ImportForms target={target} ready={job.data} onDone={onDone} />
  }
  return (
    <>
      <p className="notice">
        {job.status === 'error' ? errorMessage(job.error) : t({ defaultMessage: 'This file has no folders to choose any more.' })} Start a new
        import instead.
      </p>
      <ImportForms target={target} ready={null} onDone={onDone} />
    </>
  )
}

// #/domains/<domain>/mailboxes/<local part>/import[?upload=<id>]: copying mail from another account or a file.
export function ImportPage({ domain, localPart, upload }: { domain: string; localPart: string; upload: string | null }) {
  return (
    <MailboxFormPage
      domain={domain}
      localPart={localPart}
      title={() => t({ defaultMessage: 'Import mail' })}
      description={(mailbox) =>
        t({ defaultMessage: 'Copies mail from another account or a file into {address}. Mail that is there already stays.' }, { address: mailbox.address })
      }
    >
      {({ mailbox }) => {
        const done = () => goBack(mailboxHref(mailbox))
        return upload ? (
          <ReadyImport target={mailbox} id={upload} onDone={done} />
        ) : (
          <ImportForms target={mailbox} ready={null} onDone={done} />
        )
      }}
    </MailboxFormPage>
  )
}
