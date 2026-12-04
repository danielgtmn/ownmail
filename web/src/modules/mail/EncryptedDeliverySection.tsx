import { confirm } from '@ui-sdk/react/alert-dialog'
import { Field, FieldDescription, FieldLabel } from '@ui-sdk/react/field'
import { Switch, SwitchThumb } from '@ui-sdk/react/switch'
import { toast } from '@ui-sdk/react/toast'
import { useState } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { formatDateTime } from '../../shared/format/index.ts'
import { useMutation, useQuery } from '../../shared/query/index.ts'
import { ErrorState, LoadingState, Section, StatusBadge } from '../../shared/ui/index.ts'
import { getMailTLSReports, setMailDomainMTASTS } from './api.ts'
import { mailKeys } from './queries.ts'
import { tlsReportSummary, tlsResultText } from './rules.ts'
import type { MailDomain } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

// TLSReports shows what other mail servers reported about delivering to the domain encrypted: they send a
// report each day once the domain's record for it is in place.
function TLSReports({ domain }: { domain: string }) {
  const reports = useQuery({ queryKey: mailKeys.tlsReports(domain), queryFn: () => getMailTLSReports(domain) })
  if (reports.status === 'pending') return <LoadingState label={t({ defaultMessage: 'Loading the reports…' })} />
  if (reports.status === 'error') {
    return (
      <ErrorState
        title={t({ defaultMessage: 'The reports could not be loaded' })}
        message={errorMessage(reports.error)}
        onRetry={() => reports.refetch()}
      />
    )
  }
  const data = reports.data
  const summary = tlsReportSummary(data)
  return (
    <div className="mail-tls-reports">
      <h3>{t({ defaultMessage: 'What other servers reported' })}</h3>
      <p>
        <StatusBadge tone={summary.tone}>{summary.label}</StatusBadge> {summary.text}
      </p>
      {data.reports === 0 ? (
        <p className="mail-tls-reports-hint">
          {t({ defaultMessage: 'Servers send a report each day once the record for reports on encrypted delivery is in the DNS records.' })}
        </p>
      ) : (
        <p className="mail-tls-reports-hint">
          {data.last
            ? t({ defaultMessage: 'From {orgs}; the newest arrived {when}.' }, { orgs: data.orgs.join(', '), when: formatDateTime(data.last) })
            : t({ defaultMessage: 'From {orgs}.' }, { orgs: data.orgs.join(', ') })}
        </p>
      )}
      {data.failures.length > 0 ? (
        <ul className="mail-tls-failures" aria-label={t({ defaultMessage: 'Failed connections by cause' })}>
          {data.failures.map((failure) => (
            <li key={`${failure.result} ${failure.mx}`}>
              <strong>{tlsResultText(failure.result)}</strong>
              <span>
                {failure.mx
                  ? t(
                      { defaultMessage: '{count, plural, one {# connection} other {# connections}} to {mx}, reported by {orgs}' },
                      { count: failure.count, mx: failure.mx, orgs: failure.orgs.join(', ') },
                    )
                  : t({ defaultMessage: '{count, plural, one {# connection} other {# connections}}, reported by {orgs}' }, { count: failure.count, orgs: failure.orgs.join(', ') })}
              </span>
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  )
}

// EncryptedDeliverySection switches the domain's MTA-STS policy between testing and enforce: whether sending
// servers that follow it refuse to deliver mail that would not travel encrypted.
export function EncryptedDeliverySection({ mail }: { mail: MailDomain }) {
  const [busy, setBusy] = useState(false)
  const save = useMutation({ mutationFn: (mode: 'testing' | 'enforce') => setMailDomainMTASTS(mail.domain, mode) })
  const enforced = mail.mta_sts === 'enforce'

  async function change(next: boolean) {
    if (next) {
      const yes = await confirm({
        title: t({ defaultMessage: 'Require encryption for mail to {domain}?' }, { domain: mail.domain }),
        description:
          t({ defaultMessage: 'Servers that follow the policy will then refuse to deliver mail to this domain when they cannot connect encrypted to this server with a valid certificate. Switch it on once the two records are in place and mail arrives as it should. The record with the policy’s id changes: enter its new value.' }),
        confirmLabel: t({ defaultMessage: 'Require encryption' }),
        cancelLabel: t({ defaultMessage: 'Cancel' }),
      })
      if (!yes) return
    }
    setBusy(true)
    try {
      await save.mutateAsync(next ? 'enforce' : 'testing')
      toast.success(
        next
          ? t({ defaultMessage: 'Senders now have to deliver mail to {domain} encrypted. Enter the new value of the _mta-sts record.' }, { domain: mail.domain })
          : t({ defaultMessage: 'Senders only report problems with encryption for {domain} now. Enter the new value of the _mta-sts record.' }, { domain: mail.domain }),
      )
    } catch (error) {
      toast.error(errorMessage(error))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Section title={t({ defaultMessage: 'Encrypted delivery' })}>
      <Field className="mail-apps-switch">
        <Switch checked={enforced} disabled={busy || !mail.active} onCheckedChange={(next) => void change(next === true)}>
          <SwitchThumb />
        </Switch>
        <div className="choice-text">
          <FieldLabel>{t({ defaultMessage: 'Senders must deliver mail to this domain encrypted' })}</FieldLabel>
          <FieldDescription>
            {t({ defaultMessage: 'With the two records for encrypted delivery in the DNS records, sending servers learn that mail for this domain goes only to this server, encrypted. While this is off they only report problems; when it is on they refuse to deliver without encryption, so nobody in between can read or redirect the mail. Their reports appear below.' })}
          </FieldDescription>
        </div>
      </Field>
      {mail.active ? <TLSReports domain={mail.domain} /> : null}
    </Section>
  )
}
