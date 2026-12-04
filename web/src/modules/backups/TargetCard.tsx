import { Button } from '@ui-sdk/react/button'
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from '@ui-sdk/react/collapsible'
import { Progress as Bar, ProgressIndicator, ProgressLabel, ProgressTrack, ProgressValue } from '@ui-sdk/react/progress'
import { useEffect, useState } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { AREA } from '../../shared/areas/index.ts'
import { formatDateTime, isoTimestamp } from '../../shared/format/index.ts'
import { keepPreviousData, useQuery } from '../../shared/query/index.ts'
import { hrefFor } from '../../shared/routing/index.ts'
import { StatusBadge } from '../../shared/ui/index.ts'
import { placeHref } from './links.ts'
import { listRuns, listSnapshots, type BackupRun, type BackupTarget } from './api.ts'
import {
  chosenPartsText,
  excludedText,
  explainError,
  formatDuration,
  groupRunParts,
  formatSize,
  isBusy,
  partLabel,
  partsText,
  progressCounts,
  progressShare,
  progressSteps,
  runPartText,
  placeText,
  providerLabel,
  retentionText,
  pruneProblem,
  runSummary,
  scheduleText,
  skippedText,
  staleText,
  targetState,
  type StepState,
} from './rules.ts'
import { FormattedMessage, inSentence, t } from '../../shared/i18n/index.ts'

function When({ value }: { value: string }) {
  return <time dateTime={isoTimestamp(value)}>{formatDateTime(value)}</time>
}

const STEP_WORDS = (): Record<StepState, string> => ({ done: t({ defaultMessage: 'Done' }), running: t({ defaultMessage: 'Now' }), waiting: t({ defaultMessage: 'Waiting' }) })

function Steps({ target }: { target: BackupTarget }) {
  const steps = progressSteps(target.parts, target.running?.progress)
  return (
    <ol className="backup-steps" aria-label={t({ defaultMessage: 'Parts of this backup' })}>
      {steps.map((step) => (
        <li key={step.part} data-state={step.state} aria-current={step.state === 'running' ? 'step' : undefined}>
          <span className="backup-step-mark" aria-hidden="true" />
          <span>{partLabel(step.part)}</span>
          <span className="muted backup-step-state">{STEP_WORDS()[step.state]}</span>
        </li>
      ))}
    </ol>
  )
}

// The time now, again every 15 seconds, so "last news … ago" keeps up even
// when the numbers stop changing.
function useNow(): number {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 15_000)
    return () => window.clearInterval(timer)
  }, [])
  return now
}

function Running({ target, running }: { target: BackupTarget; running: NonNullable<BackupTarget['running']> }) {
  const now = useNow()
  const { progress, expected_files: expected } = running
  const share = progressShare(progress, expected)
  const stale = staleText(progress, now)
  // Only the heading is announced: it changes once per part. The steps,
  // counts and bar change with every look and would be read out each time.
  return (
    <div className="backup-progress">
      <span className="spinner" aria-hidden="true" />
      <div className="backup-progress-body">
        <div className="choice-text">
          <strong role="status">{progress ? t({ defaultMessage: 'Backing up {part}…' }, { part: inSentence(partLabel(progress.part)) }) : t({ defaultMessage: 'Backing up…' })}</strong>
          <span className="muted">
            <FormattedMessage
              defaultMessage="Started {when}. Only new and changed files are sent, so this is usually quick after the first time."
              values={{ when: <When value={running.started_at} /> }}
            />
          </span>
        </div>
        <Steps target={target} />
        {progress ? (
          <p className="backup-progress-counts">{progressCounts(progress)}</p>
        ) : (
          <p className="muted backup-progress-counts">{t({ defaultMessage: 'Getting ready…' })}</p>
        )}
        {stale ? <p className="muted backup-fine">{stale}</p> : null}
        {share !== null && expected ? (
          <Bar value={share} className="backup-progress-bar">
            <ProgressLabel>
              {t({ defaultMessage: 'About how far, compared with the {count, plural, one {# file} other {# files}} of the last backup' }, { count: expected })}
            </ProgressLabel>
            <ProgressValue />
            <ProgressTrack>
              <ProgressIndicator />
            </ProgressTrack>
          </Bar>
        ) : null}
      </div>
    </div>
  )
}

export function Progress({ target }: { target: BackupTarget }) {
  if (target.running) return <Running target={target} running={target.running} />
  return null
}

export function ErrorText({ error }: { error: string }) {
  return <p className="backup-error-summary">{explainError(error)}</p>
}

