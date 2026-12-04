import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { toast } from '@ui-sdk/react/toast'
import { useEffect, useState, type FormEvent } from 'react'
import { ApiError, errorMessage } from '../../shared/api/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useMutation, wentThrough } from '../../shared/query/index.ts'
import { clearQuery, replaceHash, useSearchParams } from '../../shared/routing/index.ts'
import { EmptyState, ErrorState, LoadingState, PageHeader, Section, StatusBadge, scrollToSection } from '../../shared/ui/index.ts'
import {
  removeTarget,
  runNow,
  setRetention,
  setSchedule,
  updateTarget,
  type BackupPart,
  type BackupTarget,
} from './api.ts'
import { BackToBackups } from './NewTargetPage.tsx'
import { BACKUPS_HREF } from './links.ts'
import { PartsChoice } from './PartsChoice.tsx'
import { useBackups } from './queries.ts'
import {
  initialParts,
  isBusy,
  placeText,
  providerLabel,
  removeText,
  scheduleSavedText,
  targetChange,
  targetState,
  type SaveRequest,
  type TargetChange,
} from './rules.ts'
import { ScheduleForm, type ScheduleChange } from './ScheduleForm.tsx'
import { Progress } from './TargetCard.tsx'
import { TargetForm } from './TargetForm.tsx'
import { t } from '../../shared/i18n/index.ts'

const SECTIONS = ['parts', 'schedule'] as const

function PartsForm({ target, onSubmit }: { target: BackupTarget; onSubmit: (parts: BackupPart[]) => Promise<void> }) {
  const [parts, setParts] = useState<BackupPart[]>(() => initialParts(target))
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await onSubmit(parts)
    } catch (caught) {
      setError(errorMessage(caught))
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      <PartsChoice value={parts} disabled={busy} quietLegend onChange={setParts} />
      {error ? (
        <p className="form-error" role="alert">
          {error}
        </p>
      ) : null}
      <div className="form-actions">
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? t({ defaultMessage: 'Saving…' }) : t({ defaultMessage: 'Save' })}
        </Button>
      </div>
    </form>
  )
}

