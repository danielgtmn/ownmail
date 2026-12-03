import { Button } from '@ui-sdk/react/button'
import { useState, type ReactNode } from 'react'
import { getBackups } from '../../modules/backups/api.ts'
import { listActivity } from '../../modules/activity/api.ts'
import { activityLink, splitAtTarget } from '../../modules/activity/links.ts'
import { describeActivity, describeActor } from '../../modules/activity/sentences.ts'
import type { Activity } from '../../modules/activity/types.ts'
import { listMailDomains } from '../../modules/mail/api.ts'
import { mailboxHref } from '../../modules/mail/links.ts'
import { mailKeys } from '../../modules/mail/queries.ts'
import type { Mailbox } from '../../modules/mail/types.ts'
import { formatBytes } from '../../modules/mail/rules.ts'
import { getServiceStatus, serviceStatusKey } from '../../modules/status/api.ts'
import { errorMessage } from '../../shared/api/index.ts'
import { AREA } from '../../shared/areas/index.ts'
import { formatDate, formatDateTime, isoTimestamp } from '../../shared/format/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useQuery, type UseQueryResult } from '../../shared/query/index.ts'
import { hrefFor } from '../../shared/routing/index.ts'
import { useSession } from '../../shared/session/index.ts'
import { getMailHealth, mailHealthKey, settingsQuery } from '../../shared/settings/index.ts'
import { ErrorState, PageHeader, Section, StatusBadge } from '../../shared/ui/index.ts'
import { activityKey, allMailboxesKey, backupsKey, listAllMailboxes } from './api.ts'
import {
  attention,
  backupPlaces,
  daysUntil,
  domainCounts,
  domainsDetail,
  firstSteps,
  healthVersion,
  lastBackup,
  relativeTime,
  share,
  showFirstSteps,
  stepsProgress,
  storage,
  type Attention,
  type Step,
} from './start.ts'
import './start.css'

const RECENT = 5

// ---- first steps ----

function Mark({ done }: { done: boolean }) {
  return (
    <span className="start-step-mark" data-done={done ? '' : undefined} aria-hidden="true">
      {done ? (
        <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3">
          <path d="M5 12.5l4.5 4.5L19 7.5" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      ) : null}
    </span>
  )
}

function FirstSteps({ steps }: { steps: Step[] }) {
  const next = steps.find((step) => !step.done)
  return (
    <Section title="First steps" description={stepsProgress(steps)}>
      <ol className="start-steps" aria-label="First steps">
        {steps.map((step) => (
          <li key={step.id} className="start-step" data-done={step.done ? '' : undefined} data-next={step === next ? '' : undefined}>
            <Mark done={step.done} />
            {step.done ? (
              <span className="start-step-label">
                {step.label}
                <span className="visually-hidden"> (done)</span>
              </span>
            ) : (
              <a className="start-step-label" href={step.href}>
                {step.label}
              </a>
            )}
          </li>
        ))}
      </ol>
    </Section>
  )
}

// ---- needs attention ----

type Unchecked = { what: string; retry: () => Promise<unknown> }

function NeedsAttention({ items, unchecked }: { items: Attention[]; unchecked: Unchecked[] }) {
  if (items.length === 0 && unchecked.length === 0) return null
  return (
    <Section title="Needs attention">
      <ul className="start-attention" aria-label="Needs attention">
        {items.map((item) => (
          <li key={item.id} className="start-attention-item" data-severity={item.severity}>
            <span className="start-attention-dot" aria-hidden="true" />
            <div className="start-attention-text">
              <p className="start-attention-title">{item.title}</p>
              {item.detail ? <p className="muted">{item.detail}</p> : null}
            </div>
            <Button render={<a href={item.action.href} />}>{item.action.label}</Button>
          </li>
        ))}
        {unchecked.length > 0 ? (
          <li className="start-attention-item" data-severity="unknown">
            <span className="start-attention-dot" aria-hidden="true" />
            <div className="start-attention-text">
              <p className="start-attention-title">Couldn't check {list(unchecked.map((source) => source.what))}.</p>
              <p className="muted">Something may need a look there.</p>
            </div>
            <Button pendingAnnouncement="Checking" onClick={() => Promise.all(unchecked.map((source) => source.retry()))}>
              Try again
            </Button>
          </li>
        ) : null}
      </ul>
    </Section>
  )
}

