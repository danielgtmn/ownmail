import { Button } from '@ui-sdk/react/button'
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from '@ui-sdk/react/collapsible'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/react/radio'
import { Switch, SwitchThumb } from '@ui-sdk/react/switch'
import { Textarea } from '@ui-sdk/react/textarea'
import { useState, type FormEvent, type ReactNode } from 'react'
import { ApiError, errorMessage } from '../../shared/api/index.ts'
import { useMutation } from '../../shared/query/index.ts'
import { CopyIcon, PasswordField, Section, StatusBadge, copyText } from '../../shared/ui/index.ts'
import {
  testSettings,
  testTarget,
  type BackupPart,
  type BackupTarget,
  type TargetSettings,
  type TestResult,
} from './api.ts'
import { PartsChoice } from './PartsChoice.tsx'
import {
  draftFromTarget,
  emptyDraft,
  explainError,
  hasErrors,
  PROVIDERS,
  settingsFromDraft,
  storageBoxHost,
  initialParts,
  recoveryKeyProblem,
  validateDraft,
  type Mode,
  type SaveRequest,
  type Draft,
  type DraftErrors,
  type Provider,
} from './rules.ts'
import { FormattedMessage, t } from '../../shared/i18n/index.ts'

type TextFieldProps = {
  name: keyof Draft
  label: string
  value: string
  error?: string
  description?: ReactNode
  placeholder?: string
  inputMode?: 'numeric'
  autoFocus?: boolean
  onChange: (value: string) => void
}

function TextField({ name, label, value, error, description, placeholder, inputMode, autoFocus, onChange }: TextFieldProps) {
  return (
    <Field name={name} invalid={error ? true : undefined}>
      <FieldLabel>{label}</FieldLabel>
      <Input
        value={value}
        autoComplete="off"
        spellCheck={false}
        placeholder={placeholder}
        inputMode={inputMode}
        autoFocus={autoFocus}
        onValueChange={onChange}
      />
      {description ? <FieldDescription>{description}</FieldDescription> : null}
      {error ? <FieldError match>{error}</FieldError> : null}
    </Field>
  )
}


function SwitchMode({ to, onSwitch }: { to: Mode; onSwitch: (mode: Mode) => void }) {
  return (
    <div>
      <Button onClick={() => onSwitch(to)}>{to === 'restore' ? t({ defaultMessage: 'Use it for restoring instead' }) : t({ defaultMessage: 'Use it for backing up instead' })}</Button>
    </div>
  )
}

export function TestOutcome({
  result,
  mode,
  onSwitch,
}: {
  result: TestResult
  mode: Mode
  /** Offered only when adding a place: an existing one keeps what it is for. */
  onSwitch?: (mode: Mode) => void
}) {
  if (!result.ok) {
    return (
      <div className="backup-test" data-tone="warning" role="status">
        <StatusBadge tone="warning">{t({ defaultMessage: "Couldn't connect" })}</StatusBadge>
        <p>{explainError(result.error ?? '')}</p>
      </div>
    )
  }
  if (mode === 'restore') {
    if (result.state === 'other') {
      return (
        <div className="backup-test" data-tone="positive" role="status">
          <StatusBadge tone="positive">{t({ defaultMessage: 'Connected' })}</StatusBadge>
          <p>{t({ defaultMessage: 'Backups of another server are there. With its recovery key, mailboxes can be restored from them.' })}</p>
        </div>
      )
    }
    if (result.state === 'ours') {
      return (
        <div className="backup-test" data-tone="warning" role="status">
          <StatusBadge tone="warning">{t({ defaultMessage: 'Connected, these are backups of this server' })}</StatusBadge>
          <p>{t({ defaultMessage: 'This place holds backups of this server. To keep backing up there, set it up for backing up.' })}</p>
          {onSwitch ? <SwitchMode to="backup" onSwitch={onSwitch} /> : null}
        </div>
      )
    }
    return (
      <div className="backup-test" data-tone="warning" role="status">
        <StatusBadge tone="warning">{t({ defaultMessage: 'Connected, but no backups there' })}</StatusBadge>
        <p>{t({ defaultMessage: 'There are no backups at this place. Check the folder (or the bucket and the folder in it).' })}</p>
      </div>
    )
  }
  if (result.state === 'other') {
    return (
      <div className="backup-test" data-tone="warning" role="status">
        <StatusBadge tone="warning">{t({ defaultMessage: 'Connected, but already in use' })}</StatusBadge>
        <p>
          {t({ defaultMessage: 'This place holds backups of another server. To bring back mailboxes from them, use it for restoring. To back up this server, choose another folder (or another bucket or folder in the bucket), so nothing gets mixed up.' })}
        </p>
        {onSwitch ? <SwitchMode to="restore" onSwitch={onSwitch} /> : null}
      </div>
    )
  }
  return (
    <div className="backup-test" data-tone="positive" role="status">
      <StatusBadge tone="positive">{t({ defaultMessage: 'Connected' })}</StatusBadge>
      <p>
        {result.state === 'ours'
          ? t({ defaultMessage: 'Backups of this server are already there. New backups will be added to them.' })
          : t({ defaultMessage: 'Everything works. The first backup can go here.' })}
      </p>
    </div>
  )
}

