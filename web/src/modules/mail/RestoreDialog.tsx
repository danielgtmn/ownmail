import { Button } from '@ui-sdk/react/button'
import { DialogClose } from '@ui-sdk/react/dialog'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/react/radio'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { formatDateTime } from '../../shared/format/index.ts'
import { useMutation, useQuery } from '../../shared/query/index.ts'
import { FormDialog, LoadingState } from '../../shared/ui/index.ts'
import { listMailboxBackups, startRestore } from './api.ts'
import { mailKeys } from './queries.ts'
import { backupSource, defaultRestoreFolder, RESTORE_FOLDER_MAX, validateRestoreFolder } from './restore.ts'
import type { MailboxBackup, MailboxBackups, Mailbox } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

type Target = Pick<Mailbox, 'domain' | 'local_part' | 'address'>

const keyOf = (backup: MailboxBackup) => `${backup.target}/${backup.snapshot}`


export function RestoreForm({ target, backups, onStarted }: { target: Target; backups: MailboxBackups; onStarted: () => void }) {
  const [chosen, setChosen] = useState(backups.backups[0] ? keyOf(backups.backups[0]) : '')
  const [folder, setFolder] = useState(() => defaultRestoreFolder(new Date()))
  const [errors, setErrors] = useState<{ folder?: string; form?: string }>({})
  const [busy, setBusy] = useState(false)
  const restore = useMutation({
    mutationFn: ({ backup, folder }: { backup: MailboxBackup; folder: string }) =>
      startRestore(target.domain, target.local_part, backup.target, backup.snapshot, folder),
  })
  const several = new Set(backups.backups.map((b) => b.target)).size > 1
  const fromElsewhere = backups.backups.some((b) => b.other_server)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const backup = backups.backups.find((b) => keyOf(b) === chosen)
    const problem = validateRestoreFolder(folder)
    if (problem || !backup) {
      setErrors({
        folder: problem ?? undefined,
        form: backup ? undefined : t({ defaultMessage: 'Choose a backup.' }),
      })
      return
    }
    setBusy(true)
    try {
      await restore.mutateAsync({ backup, folder: folder.trim() })
      onStarted()
    } catch (failure) {
      setErrors({ form: errorMessage(failure) })
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      {backups.unavailable.map((u) => (
        <p key={u.target} className="notice">
          {t({ defaultMessage: 'The backups at “{name}” couldn’t be read: {error}' }, { name: u.target_name, error: u.error })}
        </p>
      ))}
      <Field>
        <FieldLabel>{t({ defaultMessage: 'Backup' })}</FieldLabel>
        <RadioGroup value={chosen} onValueChange={(value) => value && setChosen(value as string)}>
          {backups.backups.map((backup) => (
            <Field key={keyOf(backup)}>
              <Radio value={keyOf(backup)}>
                <RadioIndicator />
              </Radio>
              <div className="choice-text">
                <FieldLabel>{formatDateTime(backup.time)}</FieldLabel>
                {several || backup.other_server ? <FieldDescription>{backupSource(backup, several)}</FieldDescription> : null}
              </div>
            </Field>
          ))}
        </RadioGroup>
      </Field>
      {fromElsewhere ? (
        <p className="muted">
          {t({ defaultMessage: 'Backups of another server hold the mail of its mailbox with the same address, {address}.' }, { address: target.address })}
        </p>
      ) : null}
      <Field name="folder" invalid={errors.folder ? true : undefined}>
        <FieldLabel>{t({ defaultMessage: 'New folder' })}</FieldLabel>
        <Input
          value={folder}
          maxLength={RESTORE_FOLDER_MAX}
          autoComplete="off"
          onValueChange={(value) => {
            setFolder(value)
            setErrors({})
          }}
        />
        <FieldDescription>{t({ defaultMessage: 'The folders of the backup go below it. Mail in the mailbox now stays as it is.' })}</FieldDescription>
        {errors.folder ? <FieldError match>{errors.folder}</FieldError> : null}
      </Field>
      {errors.form ? <p className="form-error">{errors.form}</p> : null}
      <div className="form-actions">
        <DialogClose disabled={busy}>{t({ defaultMessage: 'Cancel' })}</DialogClose>
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? t({ defaultMessage: 'Starting…' }) : t({ defaultMessage: 'Restore' })}
        </Button>
      </div>
    </form>
  )
}

function RestoreBody({ target, onStarted }: { target: Target; onStarted: () => void }) {
  const backups = useQuery({
    queryKey: mailKeys.backups(target),
    queryFn: () => listMailboxBackups(target.domain, target.local_part),
    // Looking at the backup storage is slow and a change here doesn't alter what it holds.
    meta: { refreshAfterChanges: false },
  })
  if (backups.status === 'pending') return <LoadingState label={t({ defaultMessage: 'Looking for backups…' })} />
  if (backups.status === 'error') {
    return (
      <>
        <p className="form-error">{errorMessage(backups.error)}</p>
        <div className="form-actions">
          <DialogClose>{t({ defaultMessage: 'Close' })}</DialogClose>
        </div>
      </>
    )
  }
  if (backups.data.backups.length === 0) {
    return (
      <>
        {backups.data.unavailable.map((u) => (
          <p key={u.target} className="notice">
            {t({ defaultMessage: 'The backups at “{name}” couldn’t be read: {error}' }, { name: u.target_name, error: u.error })}
          </p>
        ))}
        <p className="muted">{t({ defaultMessage: 'There is no backup with mail of {address} yet.' }, { address: target.address })}</p>
        <div className="form-actions">
          <DialogClose>{t({ defaultMessage: 'Close' })}</DialogClose>
        </div>
      </>
    )
  }
  return <RestoreForm target={target} backups={backups.data} onStarted={onStarted} />
}

export function RestoreDialog({
  target,
  onClose,
  onStarted,
}: {
  target: Target | null
  onClose: () => void
  onStarted: () => void
}) {
  return (
    <FormDialog
      open={target !== null}
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
      title={target ? t({ defaultMessage: 'Restore mail of {address}' }, { address: target.address }) : t({ defaultMessage: 'Restore mail' })}
      description={t({ defaultMessage: 'Choose a backup. Its mail is put back into a new folder, with the folders, read marks and dates it had then.' })}
    >
      {target ? <RestoreBody target={target} onStarted={onStarted} /> : <span />}
    </FormDialog>
  )
}
