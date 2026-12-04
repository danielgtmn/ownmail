import { Button } from '@ui-sdk/react/button'
import { useState } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { formatDateTime, isoTimestamp } from '../../shared/format/index.ts'
import { AREA } from '../../shared/areas/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { keepPreviousData, useQuery } from '../../shared/query/index.ts'
import { EmptyState, ErrorState, LoadingState, PageHeader } from '../../shared/ui/index.ts'
import { listActivity } from './api.ts'
import { activityLink, splitAtTarget } from './links.ts'
import { describeActivity, describeActor, describeDetail, LIMITS, nextLimit } from './sentences.ts'
import type { Activity } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

function Sentence({ entry }: { entry: Activity }) {
  const sentence = describeActivity(entry)
  const href = activityLink(entry)
  const who = describeActor(entry.actor)
  const parts = href ? splitAtTarget(sentence, entry.target, entry.actor !== entry.target && sentence.startsWith(who) ? who.length : 0) : null
  if (!href || !parts) return <>{sentence}</>
  return (
    <>
      {parts[0]}
      <a href={href}>{parts[1]}</a>
      {parts[2]}
    </>
  )
}

function ActivityRow({ entry }: { entry: Activity }) {
  return (
    <li className="record-row activity-row">
      <div className="record-main">
        <p className="activity-sentence">
          <Sentence entry={entry} />
        </p>
        {describeDetail(entry) ? <p className="muted activity-detail">{describeDetail(entry)}</p> : null}
      </div>
      <time className="muted activity-time" dateTime={isoTimestamp(entry.at)}>
        {formatDateTime(entry.at)}
      </time>
    </li>
  )
}

export function ActivityPage() {
  const [limit, setLimit] = useState<number>(LIMITS[0])
  // The entries shown so far stay while more of them load.
  const entries = useQuery({
    queryKey: ['activity', limit],
    queryFn: () => listActivity(limit),
    placeholderData: keepPreviousData,
  })
  usePageTitle(AREA.activity)

  const shown = entries.data
  const loadingMore = entries.isPlaceholderData
  const more = nextLimit(limit)

  return (
    <>
      <PageHeader title={AREA.activity} description={t({ defaultMessage: 'What administrators and the mail server did, newest first.' })} />
      {entries.status === 'pending' ? <LoadingState label={t({ defaultMessage: 'Loading activity…' })} /> : null}
      {entries.status === 'error' ? (
        <ErrorState title={t({ defaultMessage: "Couldn't load the activity" })} message={errorMessage(entries.error)} onRetry={() => entries.refetch()} />
      ) : null}
      {entries.status !== 'error' && shown && shown.length === 0 ? (
        <EmptyState title={t({ defaultMessage: 'Nothing yet' })} description={t({ defaultMessage: 'Changes made here and events of the mail server show up here.' })} />
      ) : null}
      {entries.status !== 'error' && shown && shown.length > 0 ? (
        <>
          <ul className="record-list" aria-label={t({ defaultMessage: 'Activity' })}>
            {shown.map((entry, index) => (
              <ActivityRow key={`${index}:${entry.at}`} entry={entry} />
            ))}
          </ul>
          <div className="activity-more">
            {more !== null && shown.length >= limit ? (
              <Button disabled={loadingMore} onClick={() => setLimit(more)}>
                {loadingMore ? t({ defaultMessage: 'Loading…' }) : t({ defaultMessage: 'Show more' })}
              </Button>
            ) : null}
            {more === null && shown.length >= limit ? (
              <p className="muted">{t({ defaultMessage: 'Showing the latest {count, number} entries.' }, { count: limit })}</p>
            ) : null}
          </div>
        </>
      ) : null}
    </>
  )
}