function Skipped({ run }: { run: BackupRun }) {
  const text = skippedText(run)
  if (!text) return null
  const first = run.skipped_first ?? []
  return (
    <div className="backup-skipped">
      <p className="muted">{text}</p>
      {first.length > 0 ? (
        <ul className="backup-skipped-list">
          {first.map((file) => (
            <li key={file.path}>
              <code>{file.path}</code> <span className="muted">({file.reason})</span>
            </li>
          ))}
          {(run.skipped ?? 0) > first.length ? <li className="muted">{t({ defaultMessage: 'and {count, number} more' }, { count: (run.skipped ?? 0) - first.length })}</li> : null}
        </ul>
      ) : null}
    </div>
  )
}

function RunParts({ run }: { run: BackupRun }) {
  const parts = groupRunParts(run.parts)
  if (parts.length === 0) return null
  return (
    <dl className="backup-run-parts">
      {parts.map((part) => (
        <div key={part.name}>
          <dt>{partLabel(part.name)}</dt>
          <dd>{runPartText(part)}</dd>
        </div>
      ))}
    </dl>
  )
}

export function RunRow({ run }: { run: BackupRun }) {
  const failed = run.status === 'failed'
  const excluded = excludedText(run)
  return (
    <li className="backup-run" data-status={run.status}>
      <div className="backup-run-head">
        <StatusBadge tone={failed ? 'warning' : 'positive'}>{failed ? t({ defaultMessage: 'Failed' }) : t({ defaultMessage: 'Backed up' })}</StatusBadge>
        <When value={run.started_at} />
        <span className="muted">{run.trigger === 'manual' ? t({ defaultMessage: 'Started by hand' }) : t({ defaultMessage: 'On schedule' })}</span>
      </div>
      <ul className="record-facts">
        {failed ? null : <li>{runSummary(run)}</li>}
        <li>{t({ defaultMessage: 'Took {duration}' }, { duration: formatDuration(run.started_at, run.finished_at) })}</li>
        {run.pruned > 0 ? <li>{t({ defaultMessage: '{count, plural, one {# old backup removed} other {# old backups removed}}' }, { count: run.pruned })}</li> : null}
      </ul>
      {failed ? null : <RunParts run={run} />}
      {excluded ? <p className="muted backup-fine">{excluded}</p> : null}
      <Skipped run={run} />
      {run.error ? (
        <div className="backup-run-error">
          {failed || pruneProblem(run.error) === null ? null : <p className="muted">{t({ defaultMessage: 'The backup worked, but removing old backups did not:' })}</p>}
          <ErrorText error={failed ? run.error : (pruneProblem(run.error) ?? run.error)} />
        </div>
      ) : null}
    </li>
  )
}

function Runs({ target }: { target: BackupTarget }) {
  // Loaded again when a newer backup finished; the list so far stays meanwhile.
  const lastRun = target.last_run?.id ?? ''
  const query = useQuery({
    queryKey: ['backups', target.id, 'runs', lastRun],
    queryFn: () => listRuns(target.id),
    placeholderData: keepPreviousData,
  })
  const runs = query.data ?? null
  const error = query.isError ? errorMessage(query.error) : null

  if (error) {
    return (
      <div className="backup-run-error">
        <p className="form-error">{error}</p>
        <Button onClick={() => query.refetch()}>{t({ defaultMessage: 'Try again' })}</Button>
      </div>
    )
  }
  if (!runs) return <p className="muted">{t({ defaultMessage: 'Loading…' })}</p>
  if (runs.length === 0) return <p className="muted">{t({ defaultMessage: 'No backups have run yet.' })}</p>
  return (
    <ul className="backup-runs" aria-label={t({ defaultMessage: 'Recent backups of {name}' }, { name: target.name })}>
      {runs.map((run) => (
        <RunRow key={run.id} run={run} />
      ))}
    </ul>
  )
}