function list(values: string[]): string {
  if (values.length <= 1) return values.join('')
  return `${values.slice(0, -1).join(', ')} and ${values[values.length - 1]}`
}

// ---- at a glance ----

type TileProps = {
  label: string
  href?: string
  query: Pick<UseQueryResult, 'status'>
  value: () => ReactNode
  detail?: () => ReactNode
}

// One number. While its data loads it shows a placeholder; when that fails, only this tile says so.
function Tile({ label, href, query, value, detail }: TileProps) {
  const body = (
    <>
      <span className="start-tile-label">{label}</span>
      {query.status === 'success' ? (
        <>
          <span className="start-tile-value">{value()}</span>
          {detail ? <span className="start-tile-detail">{detail()}</span> : null}
        </>
      ) : query.status === 'error' ? (
        <>
          <span className="start-tile-value" aria-hidden="true">
            —
          </span>
          <span className="start-tile-detail">Couldn't load</span>
        </>
      ) : (
        <>
          <span className="start-tile-value start-tile-pending" aria-hidden="true" />
          <span className="visually-hidden">Loading</span>
        </>
      )}
    </>
  )
  return <li>{href ? <a className="start-tile" href={href}>{body}</a> : <div className="start-tile">{body}</div>}</li>
}

// ---- recent activity ----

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

function RecentActivity({ now }: { now: Date }) {
  const entries = useQuery({ queryKey: activityKey(RECENT), queryFn: () => listActivity(RECENT) })
  return (
    <Section
      title="Recent activity"
      actions={
        <a className="start-more" href={hrefFor('activity')}>
          Show all
        </a>
      }
    >
      {entries.status === 'pending' ? <p className="muted">Loading…</p> : null}
      {entries.status === 'error' ? (
        <ErrorState title="Couldn't load the activity" message={errorMessage(entries.error)} onRetry={() => entries.refetch()} />
      ) : null}
      {entries.status === 'success' && entries.data.length === 0 ? (
        <p className="muted">Nothing yet. Changes made here and events of the mail server show up here.</p>
      ) : null}
      {entries.status === 'success' && entries.data.length > 0 ? (
        <ul className="start-feed" aria-label={AREA.activity}>
          {entries.data.slice(0, RECENT).map((entry, index) => (
            <li key={`${index}:${entry.at}`}>
              <p className="start-feed-text">
                <Sentence entry={entry} />
              </p>
              <time className="muted start-feed-time" dateTime={isoTimestamp(entry.at)} title={formatDateTime(entry.at)}>
                {relativeTime(entry.at, now)}
              </time>
            </li>
          ))}
        </ul>
      ) : null}
    </Section>
  )
}

// ---- the page ----

// An administrator of the whole server sees the server; one of some domains sees only their domains.
export function StartPage() {
  const { admin } = useSession()
  return admin.all_domains ? <ServerStartPage /> : <DomainsStartPage />
}

function DomainsStartPage() {
  usePageTitle('Overview')
  const domains = useQuery({ queryKey: mailKeys.domains, queryFn: listMailDomains })
  const mailboxes = useQuery({ queryKey: allMailboxesKey, queryFn: listAllMailboxes })
  const [now] = useState(() => new Date())
  // Letting a blocked mailbox send again is for administrators of the whole server: the item leads to the
  // mailbox, which says so.
  const items = attention({ now, domains: domains.data, mailboxes: mailboxes.data, firstSteps: false }).map((item) =>
    item.action.label === 'Allow sending' ? { ...item, action: { ...item.action, label: 'Show mailbox' } } : item,
  )
  const unchecked: Unchecked[] = []
  if (domains.status === 'error') unchecked.push({ what: 'the domains', retry: () => domains.refetch() })
  if (mailboxes.status === 'error') unchecked.push({ what: 'the mailboxes', retry: () => mailboxes.refetch() })
  const counts = domainCounts(domains.data ?? [])
  const used = mailboxes.data ? storage(mailboxes.data) : null
  const checking = domains.status === 'pending' || mailboxes.status === 'pending'
  const overall =
    items.length > 0 ? (
      <StatusBadge tone="warning">{items.length === 1 ? '1 thing needs attention' : `${items.length} things need attention`}</StatusBadge>
    ) : checking ? (
      <StatusBadge tone="neutral">Checking…</StatusBadge>
    ) : unchecked.length > 0 ? (
      <StatusBadge tone="neutral">Not everything could be checked</StatusBadge>
    ) : (
      <StatusBadge tone="positive">Everything works</StatusBadge>
    )

  return (
    <>
      <PageHeader title="Overview" description="How the domains you manage are doing." actions={overall} />
      <NeedsAttention items={items} unchecked={unchecked} />
      <section className="start-glance" aria-labelledby="start-glance-title">
        <h2 id="start-glance-title" className="visually-hidden">
          At a glance
        </h2>
        <ul className="start-tiles">
          <Tile
            label="Domains"
            href={hrefFor('domains')}
            query={domains}
            value={() => counts.domains.toLocaleString('en')}
            detail={() => domainsDetail(counts)}
          />
          <Tile
            label="Mailboxes"
            href={hrefFor('domains')}
            query={domains}
            value={() => counts.mailboxes.toLocaleString('en')}
            detail={() => (used && used.blocked > 0 ? `${used.blocked} may not send` : null)}
          />
          <Tile
            label="Forwarding addresses"
            href={hrefFor('domains')}
            query={domains}
            value={() => counts.aliases.toLocaleString('en')}
          />
          <Tile
            label="Storage used"
            query={mailboxes}
            value={() => formatBytes(used?.used ?? 0)}
            detail={() => (used && used.largest[0] ? `Most: ${used.largest[0].address}` : null)}
          />
        </ul>
      </section>
      <div className="start-columns">
        <LargestMailboxes query={mailboxes} />
      </div>
    </>
  )
}

