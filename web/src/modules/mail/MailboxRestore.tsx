import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { Meter, MeterIndicator, MeterTrack } from '@ui-sdk/react/meter'
import { toast } from '@ui-sdk/react/toast'
import { useState } from 'react'
import { formatDateTime } from '../../shared/format/index.ts'
import { useMutation, useQuery, wentThrough } from '../../shared/query/index.ts'
import { StatusBadge } from '../../shared/ui/index.ts'
import { cancelRestore, getRestore } from './api.ts'
import { mailKeys } from './queries.ts'
import { restoreActive, restoreSentence, restoreShare, restoreState } from './restore.ts'
import type { Mailbox } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

type Target = Pick<Mailbox, 'domain' | 'local_part' | 'address'>

const POLL_MS = 2000

// MailboxRestore shows the restore of a mailbox under way, or the last one, and asks again while it runs.
export function MailboxRestore({ target, onSettled }: { target: Target; onSettled: () => void }) {
  const restore = useQuery({
    queryKey: mailKeys.restore(target),
    queryFn: () => getRestore(target.domain, target.local_part),
    refetchInterval: (query) => (restoreActive(query.state.data ?? null) ? POLL_MS : false),
  })
  const stopRestore = useMutation({
    mutationFn: (target: Target) => cancelRestore(target.domain, target.local_part),
    meta: { errorToast: true },
  })
  const current = restore.status === 'success' ? restore.data : null
  const active = restoreActive(current)

  const [wasActive, setWasActive] = useState(active)
  if (active !== wasActive) {
    setWasActive(active)
    if (!active) onSettled()
  }

  async function cancel() {
    const yes = await confirm({
      title: t({ defaultMessage: 'Stop restoring?' }),
      description: t({ defaultMessage: 'Mail put back until now stays in the mailbox.' }),
      confirmLabel: t({ defaultMessage: 'Stop restoring' }),
      cancelLabel: t({ defaultMessage: 'Keep going' }),
    })
    if (!yes) return
    if (await wentThrough(stopRestore.mutateAsync(target))) toast.success(t({ defaultMessage: 'Restoring was stopped.' }))
  }

  if (!current) return null
  const state = restoreState(current)
  const share = restoreShare(current)
  return (
    <div className="import-jobs">
      <h4>{t({ defaultMessage: 'Restoring mail' })}</h4>
      <ul aria-label={t({ defaultMessage: 'Restore of {address}' }, { address: target.address })}>
        <li className="import-job">
          <div className="import-job-head">
            <span className="import-job-source">
              {t({ defaultMessage: 'Backup of {when}' }, { when: formatDateTime(current.snapshot_time) })}
              {current.target_name ? <span className="muted"> · {current.target_name}</span> : null}
            </span>
            <StatusBadge tone={state.tone}>{state.label}</StatusBadge>
          </div>
          {share !== null && active ? (
            <Meter value={share} aria-label={t({ defaultMessage: 'Progress of the restore of {address}' }, { address: target.address })}>
              <MeterTrack>
                <MeterIndicator />
              </MeterTrack>
            </Meter>
          ) : null}
          <p className="muted import-job-counts">
            {restoreSentence(current)}
            {current.finished_at
              ? ' ' + t({ defaultMessage: 'Ended {when}.' }, { when: formatDateTime(current.finished_at) })
              : ' ' + t({ defaultMessage: 'Started {when}.' }, { when: formatDateTime(current.started_at) })}
          </p>
          {current.left_out > 0 ? (
            <p className="muted">
              {t(
                { defaultMessage: '{count, plural, one {# message was} other {# messages were}} left out: marked as deleted, or too large.' },
                { count: current.left_out },
              )}
            </p>
          ) : null}
          {current.renamed > 0 ? (
            <p className="muted">
              {t(
                { defaultMessage: '{count, plural, one {# folder got} other {# folders got}} another name, as the name was taken or too long below “{folder}”.' },
                { count: current.renamed, folder: current.folder },
              )}
            </p>
          ) : null}
          {current.no_index ? (
            <p className="notice">
              {t({ defaultMessage: 'The backup’s list of folders couldn’t be read, so the mail went into one folder without read marks.' })}
            </p>
          ) : null}
          {current.error && current.state === 'failed' ? <p className="notice import-job-error">{current.error}</p> : null}
          {active ? (
            <div className="record-actions">
              <Button data-variant="destructive" onClick={cancel}>
                {t({ defaultMessage: 'Stop restoring' })}
                <span className="visually-hidden"> {target.address}</span>
              </Button>
            </div>
          ) : null}
        </li>
      </ul>
    </div>
  )
}