function Snapshots({ target }: { target: BackupTarget }) {
  // Looked at again when a newer backup succeeded, not after every change here (looking at
  // the storage is slow); the list so far stays meanwhile.
  const lastSuccess = target.last_success?.id ?? ''
  const query = useQuery({
    queryKey: ['backups', target.id, 'snapshots', lastSuccess],
    queryFn: () => listSnapshots(target.id),
    placeholderData: keepPreviousData,
    meta: { refreshAfterChanges: false },
  })
  const snapshots = query.data ?? null
  const error = query.isError ? errorMessage(query.error) : null

  if (error) {
    return (
      <div className="backup-run-error">
        <p className="muted">{t({ defaultMessage: "Couldn't look at the storage." })}</p>
        <ErrorText error={error} />
        <Button onClick={() => query.refetch()}>{t({ defaultMessage: 'Try again' })}</Button>
      </div>
    )
  }
  if (!snapshots) {
    return (
      <p className="muted backup-loading">
        <span className="spinner" aria-hidden="true" /> {t({ defaultMessage: 'Looking at the storage…' })}
      </p>
    )
  }
  if (snapshots.length === 0) return <p className="muted">{t({ defaultMessage: 'No backups are stored there yet.' })}</p>
  return (
    <ul className="backup-snapshots" aria-label={t({ defaultMessage: 'Backups stored at {name}' }, { name: target.name })}>
      {snapshots.map((snapshot) => (
        <li key={snapshot.id}>
          <strong>
            <When value={snapshot.time} />
          </strong>
          <span className="muted">
            {snapshot.error
              ? t({ defaultMessage: "Couldn't read what it holds." })
              : [
                  // Backups of another server say which one; several servers may share a place.
                  target.restore_only && snapshot.host ? t({ defaultMessage: 'From {host}' }, { host: snapshot.host }) : '',
                  t({ defaultMessage: '{count, plural, one {# file} other {# files}}' }, { count: snapshot.files }),
                  formatSize(snapshot.bytes),
                  partsText(snapshot.parts),
                ]
                  .filter(Boolean)
                  .join(' · ')}
          </span>
        </li>
      ))}
    </ul>
  )
}

type TargetCardProps = {
  target: BackupTarget
  onRun: (target: BackupTarget) => Promise<void>
  onTest: (target: BackupTarget) => Promise<void>
  onRemove: (target: BackupTarget) => Promise<void>
}

function Title({ target }: { target: BackupTarget }) {
  return (
    <h2 id={`backup-${target.id}`}>
      <a className="backup-target-link" href={placeHref(target)}>
        {target.name}
      </a>
    </h2>
  )
}

function Foot({ target, onTest, onRemove }: Pick<TargetCardProps, 'target' | 'onTest' | 'onRemove'>) {
  return (
    <div className="backup-target-foot">
      <Button pendingAnnouncement={t({ defaultMessage: 'Testing' })} onClick={() => onTest(target)}>
        {t({ defaultMessage: 'Test connection' })}<span className="visually-hidden"> ({target.name})</span>
      </Button>
      <Button render={<a href={placeHref(target)} />}>
        {t({ defaultMessage: 'Change settings' })}<span className="visually-hidden"> ({target.name})</span>
      </Button>
      <Button data-variant="destructive" pendingAnnouncement={t({ defaultMessage: 'Removing' })} onClick={() => onRemove(target)}>
        {t({ defaultMessage: 'Remove' })}<span className="visually-hidden"> {target.name}</span>
      </Button>
    </div>
  )
}

function CheckAlert({ target, repeats }: { target: BackupTarget; repeats: boolean }) {
  if (!target.check_error || !target.checked_at || repeats) return null
  return (
    <div className="backup-alert">
      <strong>
        <FormattedMessage defaultMessage="The last connection test failed ({when})" values={{ when: <When value={target.checked_at} /> }} />
      </strong>
      <ErrorText error={target.check_error} />
    </div>
  )
}

// A place with backups of another server: OwnMail only reads from it, to restore mailboxes.
function RestoreOnlyCard({ target, onTest, onRemove }: Pick<TargetCardProps, 'target' | 'onTest' | 'onRemove'>) {
  const state = targetState(target)
  return (
    <article className="backup-target" aria-labelledby={`backup-${target.id}`}>
      <div className="backup-target-head">
        <div className="backup-target-title">
          <Title target={target} />
          <StatusBadge tone={state.tone}>{state.label}</StatusBadge>
        </div>
      </div>

      <dl className="backup-facts">
        <div>
          <dt>{t({ defaultMessage: 'Where' })}</dt>
          <dd>
            {providerLabel(target)}: {placeText(target)}
          </dd>
        </div>
        <div>
          <dt>{t({ defaultMessage: 'Use' })}</dt>
          <dd>
            {t({ defaultMessage: 'Only for restoring. OwnMail reads the backups there and never adds, changes or removes any.' })}
          </dd>
        </div>
      </dl>
      <p className="muted backup-fine">
        <FormattedMessage
          defaultMessage="To bring back the mail of a mailbox from these backups, open the mailbox under <a>{area}</a> and choose “Restore from backup”. Its mail is found by the mailbox's address."
          values={{
            area: AREA.domains,
            a: (c) => (
              <a className="inline-link" href={hrefFor('domains')}>
                {c}
              </a>
            ),
          }}
        />
      </p>

      <CheckAlert target={target} repeats={false} />

      <Collapsible className="backup-more" defaultOpen>
        <CollapsibleTrigger>{t({ defaultMessage: 'Backups stored there' })}</CollapsibleTrigger>
        <CollapsiblePanel>
          <Snapshots target={target} />
        </CollapsiblePanel>
      </Collapsible>

      <Foot target={target} onTest={onTest} onRemove={onRemove} />
    </article>
  )
}

