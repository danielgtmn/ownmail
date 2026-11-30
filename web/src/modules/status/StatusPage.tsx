import { Button } from '@ui-sdk/react/button'
import { errorMessage } from '../../shared/api/index.ts'
import { AREA } from '../../shared/areas/index.ts'
import { formatDate } from '../../shared/format/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useQuery } from '../../shared/query/index.ts'
import { MailHealthList, settingsQuery } from '../../shared/settings/index.ts'
import { ErrorState, LoadingState, PageHeader, Section, StatusBadge } from '../../shared/ui/index.ts'
import { getServiceStatus, listenerName, serviceStatusKey, type ServiceStatus } from './api.ts'

function serviceState(status: ServiceStatus): { tone: 'positive' | 'warning' | 'neutral'; label: string; sentence: string } {
  if (!status.service_set_up) {
    return { tone: 'neutral', label: 'Not running', sentence: 'This server runs without its mail service.' }
  }
  if (!status.reachable) {
    return { tone: 'warning', label: "Can't be reached", sentence: "The mail service doesn't answer. No mail is received or sent until it does." }
  }
  if (!status.in_sync) {
    return { tone: 'warning', label: 'Catching up', sentence: 'The mail service hasn’t taken over the latest changes yet. It keeps trying.' }
  }
  return { tone: 'positive', label: 'Running', sentence: 'The mail service runs with the latest changes.' }
}

function ServiceSection() {
  // The mail service's own state: changes don't wait for it.
  const status = useQuery({ queryKey: serviceStatusKey, queryFn: getServiceStatus, meta: { slow: true }, refetchInterval: 30_000 })
  if (status.status === 'pending') return <LoadingState label="Asking the mail service…" />
  if (status.status === 'error') {
    return <ErrorState title="Couldn't ask the mail service" message={errorMessage(status.error)} onRetry={() => status.refetch()} />
  }
  const data = status.data
  const state = serviceState(data)
  return (
    <Section
      title="Mail service"
      actions={
        <Button pendingAnnouncement="Asking" onClick={() => status.refetch()}>
          Ask again
        </Button>
      }
    >
      <div className="status-grid">
        <div className="status-tile">
          <span className="status-tile-label">State</span>
          <StatusBadge tone={state.tone}>{state.label}</StatusBadge>
        </div>
        <div className="status-tile">
          <span className="status-tile-label">Waiting to be sent</span>
          <span className="status-tile-value">{data.queue_length.toLocaleString('en')}</span>
        </div>
        <div className="status-tile">
          <span className="status-tile-label">Certificate valid until</span>
          <span className="status-tile-value">{data.certificate_expires ? formatDate(data.certificate_expires) : '—'}</span>
        </div>
        <div className="status-tile">
          <span className="status-tile-label">Name</span>
          <span className="status-tile-value status-tile-mono">{data.mail_host || 'Not set'}</span>
        </div>
      </div>
      <p className="muted status-sentence">{state.sentence}</p>
      {data.problem ? <p className="notice">{data.problem}</p> : null}
      {data.listeners.length > 0 ? (
        <ul className="status-listeners" aria-label="Connections the mail server accepts">
          {data.listeners.map((listener) => (
            <li key={listener.name}>
              <span className="status-listener-dot" data-on={listener.listening ? '' : undefined} aria-hidden="true" />
              <span className="status-listener-name">{listenerName(listener.name)}</span>
              <code className="muted">{listener.address}</code>
              {listener.listening ? (
                <span className="visually-hidden">, accepting connections</span>
              ) : (
                <span className="status-listener-error">{listener.error || 'Not accepting connections'}</span>
              )}
            </li>
          ))}
        </ul>
      ) : null}
    </Section>
  )
}

export function StatusPage() {
  const settings = useQuery(settingsQuery)
  usePageTitle(AREA.status)
  const version = settings.data
    ? `${settings.data.mail_host}|${settings.data.postmaster_address}|${settings.data.mail_blocklists.join(',')}`
    : ''
  return (
    <>
      <PageHeader title={AREA.status} description="Whether the mail server runs, and what other mail servers see of it." />
      <ServiceSection />
      <Section title="How the mail server is doing" description="Looked up the way other mail servers see it.">
        {settings.status === 'pending' ? <LoadingState label="Loading…" /> : <MailHealthList version={version} />}
      </Section>
    </>
  )
}