function FormError({ message }: { message: string }) {
  return (
    <p className="form-error" role="alert">
      {explainError(message)}
    </p>
  )
}

function LocalFields({ draft, errors, restoring, change }: FieldsProps) {
  return (
    <>
      {restoring ? null : (
        <p className="notice">
          {t({ defaultMessage: 'Use a disk that is mounted from somewhere else, like a network drive or a second disk. A folder on the same disk as OwnMail is lost together with the server. The folder must exist, and OwnMail must be allowed to write to it.' })}
        </p>
      )}
      <TextField
        name="dir"
        label={t({ defaultMessage: 'Folder' })}
        value={draft.dir}
        error={errors.dir}
        placeholder="/mnt/backup/ownmail"
        description={t({ defaultMessage: "The whole path on this server, starting with /. Not inside OwnMail's own data folder." })}
        onChange={(dir) => change({ dir })}
      />
    </>
  )
}

function RecoveryKeyField({ value, error, onChange }: { value: string; error?: string; onChange: (value: string) => void }) {
  return (
    <Field name="recoveryKey" invalid={error ? true : undefined}>
      <FieldLabel>{t({ defaultMessage: 'Recovery key of that server' })}</FieldLabel>
      <Input
        className="backup-mono"
        value={value}
        autoComplete="off"
        spellCheck={false}
        placeholder={t({ defaultMessage: 'ABCDE-FGHIJ-…' })}
        onValueChange={onChange}
      />
      <FieldDescription>
        {t({ defaultMessage: 'The key shown when backups were set up on that server: 11 groups of five letters and digits. Stored encrypted on this server and never shown again.' })}
      </FieldDescription>
      {error ? <FieldError match>{error}</FieldError> : null}
    </Field>
  )
}

function HostKeyHelp({ draft }: { draft: Draft }) {
  const host = draft.provider === 'storagebox' ? storageBoxHost(draft.user) : draft.host.trim() || 'server.example.com'
  const port = draft.port.trim() || (draft.provider === 'storagebox' ? '23' : '22')
  const command = `ssh-keyscan -p ${port} ${host}`
  return (
    <div className="backup-help">
      <p>
        {t({ defaultMessage: 'These lines let OwnMail make sure it talks to your storage and not to someone pretending to be it. On your own computer, open a terminal, run this and paste everything it prints, the whole lines (each names the server, then a kind like ssh-ed25519 and a long code):' })}
      </p>
      <div className="backup-command">
        <code>{command}</code>
        <Button data-variant="ghost" aria-label={t({ defaultMessage: 'Copy the command' })} onClick={() => void copyText(command)}>
          <CopyIcon />
        </Button>
      </div>
      {draft.provider === 'storagebox' ? (
        <p className="muted">
          {t({ defaultMessage: 'Compare them with the keys Hetzner lists in its Storage Box documentation before you trust them.' })}
        </p>
      ) : (
        <p className="muted">{t({ defaultMessage: 'If you can, compare them with what the provider or the server itself shows.' })}</p>
      )}
    </div>
  )
}

