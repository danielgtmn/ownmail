import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { toast } from '@ui-sdk/react/toast'
import { useEffect, useRef, useState } from 'react'
import { ApiError, errorMessage } from '../../shared/api/index.ts'
import { AREA } from '../../shared/areas/index.ts'
import { fetchRecoveryKey, showRecoveryKey, usePendingRecoveryKey } from '../../shared/backups/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useMutation, useQuery, wentThrough } from '../../shared/query/index.ts'
import { EmptyState, ErrorState, LoadingState, PageHeader } from '../../shared/ui/index.ts'
import {
  addTarget,
  getBackups,
  removeTarget,
  runNow,
  setRetention,
  setSchedule,
  testTarget,
  updateTarget,
  type BackupTarget,
} from './api.ts'
import { GuideLink, LeaveOutHint, RestoreHint } from './PartsChoice.tsx'
import { explainError, isBusy, newTarget, removeText, scheduleSavedText, targetChange, type Mode, type SaveRequest, type TargetChange } from './rules.ts'
import { ScheduleDialog, type ScheduleChange } from './ScheduleDialog.tsx'
import { TargetCard } from './TargetCard.tsx'
import { TargetDialog } from './TargetDialog.tsx'

const TITLE = AREA.backups
const DESCRIPTION = 'Copies of the mail, the mailboxes and the settings of this server, kept somewhere else.'
const POLL_BUSY = 3000

type Dialog = { kind: 'add'; mode: Mode } | { kind: 'edit'; target: BackupTarget; atParts?: boolean } | null



