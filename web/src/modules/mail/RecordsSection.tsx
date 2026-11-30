import { Button } from '@ui-sdk/react/button'
import { errorMessage } from '../../shared/api/index.ts'
import { useQuery } from '../../shared/query/index.ts'
import { healthLine } from '../../shared/settings/index.ts'
import { copyText, ErrorState, LoadingState, Section, StatusBadge } from '../../shared/ui/index.ts'
import { getMailRecords } from './api.ts'
import { mailKeys } from './queries.ts'
import {
  cacheTimeText,
  recommendedOpen,
  recordName,
  recordPurpose,
  recordStatus,
  recordsNeedWork,
} from './rules.ts'
import type { MailRecord, MailRecords } from './types.ts'

function CopyButton({ text, what }: { text: string; what: string }) {
  return (
    <Button className="copy-button" onClick={() => copyText(text)}>
      Copy<span className="visually-hidden"> {what}</span>
    </Button>
  )
}

function RecordRow({ record }: { record: MailRecord }) {
  const status = recordStatus(record.status, record.optional)
  const name = recordName(record)
  const showFound = record.status !== 'ok' && record.found.length > 0
  return (
    <li className="mail-record" data-status={record.status}>
      <div className="mail-record-head">
        <span className="mail-record-purpose">
          <span className="mail-record-type">{record.type}</span>
          <span>{recordPurpose(record.kind)}</span>
        </span>
        <StatusBadge tone={status.tone}>{status.label}</StatusBadge>
      </div>
      <dl>
        <div>
          <dt>Name</dt>
          <dd>
            <code>{name}</code>
            {record.fqdn && record.fqdn !== name ? <span className="muted mail-record-fqdn">{record.fqdn}</span> : null}
            <CopyButton text={name} what={`the name of the ${record.type} record`} />
          </dd>
        </div>
        <div>
          <dt>Value</dt>
          <dd>
            {record.want ? (
              <>
                <code>{record.want}</code>
                <CopyButton text={record.want} what={`the value of the ${record.type} record`} />
              </>
            ) : (
              <span className="muted">Nothing to enter</span>
            )}
          </dd>
        </div>
        <div>
          <dt>Cache time</dt>
          <dd>
            <span>{cacheTimeText(record.ttl)}</span>
          </dd>
        </div>
        {showFound ? (
          <div className="mail-record-found">
            <dt>Found now</dt>
            <dd>
              {record.found.map((value) => (
                <code key={value}>{value}</code>
              ))}
            </dd>
          </div>
        ) : null}
      </dl>
      {record.note ? <p className="muted mail-record-note">{record.note}</p> : null}
    </li>
  )
}

function Summary({ data, domain }: { data: MailRecords; domain: string }) {
  const open = recordsNeedWork(data.records)
  const recommended = recommendedOpen(data.records)
  if (open === 0 && recommended === 0) return <p className="notice">All records are in place.</p>
  if (open === 0) {
    return (
      <p>
        Mail works. {recommended === 1 ? 'One recommended record is' : `${recommended} recommended records are`} still
        missing: with {recommended === 1 ? 'it' : 'them'}, mail programs set themselves up with just the address and
        password.
      </p>
    )
  }
  return (
    <p>
      Enter {open === 1 ? 'this record' : `these ${open} records`} where the DNS of {domain} is managed, usually at the
      company you registered the domain with. Changes can take a while to show up everywhere.
    </p>
  )
}

export function RecordsSection({ domain }: { domain: string }) {
  // Looked up in DNS: changes don't wait for it.
  const records = useQuery({
    queryKey: mailKeys.records(domain),
    queryFn: () => getMailRecords(domain),
    meta: { slow: true },
  })
  const data = records.status === 'success' ? records.data : null
  const ptr = data ? healthLine(data.ptr, data.mail_host) : null

  return (
    <>
      <Section
        title="DNS records"
        description="These send mail for the domain to this server and let other mail servers trust the mail it sends. They are checked every time this page opens."
        actions={
          <Button pendingAnnouncement="Checking" onClick={() => records.refetch()}>
            Check again
          </Button>
        }
      >
        {records.status === 'pending' ? <LoadingState label="Checking the records…" /> : null}
        {records.status === 'error' ? (
          <ErrorState title="Couldn't check the records" message={errorMessage(records.error)} onRetry={() => records.refetch()} />
        ) : null}
        {data ? (
          <div className="mail-records">
            <Summary data={data} domain={domain} />
            <ul className="mail-record-list" aria-label={`Records of ${domain}`}>
              {data.records.map((record) => (
                <RecordRow key={`${record.kind}:${record.type}:${record.name}`} record={record} />
              ))}
            </ul>
          </div>
        ) : null}
      </Section>
      {ptr ? (
        <Section
          title="Reverse name of the server"
          description="Only your hosting provider can set this, not your DNS provider. Many mail servers turn mail away without it."
        >
          <div className="mail-ptr">
            <div className="mail-health-row">
              <span>{ptr.title}</span>
              <StatusBadge tone={ptr.tone}>{ptr.badge}</StatusBadge>
            </div>
            {ptr.hint ? <p className="muted">{ptr.hint}</p> : null}
            {data && data.ptr.detail && data.ptr.state !== 'ok' && !ptr.ownDetail ? <p className="muted">{data.ptr.detail}</p> : null}
          </div>
        </Section>
      ) : null}
    </>
  )
}