function ServerStartPage() {
  usePageTitle('Overview')
  const domains = useQuery({ queryKey: mailKeys.domains, queryFn: listMailDomains })
  const mailboxes = useQuery({ queryKey: allMailboxesKey, queryFn: listAllMailboxes })
  // The mail service's own report: changes don't wait for it.
  const status = useQuery({ queryKey: serviceStatusKey, queryFn: getServiceStatus, meta: { slow: true }, refetchInterval: 30_000 })
  const backups = useQuery({ queryKey: backupsKey, queryFn: getBackups })
  const settings = useQuery(settingsQuery)
  // Looked up the way other mail servers see it; shares its answer with Server status.
  const health = useQuery({
    queryKey: [...mailHealthKey, settings.data ? healthVersion(settings.data) : ''],
    queryFn: getMailHealth,
    meta: { slow: true },
    enabled: settings.status === 'success',
  })
  // Relative times count from when the page opened, moving on whenever the mail service's report loads again.
  const [opened] = useState(() => Date.now())
  const now = new Date(Math.max(opened, status.dataUpdatedAt))

  const domainList = domains.data ?? []
  const steps = firstSteps({ domains: domainList, backupPlaces: backups.data ? backupPlaces(backups.data).length : null })
  // Ticks off what exists, so it waits for the domains rather than showing a step as open.
  const stepsShown = domains.status === 'success' && showFirstSteps(steps)
  const items = attention({
    now,
    domains: domains.data,
    mailboxes: mailboxes.data,
    status: status.data,
    health: health.data,
    backups: backups.data,
    firstSteps: stepsShown,
  })

  const unchecked: Unchecked[] = []
  const failed = (query: UseQueryResult<unknown>, what: string) => {
    if (query.status === 'error') unchecked.push({ what, retry: () => query.refetch() })
  }
  failed(domains, 'the domains')
  failed(mailboxes, 'the mailboxes')
  failed(status, 'the mail service')
  failed(settings, "the server's checks")
  failed(health, "the server's checks")
  failed(backups, 'the backups')
  const uniqueUnchecked = unchecked.filter((source, index) => unchecked.findIndex((other) => other.what === source.what) === index)
  const checking = [domains, mailboxes, status, backups, settings, health].some((query) => query.status === 'pending')

  const counts = domainCounts(domainList)
  const used = mailboxes.data ? storage(mailboxes.data) : null
  const backup = backups.data ? lastBackup(backups.data) : null
  const certDays = status.data ? daysUntil(status.data.certificate_expires, now) : null
  const host = settings.data?.mail_host || status.data?.mail_host || ''

  const overall = stepsShown ? null : items.length > 0 ? (
    <StatusBadge tone="warning">{items.length === 1 ? '1 thing needs attention' : `${items.length} things need attention`}</StatusBadge>
  ) : checking ? (
    <StatusBadge tone="neutral">Checking…</StatusBadge>
  ) : uniqueUnchecked.length > 0 ? (
    <StatusBadge tone="neutral">Not everything could be checked</StatusBadge>
  ) : (
    <StatusBadge tone="positive">Everything works</StatusBadge>
  )

  return (
    <>
      <PageHeader
        title="Overview"
        description={host ? `How the mail server ${host} is doing.` : 'How the mail server is doing.'}
        actions={overall}
      />
      {stepsShown ? <FirstSteps steps={steps} /> : null}
      <NeedsAttention items={items} unchecked={uniqueUnchecked} />

      <section className="start-glance" aria-labelledby="start-glance-title">
        <h2 id="start-glance-title" className="visually-hidden">
          At a glance
        </h2>
        <ul className="start-tiles">
          <Tile
            label="Domains"
            href={hrefFor('domains')}
            query={domains}
            value={() => counts.domains.toLocaleString('en')}
            detail={() => domainsDetail(counts)}
          />
          <Tile
            label="Mailboxes"
            href={hrefFor('domains')}
            query={domains}
            value={() => counts.mailboxes.toLocaleString('en')}
            detail={() => (used && used.blocked > 0 ? `${used.blocked} may not send` : null)}
          />
          <Tile
            label="Forwarding addresses"
            href={hrefFor('domains')}
            query={domains}
            value={() => counts.aliases.toLocaleString('en')}
          />
          <Tile
            label="Storage used"
            query={mailboxes}
            value={() => formatBytes(used?.used ?? 0)}
            detail={() => (used && used.largest[0] ? `Most: ${used.largest[0].address}` : null)}
          />
          <Tile
            label="Waiting to be sent"
            href={hrefFor('status')}
            query={status}
            value={() => (status.data?.queue_length ?? 0).toLocaleString('en')}
            detail={() => (status.data?.queue_length ? 'Tried again by itself' : 'Nothing waiting')}
          />
          <Tile
            label="Last backup"
            href={hrefFor('backups')}
            query={backups}
            value={() => (backup ? relativeTime(backup.at, now) : backups.data && backupPlaces(backups.data).length > 0 ? 'None yet' : 'Not set up')}
            detail={() => (backup ? backup.place : null)}
          />
          <Tile
            label="Certificate valid until"
            href={hrefFor('status')}
            query={status}
            value={() => (status.data?.certificate_expires && certDays !== null ? formatDate(status.data.certificate_expires) : '—')}
            detail={() => (certDays === null ? 'No certificate yet' : certDays < 0 ? 'Has run out' : `${certDays} ${certDays === 1 ? 'day' : 'days'} left`)}
          />
        </ul>
      </section>

      {/* Mail traffic (received, sent, turned away, junk over 24 hours and 7 days) slots in here once the
          server counts it; see the issue "Mail traffic numbers on the start page". */}

      <div className="start-columns">
        <LargestMailboxes query={mailboxes} />
        <RecentActivity now={now} />
      </div>
    </>
  )
}

