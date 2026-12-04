import { Button } from '@ui-sdk/react/button'
import { errorMessage } from '../api/index.ts'
import { useQuery } from '../query/index.ts'
import { StatusBadge } from '../ui/index.ts'
import { getMailHealth, healthLine, mailHealthKey } from './mailHealth.ts'
import { t } from '../i18n/index.ts'
import { wordsText } from '../servertexts/index.ts'

// How the mail server is doing: its service, name, certificate, reverse name, outgoing mail and spam lists.
// `version` names what the checks depend on (the settings), so a change checks again.
export function MailHealthList({ version }: { version: string }) {
  // Looks things up outside OwnMail: changes don't wait for it.
  const health = useQuery({ queryKey: [...mailHealthKey, version], queryFn: getMailHealth, meta: { slow: true } })
  if (health.status === 'pending') return <p className="muted">{t({ defaultMessage: 'Checking the mail server…' })}</p>
  if (health.status === 'error') {
    return <p className="muted">{t({ defaultMessage: "Couldn't check the mail server. {reason}" }, { reason: errorMessage(health.error) })}</p>
  }
  const host = health.data.mail_host

  return (
    <div className="mail-health">
      <div className="mail-health-head">
        <h3>{t({ defaultMessage: 'Checks' })}</h3>
        <Button pendingAnnouncement={t({ defaultMessage: 'Checking' })} onClick={() => health.refetch()}>
          {t({ defaultMessage: 'Check again' })}
        </Button>
      </div>
      <ul className="mail-health-list" aria-label={t({ defaultMessage: 'How the mail server is doing' })}>
        {health.data.checks.map((check) => {
          const line = healthLine(check, host)
          return (
            <li key={check.id} className="mail-health-item">
              <div className="mail-health-row">
                <span className="mail-health-title">{line.title}</span>
                <StatusBadge tone={line.tone}>{line.badge}</StatusBadge>
              </div>
              {line.hint ? <p className="muted">{line.hint}</p> : null}
              {check.detail && check.state !== 'ok' && !line.ownDetail ? <p className="muted">{wordsText(check.detail_words, check.detail)}</p> : null}
            </li>
          )
        })}
      </ul>
    </div>
  )
}