// #/backups/<id>: the settings of one place, in sections. ?section=parts or ?section=schedule (from
// the links on the list) scrolls to that section once.
export function TargetPage({ id }: { id: string }) {
  const backups = useBackups()
  const target = backups.data?.targets.find((candidate) => candidate.id === id) ?? null
  usePageTitle(target?.name ?? t({ defaultMessage: 'Backups' }))
  const query = useSearchParams()
  const section = SECTIONS.find((name) => name === query.get('section')) ?? null

  // The settings carry passwords and keys: nothing of them is kept once the change is done.
  const editTarget = useMutation({
    mutationFn: ({ change }: { change: TargetChange }) => updateTarget(id, change),
    gcTime: 0,
  })
  // Schedule first, then how long backups are kept, as two requests.
  const saveTimes = useMutation({
    mutationFn: async (change: ScheduleChange) => {
      if (change.schedule) await setSchedule(id, change.schedule)
      if (change.retention) await setRetention(id, change.retention)
    },
  })
  const startBackup = useMutation({
    mutationFn: runNow,
    meta: {
      errorToast: (error) =>
        error instanceof ApiError && error.status === 409 ? t({ defaultMessage: 'A backup to this place is already running.' }) : undefined,
    },
  })
  const removePlace = useMutation({ mutationFn: removeTarget, meta: { errorToast: true } })

  const ready = target !== null
  useEffect(() => {
    if (!ready || !section) return
    scrollToSection(`backup-${section}`)
    clearQuery()
  }, [ready, section])

  if (backups.status === 'pending') return <LoadingState label={t({ defaultMessage: 'Loading backups…' })} />
  if (!backups.data) {
    return <ErrorState title={t({ defaultMessage: "Couldn't load the backups" })} message={errorMessage(backups.error)} onRetry={() => backups.refetch()} />
  }
  if (!target) {
    return (
      <>
        <PageHeader back={<BackToBackups />} title={t({ defaultMessage: 'No such place' })} />
        <EmptyState
          title={t({ defaultMessage: "This place for backups doesn't exist" })}
          description={t({ defaultMessage: 'It may have been removed.' })}
          action={<a href={BACKUPS_HREF}>{t({ defaultMessage: 'Show all places for backups' })}</a>}
        />
      </>
    )
  }

  const current = target
  const state = targetState(current)
  const busy = isBusy(current)

  async function saveSettings(request: SaveRequest) {
    const change = targetChange(current, request.name, request.settings, request.settingsChanged, null)
    if (change) await editTarget.mutateAsync({ change })
    toast.success(t({ defaultMessage: '{name} was saved.' }, { name: request.name }))
  }

  async function saveParts(parts: BackupPart[]) {
    const change = targetChange(current, current.name, current.settings, false, parts)
    if (change) await editTarget.mutateAsync({ change })
    toast.success(t({ defaultMessage: 'What is backed up to {name} was saved.' }, { name: current.name }))
  }

  async function saveSchedule(change: ScheduleChange) {
    // Even if only part of it was saved, the page shows what is stored now (the refresh after every change).
    await saveTimes.mutateAsync(change)
    toast.success(scheduleSavedText(current.name, change) ?? t({ defaultMessage: 'Nothing was changed.' }))
  }

  async function run() {
    if (await wentThrough(startBackup.mutateAsync(current.id))) toast.success(t({ defaultMessage: 'A backup to {name} has started.' }, { name: current.name }))
  }

  async function remove() {
    const text = removeText(current)
    const yes = await confirm({ ...text, confirmLabel: t({ defaultMessage: 'Remove place' }), cancelLabel: t({ defaultMessage: 'Cancel' }) })
    if (!yes) return
    if (await wentThrough(removePlace.mutateAsync(current.id))) {
      toast.success(t({ defaultMessage: '{name} was removed.' }, { name: current.name }))
      // In place of this page: going back must not lead to the place that is gone.
      replaceHash(BACKUPS_HREF)
    }
  }

  return (
    <>
      <PageHeader
        back={<BackToBackups />}
        title={current.name}
        description={`${providerLabel(current)}: ${placeText(current)}`}
        meta={<StatusBadge tone={state.tone}>{state.label}</StatusBadge>}
        actions={
          current.restore_only ? null : (
            <Button data-variant="solid" disabled={busy} pendingAnnouncement={t({ defaultMessage: 'Starting' })} onClick={run}>
              {t({ defaultMessage: 'Back up now' })}
            </Button>
          )
        }
      />
      <Progress target={current} />
      <div className="backup-settings">
      {current.restore_only ? null : (
        <>
          <Section id="backup-parts" title={t({ defaultMessage: 'What is backed up' })} description={t({ defaultMessage: "The server's settings and accounts are always part of it." })}>
            <PartsForm key={current.parts.join()} target={current} onSubmit={saveParts} />
          </Section>
          <Section id="backup-schedule" title={t({ defaultMessage: 'Schedule and keeping' })} description={t({ defaultMessage: 'When {name} gets a backup, and which ones stay there.' }, { name: current.name })}>
            <ScheduleForm key={JSON.stringify([current.schedule, current.retention])} target={current} onSubmit={saveSchedule} />
          </Section>
        </>
      )}
      <TargetForm key={JSON.stringify([current.name, current.settings, current.credentials_set])} target={current} mode={current.restore_only ? 'restore' : 'backup'} onSubmit={saveSettings} />
      <Section title={t({ defaultMessage: 'Remove this place' })} tone="danger">
        <div className="backup-remove">
          <p className="muted">{removeText(current).description}</p>
          <Button data-variant="destructive" pendingAnnouncement={t({ defaultMessage: 'Removing' })} onClick={remove}>
            {t({ defaultMessage: 'Remove place' })}
          </Button>
        </div>
      </Section>
      </div>
    </>
  )
}
