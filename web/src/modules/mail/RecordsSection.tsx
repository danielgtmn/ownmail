import { Button } from '@ui-sdk/react/button'
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from '@ui-sdk/react/collapsible'
import { errorMessage } from '../../shared/api/index.ts'
import { useQuery } from '../../shared/query/index.ts'
import { healthLine } from '../../shared/settings/index.ts'
import { ChevronDownIcon, copyText, ErrorState, LoadingState, Section, StatusBadge } from '../../shared/ui/index.ts'
import { getMailRecords } from './api.ts'
import { mailKeys } from './queries.ts'
import {
  cacheTimeText,
  isSetupRecord,
  recommendedOpen,
  recordName,
  recordPurpose,
  recordStatus,
  recordsNeedWork,
  setupProgress,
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
    <li className="mail-record" data-status={record.status} data-optional={record.optional || undefined}>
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

function recordKey(record: MailRecord): string {
  return `${record.kind}:${record.type}:${record.name}`
}

// The names programs look up to set themselves up: closed, since mail works without them.
function SetupRecords({ records, domain }: { records: MailRecord[]; domain: string }) {
  if (records.length === 0) return null
  const progress = setupProgress(records)
  return (
    <Collapsible className="mail-setup-records">
      <CollapsibleTrigger>
        <span className="mail-setup-text">
          <span className="mail-setup-title">For setting up mail programs</span>
          <span className="muted">
            Optional. Mail works without these; with them, mail, calendar and contacts programs set themselves up with
            just the address and password.
          </span>
        </span>
        <StatusBadge tone={progress.tone}>{progress.label}</StatusBadge>
        <ChevronDownIcon />
      </CollapsibleTrigger>
      <CollapsiblePanel>
        <ul className="mail-record-list" aria-label={`Records of ${domain} for setting up mail programs`}>
          {records.map((record) => (
            <RecordRow key={recordKey(record)} record={record} />
          ))}
        </ul>
      </CollapsiblePanel>
    </Collapsible>
  )
}

function Summary({ data, domain }: { data: MailRecords; domain: string }) {
  const open = recordsNeedWork(data.records)
  const recommended = recommendedOpen(data.records)
  if (open === 0 && recommended === 0) return <p className="notice">All records are in place.</p>
  if (open === 0) {
    return (
      <p>
        Mail works. {recommended === 1 ? 'One optional record' : `${recommended} optional records`} for setting up mail
        programs {recommended === 1 ? 'is' : 'are'} not in place yet.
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

// Every record that needs a change at once, for an AI assistant or a provider that imports a zone file.
export function CopyAll({ data }: { data: MailRecords }) {
  if (!data.agent_instructions && !data.zone_file) return null
  return (
    <div className="mail-records-copy">
      <div className="mail-records-copy-actions">
        {data.agent_instructions ? (
          <Button onClick={() => copyText(data.agent_instructions)}>Copy for an AI assistant</Button>
        ) : null}
        {data.zone_file ? <Button onClick={() => copyText(data.zone_file)}>Copy as zone file</Button> : null}
      </div>
      <p className="muted">
        Both hold only the records that are missing or different. The first is a step-by-step instruction for an AI
        assistant that can change your domain's records. Careful with the zone file: some DNS providers replace every
        existing record when one is imported. Import it only where it is added to the records already there.
      </p>
    </div>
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
            <CopyAll data={data} />
            <ul className="mail-record-list" aria-label={`Records of ${domain} that mail needs`}>
              {data.records
                .filter((record) => !isSetupRecord(record))
                .map((record) => (
                  <RecordRow key={recordKey(record)} record={record} />
                ))}
            </ul>
            <SetupRecords records={data.records.filter(isSetupRecord)} domain={domain} />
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