function ServerFields({ draft, errors, editing, restoring, change }: FieldsProps) {
  const box = draft.provider === 'storagebox'
  const keyStored = editing && draft.auth === 'key'
  return (
    <>
      {box && !restoring ? (
        <p className="notice">
          {t({ defaultMessage: 'In the Hetzner Console, open the Storage Box and turn on SSH support. Create a folder for the backups, for example with a file manager that can connect to it, or use a sub-account that only sees one folder.' })}
        </p>
      ) : null}
      <div className="backup-row">
        <TextField
          name="user"
          label={t({ defaultMessage: 'User name' })}
          value={draft.user}
          error={errors.user}
          placeholder={box ? 'u12345' : 'backup'}
          description={box ? t({ defaultMessage: 'Shown on the Storage Box page, like u12345 (or u12345-sub1 for a sub-account).' }) : undefined}
          onChange={(user) => change(box && (!draft.host || draft.host === storageBoxHost(draft.user)) ? { user, host: storageBoxHost(user) } : { user })}
        />
      </div>
      <div className="backup-row backup-row-host">
        <TextField
          name="host"
          label={t({ defaultMessage: 'Server' })}
          value={draft.host}
          error={errors.host}
          placeholder={box ? 'u12345.your-storagebox.de' : 'backup.example.com'}
          description={box ? t({ defaultMessage: 'Your user name followed by .your-storagebox.de.' }) : undefined}
          onChange={(host) => change({ host })}
        />
        <TextField
          name="port"
          label={t({ defaultMessage: 'Port' })}
          value={draft.port}
          error={errors.port}
          inputMode="numeric"
          description={box ? t({ defaultMessage: 'Always 23 for a Storage Box.' }) : undefined}
          onChange={(port) => change({ port })}
        />
      </div>
      <RadioGroup aria-label={t({ defaultMessage: 'How OwnMail signs in' })} value={draft.auth} onValueChange={(value) => value && change({ auth: value as Draft['auth'] })}>
        <Field>
          <Radio value="password">
            <RadioIndicator />
          </Radio>
          <div className="choice-text">
            <FieldLabel>{t({ defaultMessage: 'Sign in with a password' })}</FieldLabel>
          </div>
        </Field>
        <Field>
          <Radio value="key">
            <RadioIndicator />
          </Radio>
          <div className="choice-text">
            <FieldLabel>{t({ defaultMessage: 'Sign in with a key' })}</FieldLabel>
            <FieldDescription>{t({ defaultMessage: 'For when you added a key to the storage instead of using its password.' })}</FieldDescription>
          </div>
        </Field>
      </RadioGroup>
      {draft.auth === 'password' ? (
        <PasswordField
          name="password"
          label={t({ defaultMessage: 'Password' })}
          value={draft.password}
          autoComplete="new-password"
          error={errors.password}
          description={
            editing
              ? t({ defaultMessage: 'Leave empty to keep the saved password. Enter it again when you change the server, the lines that identify it, the user name or the folder.' })
              : t({ defaultMessage: 'Stored encrypted on this server and never shown again.' })
          }
          onValueChange={(password) => change({ password })}
        />
      ) : (
        <>
          <Field name="privateKey" invalid={errors.privateKey ? true : undefined}>
            <FieldLabel>{t({ defaultMessage: 'Private key' })}</FieldLabel>
            <Textarea
              className="backup-mono"
              value={draft.privateKey}
              rows={4}
              spellCheck={false}
              autoComplete="off"
              placeholder={'-----BEGIN OPENSSH PRIVATE KEY-----\n…\n-----END OPENSSH PRIVATE KEY-----'}
              onValueChange={(privateKey) => change({ privateKey })}
            />
            <FieldDescription>
              {keyStored
                ? t({
                    defaultMessage:
                      'Leave empty to keep the saved key. Enter it again when you change the server, the lines that identify it, the user name or the folder. The private half of the key whose public half you added to the storage. Stored encrypted on this server and never shown again.',
                  })
                : t({
                    defaultMessage:
                      'The private half of the key whose public half you added to the storage. Stored encrypted on this server and never shown again.',
                  })}
            </FieldDescription>
            {errors.privateKey ? <FieldError match>{errors.privateKey}</FieldError> : null}
          </Field>
          <PasswordField
            name="passphrase"
            label={t({ defaultMessage: 'Key password (if it has one)' })}
            value={draft.passphrase}
            autoComplete="new-password"
            onValueChange={(passphrase) => change({ passphrase })}
          />
        </>
      )}
      <Field name="hostKeys" invalid={errors.hostKeys ? true : undefined}>
        <FieldLabel>{t({ defaultMessage: 'Lines that identify the server' })}</FieldLabel>
        <Textarea
          className="backup-mono"
          value={draft.hostKeys}
          rows={3}
          spellCheck={false}
          autoComplete="off"
          placeholder={t({ defaultMessage: '[u12345.your-storagebox.de]:23 ssh-ed25519 AAAAC3Nza…' })}
          onValueChange={(hostKeys) => change({ hostKeys })}
        />
        {errors.hostKeys ? <FieldError match>{errors.hostKeys}</FieldError> : null}
      </Field>
      <HostKeyHelp draft={draft} />
      <TextField
        name="folder"
        label={t({ defaultMessage: 'Folder' })}
        value={draft.folder}
        error={errors.folder}
        placeholder="ownmail"
        description={t({ defaultMessage: 'Optional. A folder that already exists, relative to where you land after signing in. Empty: right there.' })}
        onChange={(folder) => change({ folder })}
      />
    </>
  )
}