function LargestMailboxes({ query }: { query: UseQueryResult<Mailbox[]> }) {
  const used = query.data ? storage(query.data) : null
  const largest = used?.largest ?? []
  const top = largest[0]?.usage?.used_bytes ?? 0
  return (
    <Section title="Largest mailboxes">
      {query.status === 'pending' ? <p className="muted">Loading…</p> : null}
      {query.status === 'error' ? (
        <ErrorState title="Couldn't load the mailboxes" message={errorMessage(query.error)} onRetry={() => query.refetch()} />
      ) : null}
      {query.status === 'success' && largest.length === 0 ? (
        <p className="muted">{query.data.length === 0 ? 'No mailboxes yet.' : 'No mail stored yet.'}</p>
      ) : null}
      {largest.length > 0 ? (
        <ul className="start-usage" aria-label="Largest mailboxes">
          {largest.map((mailbox) => {
            const bytes = mailbox.usage?.used_bytes ?? 0
            return (
              <li key={mailbox.id}>
                <a className="start-usage-name" href={mailboxHref(mailbox)}>
                  {mailbox.address}
                </a>
                <span className="start-usage-size">
                  {formatBytes(bytes)}
                  {mailbox.quota_bytes > 0 ? <span className="muted"> of {formatBytes(mailbox.quota_bytes)}</span> : null}
                </span>
                <span className="start-usage-bar" aria-hidden="true">
                  <span style={{ inlineSize: `${Math.max(2, share(bytes, top) * 100)}%` }} />
                </span>
              </li>
            )
          })}
        </ul>
      ) : null}
    </Section>
  )
}
