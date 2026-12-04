import { Button } from '@ui-sdk/react/button'
import { toast } from '@ui-sdk/react/toast'
import { errorMessage } from '../../shared/api/index.ts'
import { formatDateTime } from '../../shared/format/index.ts'
import { useMutation, useQuery, useQueryClient } from '../../shared/query/index.ts'
import { ErrorState, LoadingState, Section, StatusBadge } from '../../shared/ui/index.ts'
import { getMailDeliverability, startDeliverabilityCheck } from './api.ts'
import { mailKeys } from './queries.ts'
import { checkLabel, checkOutcome, deliverabilitySummary } from './rules.ts'
import type { MailDomain } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

// DeliverabilitySection sends a test message from the domain to a checking service, which answers automatically;
// the answer tells whether receivers can tell the domain's mail is genuine. While waiting, it asks again every
// ten seconds.
export function DeliverabilitySection({ mail }: { mail: MailDomain }) {
  const queryClient = useQueryClient()
  const key = mailKeys.deliverability(mail.domain)
  const check = useQuery({
    queryKey: key,
    queryFn: () => getMailDeliverability(mail.domain),
    enabled: mail.active,
    refetchInterval: (query) => (query.state.data?.state === 'waiting' ? 10_000 : false),
  })
  const start = useMutation({ mutationFn: () => startDeliverabilityCheck(mail.domain) })

  async function send() {
    try {
      const next = await start.mutateAsync()
      queryClient.setQueryData(key, next)
      toast.success(t({ defaultMessage: 'Sent a test message to {sent_to}. The answer appears here.' }, { sent_to: next.sent_to }))
    } catch (error) {
      toast.error(errorMessage(error))
    }
  }

  return (
    <Section
      title={t({ defaultMessage: 'Delivery check' })}
      description={t({ defaultMessage: 'Sends a test message from this domain to a checking service, which answers automatically: whether receivers can tell the message is genuine, and whether it looks like spam.' })}
    >
      {!mail.active ? (
        <p className="muted">{t({ defaultMessage: 'Available once the domain receives mail here.' })}</p>
      ) : check.status === 'pending' ? (
        <LoadingState label={t({ defaultMessage: 'Loading the last check…' })} />
      ) : check.status === 'error' ? (
        <ErrorState title={t({ defaultMessage: 'The last check could not be loaded' })} message={errorMessage(check.error)} onRetry={() => check.refetch()} />
      ) : (
        <CheckResult data={check.data} />
      )}
      {mail.active ? (
        <div className="form-actions mail-check-actions">
          <Button
            data-variant={check.data?.state === 'none' ? 'solid' : undefined}
            disabled={check.data?.state === 'waiting'}
            pendingAnnouncement={t({ defaultMessage: 'Sending' })}
            onClick={() => void send()}
          >
            {t({ defaultMessage: 'Send a test message' })}
          </Button>
          {check.data ? <span className="muted">{t({ defaultMessage: 'Goes to {service}' }, { service: check.data.service })}</span> : null}
        </div>
      ) : null}
    </Section>
  )
}

function CheckResult({ data }: { data: Awaited<ReturnType<typeof getMailDeliverability>> }) {
  const summary = deliverabilitySummary(data)
  return (
    <div className="mail-tls-reports">
      <p>
        <StatusBadge tone={summary.tone}>{summary.label}</StatusBadge> {summary.text}
      </p>
      {data.started ? (
        <p className="mail-tls-reports-hint">
          {data.answered
            ? t({ defaultMessage: 'Sent {when} from {sender} to {to}; answered {answered}.' }, { when: formatDateTime(data.started), sender: data.sender, to: data.sent_to, answered: formatDateTime(data.answered) })
            : t({ defaultMessage: 'Sent {when} from {sender} to {to}.' }, { when: formatDateTime(data.started), sender: data.sender, to: data.sent_to })}
        </p>
      ) : null}
      {data.results.length > 0 ? (
        <ul className="mail-check-results" aria-label={t({ defaultMessage: 'Results of the check' })}>
          {data.results.map((result) => {
            const outcome = checkOutcome(result)
            return (
              <li key={result.name}>
                <span>{checkLabel(result.name)}</span>
                <StatusBadge tone={outcome.tone}>{outcome.label}</StatusBadge>
              </li>
            )
          })}
        </ul>
      ) : null}
      {data.text ? (
        <details className="mail-check-answer">
          <summary>{t({ defaultMessage: 'The full answer' })}</summary>
          <pre>{data.text}</pre>
        </details>
      ) : null}
    </div>
  )
}