const S3_EXAMPLES = (): [string, string, string][] => [
  ['Amazon S3', t({ defaultMessage: 'leave empty' }), t({ defaultMessage: 'the bucket’s region, like eu-central-1' })],
  ['Hetzner Object Storage', 'https://fsn1.your-objectstorage.com', t({ defaultMessage: 'fsn1 (or nbg1, hel1, as in the address)' })],
  ['Backblaze B2', 'https://s3.eu-central-003.backblazeb2.com', 'eu-central-003'],
  ['MinIO', t({ defaultMessage: 'its address', description: 'Address of a storage' }), t({ defaultMessage: 'as set up, often us-east-1' })],
]

function CloudFields({ draft, errors, editing, restoring, change }: FieldsProps) {
  return (
    <>
      {restoring ? (
        <p className="notice">{t({ defaultMessage: 'Use the bucket and an access key of the other server. OwnMail only reads there and never changes what is in it.' })}</p>
      ) : (
        <p className="notice">
          {t({ defaultMessage: "Create a bucket for the backups first, and an access key that may read, write, list and delete in it. Don't turn on rules that delete or lock old files on their own: OwnMail removes old backups itself." })}
        </p>
      )}
      <TextField
        name="endpoint"
        label={t({ defaultMessage: 'Storage address' })}
        value={draft.endpoint}
        error={errors.endpoint}
        placeholder="https://fsn1.your-objectstorage.com"
        description={t({ defaultMessage: 'Leave empty for Amazon S3. Other providers show it next to the bucket.' })}
        onChange={(endpoint) => change({ endpoint })}
      />
      <div className="backup-row">
        <TextField
          name="region"
          label={t({ defaultMessage: 'Region' })}
          value={draft.region}
          error={errors.region}
          placeholder="eu-central-1"
          onChange={(region) => change({ region })}
        />
        <TextField name="bucket" label={t({ defaultMessage: 'Bucket' })} value={draft.bucket} error={errors.bucket} placeholder={t({ defaultMessage: 'my-backups' })} onChange={(bucket) => change({ bucket })} />
      </div>
      <Collapsible className="backup-examples">
        <CollapsibleTrigger>{t({ defaultMessage: 'Examples for common providers' })}</CollapsibleTrigger>
        <CollapsiblePanel>
          <dl className="backup-example-list">
            {S3_EXAMPLES().map(([provider, address, region]) => (
              <div key={provider}>
                <dt>{provider}</dt>
                <dd>
                  <FormattedMessage defaultMessage="Address: <code>{address}</code>" values={{ address, code: (c) => <code>{c}</code> }} />
                  <br />
                  <FormattedMessage defaultMessage="Region: <code>{region}</code>" values={{ region, code: (c) => <code>{c}</code> }} />
                </dd>
              </div>
            ))}
          </dl>
        </CollapsiblePanel>
      </Collapsible>
      <TextField
        name="prefix"
        label={t({ defaultMessage: 'Folder in the bucket' })}
        value={draft.prefix}
        error={errors.prefix}
        placeholder="server1"
        description={t({ defaultMessage: 'Optional. Lets several servers share one bucket.' })}
        onChange={(prefix) => change({ prefix })}
      />
      <TextField
        name="accessKeyId"
        label={t({ defaultMessage: 'Access key' })}
        value={draft.accessKeyId}
        error={errors.accessKeyId}
        onChange={(accessKeyId) => change({ accessKeyId })}
      />
      <PasswordField
        name="secretAccessKey"
        label={t({ defaultMessage: 'Secret key' })}
        value={draft.secretAccessKey}
        autoComplete="new-password"
        error={errors.secretAccessKey}
        description={
          editing
            ? t({ defaultMessage: 'Leave empty to keep the saved secret key. Enter it again when you change the storage address, region, bucket or access key.' })
            : t({ defaultMessage: 'Stored encrypted on this server and never shown again.' })
        }
        onValueChange={(secretAccessKey) => change({ secretAccessKey })}
      />
      <Field className="backup-switch">
        <Switch checked={draft.pathStyle} onCheckedChange={(next) => change({ pathStyle: next === true })}>
          <SwitchThumb />
        </Switch>
        <div className="choice-text">
          <FieldLabel>{t({ defaultMessage: 'Put the bucket name after the address' })}</FieldLabel>
          <FieldDescription>{t({ defaultMessage: 'Needed for MinIO and for bucket names with dots.' })}</FieldDescription>
        </div>
      </Field>
    </>
  )
}