export function BackupsPage() {
  const backups = useQuery({
    queryKey: ['backups'],
    queryFn: getBackups,
    // While a backup runs, look again every few seconds.
    refetchInterval: (query) => (query.state.data?.targets.some(isBusy) ? POLL_BUSY : false),
    refetchIntervalInBackground: true,
  })
  const [dialog, setDialog] = useState<Dialog>(null)
  const [dialogOpen, setDialogOpen] = useState(false)
  const [scheduleFor, setScheduleFor] = useState<BackupTarget | null>(null)
  usePageTitle(TITLE)
  // The settings carry passwords and keys, and adding answers the recovery key (shown above the pages,
  // never from here): nothing of them is kept once the change is done.
  const editTarget = useMutation({
    mutationFn: ({ id, change }: { id: string; change: TargetChange }) => updateTarget(id, change),
    gcTime: 0,
  })
  // The recovery key of a new place is shown as soon as the answer is there, before the refresh after
  // the change loads a state that asks for it again.
  const createTarget = useMutation({
    mutationFn: addTarget,
    gcTime: 0,
    onSuccess: (added) => {
      if (added.recovery_key) showRecoveryKey(added.recovery_key)
    },
  })
  const startBackup = useMutation({
    mutationFn: runNow,
    meta: {
      errorToast: (error) =>
        error instanceof ApiError && error.status === 409 ? 'A backup to this place is already running.' : undefined,
    },
  })
  const testPlace = useMutation({ mutationFn: testTarget, meta: { errorToast: true } })
  const removePlace = useMutation({ mutationFn: removeTarget, meta: { errorToast: true } })
  // Schedule first, then how long backups are kept, as two requests.
  const saveTimes = useMutation({
    mutationFn: async ({ id, change }: { id: string; change: ScheduleChange }) => {
      if (change.schedule) await setSchedule(id, change.schedule)
      if (change.retention) await setRetention(id, change.retention)
    },
  })

  // The last list that loaded: a failed look again keeps it on screen (and polling going) with a notice.
  const status = backups.data ?? null
  // When it loaded: each load counts as a state of its own, even if nothing in it changed.
  const loadedAt = backups.dataUpdatedAt
  const reloadFailed = backups.status === 'error' && status !== null
  const { refetch } = backups

  // A recovery key nobody confirmed as kept safe yet (the page was reloaded,
  // the answer that carried it got lost, another admin set backups up) is
  // fetched and shown again, once for each state the page loaded. A newer
  // state from looking again doesn't cancel a fetch under way: it would
  // start over with every look and might never finish.
  const pendingKey = usePendingRecoveryKey()
  const fetchedFor = useRef<number | null>(null)
  const fetchingKey = useRef(false)
  const mounted = useRef(false)
  const [keyProblem, setKeyProblem] = useState<string | null>(null)
  useEffect(() => {
    mounted.current = true
    return () => {
      mounted.current = false
    }
  }, [])
  useEffect(() => {
    if (!status?.recovery_key_unconfirmed || fetchedFor.current === loadedAt || fetchingKey.current) return
    fetchedFor.current = loadedAt
    // The key on screen already is the one this state speaks of.
    if (pendingKey !== null) return
    fetchingKey.current = true
    fetchRecoveryKey()
      .then(
        (key) => {
          // Shown above the pages, so it is shown even if this page was left meanwhile.
          if (key) showRecoveryKey(key)
          if (mounted.current) setKeyProblem(null)
        },
        () => {
          if (mounted.current) setKeyProblem("The recovery key couldn't be loaded. Reload the page to try again.")
        },
      )
      .finally(() => {
        fetchingKey.current = false
      })
  }, [status, loadedAt, pendingKey])

  // Once the key was confirmed, the page shows the state that follows.
  const hadKey = useRef(false)
  useEffect(() => {
    if (pendingKey !== null) hadKey.current = true
    else if (hadKey.current) {
      hadKey.current = false
      void refetch()
    }
  }, [pendingKey, refetch])

  function openDialog(next: Exclude<Dialog, null>) {
    setDialog(next)
    setDialogOpen(true)
  }

  async function save(request: SaveRequest) {
    if (dialog?.kind === 'edit') {
      const change = targetChange(dialog.target, request.name, request.settings, request.settingsChanged, request.parts)
      if (change) await editTarget.mutateAsync({ id: dialog.target.id, change })
      setDialogOpen(false)
      toast.success(`${request.name} was saved.`)
      return
    }
    // When the answer got lost, the place may be set up anyway: the state loaded after the change
    // brings its recovery key back.
    const added = await createTarget.mutateAsync(newTarget(request))
    setDialogOpen(false)
    if (request.restore) {
      toast.success(`${request.name} was added. Mailboxes can now be restored from its backups on their pages.`)
    } else if (!added.recovery_key) {
      // The recovery key is shown above the pages (createTarget), so it survives this page being left.
      toast.success(`${request.name} is set up. The first backup runs at the next scheduled time.`)
    }
  }

  async function run(target: BackupTarget) {
    if (await wentThrough(startBackup.mutateAsync(target.id))) toast.success(`A backup to ${target.name} has started.`)
  }

  async function test(target: BackupTarget) {
    // A failed request shows its own toast (meta.errorToast): undefined then.
    const result = await testPlace.mutateAsync(target.id).catch(() => undefined)
    if (result?.ok) toast.success(`${target.name} can be reached and its backups are there.`)
    else if (result) toast.error(explainError(result.error ?? ''))
  }

  async function remove(target: BackupTarget) {
    const text = removeText(target)
    const yes = await confirm({ ...text, confirmLabel: 'Remove place', cancelLabel: 'Cancel' })
    if (!yes) return
    if (await wentThrough(removePlace.mutateAsync(target.id))) toast.success(`${target.name} was removed.`)
  }

  async function saveSchedule(change: ScheduleChange) {
    if (!scheduleFor) return
    const name = scheduleFor.name
    // Even if only part of it was saved, the page shows what is stored now (the refresh after every change).
    await saveTimes.mutateAsync({ id: scheduleFor.id, change })
    setScheduleFor(null)
    const saved = scheduleSavedText(name, change)
    if (saved) toast.success(saved)
  }

  const targets = status?.targets ?? []
  const backedUp = targets.filter((target) => !target.restore_only)
  const hasTargets = targets.length > 0
  return (
    <>
      <PageHeader
        title={TITLE}
        description={DESCRIPTION}
        actions={
          hasTargets ? (
            <>
              <Button onClick={() => openDialog({ kind: 'add', mode: 'restore' })}>Add backups from another server</Button>
              <Button data-variant="solid" onClick={() => openDialog({ kind: 'add', mode: 'backup' })}>
                Add place
              </Button>
            </>
          ) : null
        }
      />
      {backups.status === 'pending' ? <LoadingState label="Loading backups…" /> : null}
      {backups.status === 'error' && !status ? (
        <ErrorState title="Couldn't load the backups" message={errorMessage(backups.error)} onRetry={() => backups.refetch()} />
      ) : null}
      {status ? (
        <>
          {reloadFailed ? (
            <p className="notice backup-notice" role="status">
              Couldn't load the latest state of the backups, so what you see may be out of date.{' '}
              <Button data-variant="ghost" onClick={() => void refetch()}>
                Try again
              </Button>
            </p>
          ) : null}
          {keyProblem ? (
            <p className="notice backup-notice" role="alert">
              {keyProblem}
            </p>
          ) : null}
          {hasTargets && backedUp.length === 0 ? (
            <p className="notice backup-notice">
              This server itself isn't backed up yet. Add a place for its backups, so its mail can be brought back if
              it is lost.
            </p>
          ) : null}
          {hasTargets ? (
            <div className="backup-targets">
              {targets.map((target) => (
                <TargetCard
                  key={target.id}
                  target={target}
                  onRun={run}
                  onEdit={(t) => openDialog({ kind: 'edit', target: t })}
                  onChooseParts={(t) => openDialog({ kind: 'edit', target: t, atParts: true })}
                  onSchedule={setScheduleFor}
                  onTest={test}
                  onRemove={remove}
                />
              ))}
              <LeaveOutHint />
              <RestoreHint />
            </div>
          ) : (
            <EmptyState
              title="No backups leave this server yet"
              description="If this server breaks or is lost, the mail on it is gone with it. A copy somewhere else, made every night, lets you bring the mailboxes and their mail back."
              action={
                <div className="empty-state-actions">
                  <Button data-variant="solid" onClick={() => openDialog({ kind: 'add', mode: 'backup' })}>
                    Set up backups
                  </Button>
                  <Button onClick={() => openDialog({ kind: 'add', mode: 'restore' })}>Use backups from another server</Button>
                </div>
              }
            />
          )}
          {hasTargets ? null : (
            <p className="muted backup-fine">
              Moving from an earlier server, for example one with ownpanel? Create the domains and mailboxes here, add
              its place for backups with “Use backups from another server”, then restore each mailbox from its page. To
              bring back a whole OwnMail server instead, follow <GuideLink>the guide to restoring a server</GuideLink>.
            </p>
          )}
        </>
      ) : null}
      <TargetDialog
        open={dialogOpen}
        target={dialog?.kind === 'edit' ? dialog.target : null}
        atParts={dialog?.kind === 'edit' && dialog.atParts === true}
        mode={dialog?.kind === 'add' ? dialog.mode : 'backup'}
        first={!status?.recovery_key_set}
        onOpenChange={setDialogOpen}
        onSubmit={save}
      />
      <ScheduleDialog target={scheduleFor} onClose={() => setScheduleFor(null)} onSubmit={saveSchedule} />
    </>
  )
}
