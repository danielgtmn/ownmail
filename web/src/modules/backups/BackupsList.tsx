import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { toast } from '@ui-sdk/react/toast'
import { useEffect, useRef, useState } from 'react'
import { ApiError, errorMessage } from '../../shared/api/index.ts'
import { AREA } from '../../shared/areas/index.ts'
import { fetchRecoveryKey, showRecoveryKey, usePendingRecoveryKey } from '../../shared/backups/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useMutation, wentThrough } from '../../shared/query/index.ts'
import { EmptyState, ErrorState, LoadingState, PageHeader } from '../../shared/ui/index.ts'
import { removeTarget, runNow, testTarget, type BackupTarget } from './api.ts'
import { newPlaceHref } from './links.ts'
import { GuideLink, LeaveOutHint, RestoreHint } from './PartsChoice.tsx'
import { useBackups } from './queries.ts'
import { explainError, removeText, type Mode } from './rules.ts'
import { TargetCard } from './TargetCard.tsx'

const TITLE = AREA.backups
const DESCRIPTION = 'Copies of the mail, the mailboxes and the settings of this server, kept somewhere else.'

function AddLink({ mode, solid, children }: { mode: Mode; solid?: boolean; children: string }) {
  return (
    <Button data-variant={solid ? 'solid' : undefined} render={<a href={newPlaceHref(mode)} />}>
      {children}
    </Button>
  )
}

export function BackupsList() {
  const backups = useBackups()
  usePageTitle(TITLE)
  const startBackup = useMutation({
    mutationFn: runNow,
    meta: {
      errorToast: (error) =>
        error instanceof ApiError && error.status === 409 ? 'A backup to this place is already running.' : undefined,
    },
  })
  const testPlace = useMutation({ mutationFn: testTarget, meta: { errorToast: true } })
  const removePlace = useMutation({ mutationFn: removeTarget, meta: { errorToast: true } })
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
              <AddLink mode="restore">Add backups from another server</AddLink>
              <AddLink mode="backup" solid>
                Add place
              </AddLink>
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
                  <AddLink mode="backup" solid>
                    Set up backups
                  </AddLink>
                  <AddLink mode="restore">Use backups from another server</AddLink>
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
    </>
  )
}