type FieldsProps = {
  draft: Draft
  errors: DraftErrors
  editing: boolean
  /** The place holds backups of another server: OwnMail only reads there. */
  restoring: boolean
  change: (patch: Partial<Draft>) => void
}


type FormProps = {
  /** The place to change, or null to add one. */
  target: BackupTarget | null
  mode: Mode
  /** Adding only: the person chose what the new place is for. */
  onModeChange?: (mode: Mode) => void
  onSubmit: (request: SaveRequest) => Promise<void>
  /** Adding only: where Cancel leads. */
  cancelHref?: string
}

function secretsEntered(draft: Draft): boolean {
  if (draft.provider === 'local') return false
  return draft.provider === 's3' ? draft.secretAccessKey !== '' : draft.password !== '' || draft.privateKey.trim() !== ''
}

const MODES = (): Record<Mode, { label: string; description: string }> => ({
  backup: {
    label: t({ defaultMessage: 'Back up this server' }),
    description: t({ defaultMessage: 'Backups of this server go there every day.' }),
  },
  restore: {
    label: t({ defaultMessage: 'Restore from backups of another server' }),
    description: t({
      defaultMessage:
        'A place that already holds backups of another server, for example the one you are moving from. OwnMail only reads from it, to bring back the mail of mailboxes.',
    }),
  },
})

function Choices<T extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label: string
  value: T
  options: Record<T, { label: string; description: string }>
  onChange: (value: T) => void
}) {
  return (
    <RadioGroup aria-label={label} className="backup-choices" value={value} onValueChange={(next) => next && onChange(next as T)}>
      {(Object.keys(options) as T[]).map((option) => (
        <Field key={option}>
          <Radio value={option}>
            <RadioIndicator />
          </Radio>
          <div className="choice-text">
            <FieldLabel>{options[option].label}</FieldLabel>
            <FieldDescription>{options[option].description}</FieldDescription>
          </div>
        </Field>
      ))}
    </RadioGroup>
  )
}