export function TargetCard({ target, onRun, onTest, onRemove }: TargetCardProps) {
  if (target.restore_only) return <RestoreOnlyCard target={target} onTest={onTest} onRemove={onRemove} />
  const state = targetState(target)
  const busy = isBusy(target)
  const failed = target.last_run?.status === 'failed' ? target.last_run : null
  const checkRepeats =
    failed !== null && !busy && explainError(target.check_error) === explainError(failed.error)
  return (
    <article className="backup-target" aria-labelledby={`backup-${target.id}`}>
      <div className="backup-target-head">
        <div className="backup-target-title">
          <Title target={target} />
          <StatusBadge tone={state.tone}>{state.label}</StatusBadge>
        </div>
        <div className="record-actions">
          <Button data-variant="solid" disabled={busy} pendingAnnouncement={t({ defaultMessage: 'Starting' })} onClick={() => onRun(target)}>
            {t({ defaultMessage: 'Back up now' })}<span className="visually-hidden"> {t({ defaultMessage: 'to {name}', description: 'Hidden words after a button label, for screen readers' }, { name: target.name })}</span>
          </Button>
        </div>
      </div>

      <dl className="backup-facts">
        <div>
          <dt>{t({ defaultMessage: 'Where' })}</dt>
          <dd>
            {providerLabel(target)}: {placeText(target)}
          </dd>
        </div>
        <div>
          <dt>{t({ defaultMessage: 'What' })}</dt>
          <dd>
            {chosenPartsText(target.parts)}
            <div>
              <Button data-variant="ghost" className="backup-fact-action" render={<a href={placeHref(target, 'parts')} />}>
                {t({ defaultMessage: 'Choose what is backed up' })}<span className="visually-hidden"> ({target.name})</span>
              </Button>
            </div>
          </dd>
        </div>
        <div>
          <dt>{t({ defaultMessage: 'Schedule and keeping' })}</dt>
          <dd>
            {scheduleText(target.schedule)}
            {target.next_run ? (
              <span className="muted">
                {' '}
                · <FormattedMessage defaultMessage="next {when}" description="When the next backup runs" values={{ when: <When value={target.next_run} /> }} />
              </span>
            ) : null}
            <br />
            <span className="muted">{retentionText(target.retention)}</span>
            <div>
              <Button data-variant="ghost" className="backup-fact-action" render={<a href={placeHref(target, 'schedule')} />}>
                {t({ defaultMessage: 'Schedule and keeping' })}<span className="visually-hidden"> ({target.name})</span>
              </Button>
            </div>
          </dd>
        </div>
        <div>
          <dt>{t({ defaultMessage: 'Last good backup' })}</dt>
          <dd>
            {target.last_success ? (
              <>
                <When value={target.last_success.finished_at} />
                <span className="muted"> · {formatSize(target.last_success.bytes)}</span>
              </>
            ) : (
              <span className="muted">{t({ defaultMessage: 'None yet' })}</span>
            )}
          </dd>
        </div>
      </dl>

      <Progress target={target} />

      {!busy && failed ? (
        <div className="backup-alert" role="alert">
          <strong>
            <FormattedMessage defaultMessage="The last backup failed ({when})" values={{ when: <When value={failed.finished_at} /> }} />
          </strong>
          <ErrorText error={failed.error} />
        </div>
      ) : null}
      {!busy && !failed && target.overdue ? (
        <div className="backup-alert">
          <strong>
            {target.schedule.alert_after_days > 0
              ? t({ defaultMessage: 'No backup has worked for more than {count, plural, one {# day} other {# days}}.' }, { count: target.schedule.alert_after_days })
              : t({ defaultMessage: 'No recent backup has worked.' })}
          </strong>
          <p className="backup-error-summary">{t({ defaultMessage: 'Check that the place can be reached (Test connection), or start a backup now.' })}</p>
        </div>
      ) : null}
      <CheckAlert target={target} repeats={checkRepeats} />

      <Collapsible className="backup-more">
        <CollapsibleTrigger>{t({ defaultMessage: 'Recent backups' })}</CollapsibleTrigger>
        <CollapsiblePanel>
          <Runs target={target} />
        </CollapsiblePanel>
      </Collapsible>
      <Collapsible className="backup-more">
        <CollapsibleTrigger>{t({ defaultMessage: 'Backups stored there' })}</CollapsibleTrigger>
        <CollapsiblePanel>
          <Snapshots target={target} />
        </CollapsiblePanel>
      </Collapsible>

      <Foot target={target} onTest={onTest} onRemove={onRemove} />
    </article>
  )
}