// The settings of a place. Adding one, the form is the whole page, in sections: what it is for, where,
// how to connect, and what is backed up (or the other server's recovery key). Changing one, it is the
// connection section of the place's page; what is backed up and when have sections of their own there.
export function TargetForm({ target, mode, onModeChange, onSubmit, cancelHref }: FormProps) {
  const editing = target !== null
  const stored = target ? (target.credentials_set ?? []) : null
  const [initial] = useState(() => (target ? draftFromTarget(target) : emptyDraft()))
  const [draft, setDraft] = useState<Draft>(initial)
  const [parts, setParts] = useState<BackupPart[]>(() => initialParts(target))
  const [recoveryKey, setRecoveryKey] = useState('')
  const [errors, setErrors] = useState<DraftErrors & { recoveryKey?: string }>({})
  // Saving answered that the place holds backups of another server: offer restoring from them.
  const [heldElsewhere, setHeldElsewhere] = useState(false)
  const [busy, setBusy] = useState<'test' | 'save' | null>(null)
  const [result, setResult] = useState<TestResult | null>(null)
  const testStored = useMutation({ mutationFn: testTarget })
  // The settings carry the password or key: not kept once the test is done.
  const testEntered = useMutation({ mutationFn: (settings: TargetSettings) => testSettings(settings), gcTime: 0 })

  const settingsChanged =
    !editing || secretsEntered(draft) || JSON.stringify(settingsFromDraft({ ...draft, name: '' })) !== JSON.stringify(settingsFromDraft({ ...initial, name: '' }))

  const restoring = mode === 'restore'

  function switchMode(next: Mode) {
    onModeChange?.(next)
    setHeldElsewhere(false)
    setResult(null)
    setErrors({})
  }

  function change(patch: Partial<Draft>) {
    setDraft((current) => ({ ...current, ...patch }))
    setResult(null)
    setHeldElsewhere(false)
    setErrors((current) => {
      const next = { ...current, form: undefined }
      for (const key of Object.keys(patch)) delete next[key as keyof Draft]
      return next
    })
  }

  function chooseProvider(provider: Provider) {
    const next = emptyDraft(provider)
    setDraft({ ...next, name: draft.name })
    setErrors({})
    setResult(null)
  }

  function check(): boolean {
    const found: DraftErrors & { recoveryKey?: string } = validateDraft(draft, stored)
    if (restoring && !editing) {
      const problem = recoveryKeyProblem(recoveryKey)
      if (problem) found.recoveryKey = problem
    }
    setErrors(found)
    return !hasErrors(found)
  }

  async function test() {
    const found = validateDraft(draft, stored)
    delete found.name
    setErrors(found)
    if (hasErrors(found)) return
    setBusy('test')
    try {
      // A folder on this server has no secrets: changed settings are tested as entered.
      if (editing && !settingsChanged) {
        setResult(await testStored.mutateAsync(target.id))
      } else if (editing && !secretsEntered(draft) && draft.provider !== 'local') {
        setErrors({ form: t({ defaultMessage: 'To test changed settings, enter the password or key again. Saving tests them too.' }) })
      } else {
        setResult(await testEntered.mutateAsync(settingsFromDraft(draft)))
      }
    } catch (error) {
      setErrors({ form: errorMessage(error) })
    } finally {
      setBusy(null)
    }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!check()) return
    setBusy('save')
    try {
      await onSubmit({
        name: draft.name.trim(),
        settings: settingsFromDraft(draft),
        settingsChanged,
        // Changing a place, what is backed up is saved in its own section.
        parts: restoring || editing ? null : parts,
        restore: restoring && !editing ? { recoveryKey: recoveryKey.trim() } : null,
      })
    } catch (error) {
      setErrors({ form: errorMessage(error) })
      // A place that holds backups of another server is refused for backing up (409).
      setHeldElsewhere(!editing && !restoring && error instanceof ApiError && error.status === 409)
    } finally {
      setBusy(null)
    }
  }

  const fieldsProps: FieldsProps = { draft, errors, editing, restoring, change }
  let saveLabel = t({ defaultMessage: 'Save' })
  if (busy === 'save') saveLabel = settingsChanged ? t({ defaultMessage: 'Connecting…' }) : t({ defaultMessage: 'Saving…' })
  else if (!editing) saveLabel = restoring ? t({ defaultMessage: 'Add place' }) : t({ defaultMessage: 'Set up backups' })

  const connection = (
    <div className="form">
      <TextField
        name="name"
        label={t({ defaultMessage: 'Name' })}
        value={draft.name}
        error={errors.name}
        placeholder={restoring ? t({ defaultMessage: 'Backups of the old server' }) : draft.provider === 's3' ? t({ defaultMessage: 'Cloud backups' }) : t({ defaultMessage: 'Storage Box' })}
        description={t({ defaultMessage: 'Helps you recognize this place.' })}
        onChange={(name) => change({ name })}
      />
      {draft.provider === 's3' ? (
        <CloudFields {...fieldsProps} />
      ) : draft.provider === 'local' ? (
        <LocalFields {...fieldsProps} />
      ) : (
        <ServerFields {...fieldsProps} />
      )}
    </div>
  )
  const outcome = (
    <>
      {result ? <TestOutcome result={result} mode={mode} onSwitch={editing ? undefined : switchMode} /> : null}
      {errors.form ? <FormError message={errors.form} /> : null}
      {heldElsewhere ? <SwitchMode to="restore" onSwitch={switchMode} /> : null}
    </>
  )
  const actions = (
    <div className="form-actions">
      {cancelHref ? (
        <Button render={<a href={cancelHref} />}>{t({ defaultMessage: 'Cancel' })}</Button>
      ) : null}
      <Button disabled={busy !== null} onClick={() => void test()}>
        {busy === 'test' ? t({ defaultMessage: 'Testing…' }) : t({ defaultMessage: 'Test connection' })}
      </Button>
      <Button type="submit" data-variant="solid" disabled={busy !== null}>
        {saveLabel}
      </Button>
    </div>
  )

  if (editing) {
    return (
      <form className="backup-settings" onSubmit={submit} noValidate>
        <Section
          id="connection"
          title={t({ defaultMessage: 'Connection' })}
          description={t({ defaultMessage: 'Changes are tested before they are saved. They must lead to the same place, with the same backups.' })}
        >
          <div className="form">
            {connection}
            {outcome}
            {actions}
          </div>
        </Section>
      </form>
    )
  }
  return (
    <form className="backup-settings" onSubmit={submit} noValidate>
      <Section title={t({ defaultMessage: "What it's for" })}>
        <Choices label={t({ defaultMessage: 'What this place is for' })} value={mode} options={MODES()} onChange={switchMode} />
      </Section>
      <Section title={restoring ? t({ defaultMessage: 'Where the backups are' }) : t({ defaultMessage: 'Where the backups go' })}>
        <Choices label={restoring ? t({ defaultMessage: 'Where the backups are' }) : t({ defaultMessage: 'Where the backups go' })} value={draft.provider} options={PROVIDERS()} onChange={chooseProvider} />
      </Section>
      <Section title={t({ defaultMessage: 'Connection' })} description={restoring ? undefined : 'How OwnMail reaches the storage. Test the connection before you save, if you like.'}>
        {connection}
      </Section>
      {restoring ? (
        <Section title={t({ defaultMessage: 'Recovery key' })} description={t({ defaultMessage: 'Opens the backups of the other server.' })}>
          <RecoveryKeyField
            value={recoveryKey}
            error={errors.recoveryKey}
            onChange={(value) => {
              setRecoveryKey(value)
              setErrors((current) => ({ ...current, recoveryKey: undefined, form: undefined }))
            }}
          />
        </Section>
      ) : (
        <Section title={t({ defaultMessage: 'What is backed up' })}>
          <PartsChoice value={parts} disabled={busy !== null} quietLegend onChange={setParts} />
        </Section>
      )}
      <div className="backup-page-actions">
        {outcome}
        {actions}
      </div>
    </form>
  )
}
