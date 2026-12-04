import { Button } from '@ui-sdk/react/button'
import { useId } from 'react'
import { useQuery } from '../../shared/query/index.ts'
import { copyText, LoadingState } from '../../shared/ui/index.ts'
import { appleProfileHref, getMailStatus } from './api.ts'
import { goBack, mailboxHref } from './links.ts'
import { MailboxFormPage } from './MailboxFormPage.tsx'
import { mailKeys } from './queries.ts'
import { clientRows } from './rules.ts'
import type { MailClientSettings, Mailbox } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

// The settings a mail program asks for, each with a Copy button where there is something to copy.
export function ClientSettingsList({ client, address }: { client: MailClientSettings; address?: string }) {
  return (
    <dl className="mail-client">
      {clientRows(client, address).map((row) => (
        <div key={row.label}>
          <dt>{row.label}</dt>
          <dd>
            {row.copy ? <code>{row.value}</code> : <span>{row.value}</span>}
            {row.copy ? (
              <Button className="copy-button" onClick={() => copyText(row.value)}>
                {t({ defaultMessage: 'Copy' })}<span className="visually-hidden"> {row.copy}</span>
              </Button>
            ) : null}
          </dd>
        </div>
      ))}
    </dl>
  )
}

export function ConnectSteps({ mailbox, active, onDone }: { mailbox: Mailbox; active: boolean; onDone?: () => void }) {
  const appleId = useId()
  const otherId = useId()
  // The mail service's own state: changes don't wait for it.
  const status = useQuery({ queryKey: mailKeys.status, queryFn: getMailStatus, meta: { slow: true } })
  if (status.status === 'pending') return <LoadingState label={t({ defaultMessage: 'Loading the settings…' })} />
  const client = status.status === 'success' ? status.data.client : null
  return (
    <div className="form mail-connect">
      {active ? null : (
        <p className="notice">{t({ defaultMessage: 'Works once {domain} receives mail here. You can set up the device already.' }, { domain: mailbox.domain })}</p>
      )}
      {client && !client.server ? (
        <p className="notice">{t({ defaultMessage: "Devices can't connect yet: the mail server has no name." })}</p>
      ) : null}
      <section className="mail-connect-step" aria-labelledby={appleId}>
        <h2 id={appleId}>{t({ defaultMessage: 'iPhone, iPad or Mac' })}</h2>
        <p className="muted">{t({ defaultMessage: "Open the file on the device and install it. It asks for the mailbox's password." })}</p>
        <div>
          <Button render={<a className="mail-download" href={appleProfileHref(mailbox.id)} download />}>
            {t({ defaultMessage: 'Download setup' })}<span className="visually-hidden"> {t({ defaultMessage: 'for {address}', description: 'Hidden words after a button label, for screen readers' }, { address: mailbox.address })}</span>
          </Button>
        </div>
      </section>
      <section className="mail-connect-step" aria-labelledby={otherId}>
        <h2 id={otherId}>{t({ defaultMessage: 'Other phones and mail programs' })}</h2>
        <p className="muted">
          {t({ defaultMessage: 'Most set themselves up from the address and password. If one asks for more, enter these.' })}
        </p>
        {client?.server ? <ClientSettingsList client={client} address={mailbox.address} /> : null}
      </section>
      {mailbox.app_passwords_only ? (
        <p className="muted">
          {t({ defaultMessage: 'This mailbox signs in with app passwords only: create one per device under App passwords on its page.' })}
        </p>
      ) : null}
      {onDone ? (
        <div className="form-actions">
          <Button data-variant="solid" onClick={onDone}>
            {t({ defaultMessage: 'Done' })}
          </Button>
        </div>
      ) : null}
    </div>
  )
}

// #/domains/<domain>/mailboxes/<local part>/connect: setting up a phone or mail program, step by step.
// created: opened right after the mailbox was created, so the page says it is ready.
export function ConnectPage({ domain, localPart, created }: { domain: string; localPart: string; created: boolean }) {
  return (
    <MailboxFormPage
      domain={domain}
      localPart={localPart}
      title={(mailbox) => (created ? t({ defaultMessage: '{address} is ready' }, { address: mailbox.address }) : t({ defaultMessage: 'Connect a device' }))}
      description={(mailbox) =>
        created
          ? t({ defaultMessage: 'Next, connect a phone or mail program to read and send its mail.' })
          : t({ defaultMessage: 'Read and send the mail of {address} on a phone or in a mail program.' }, { address: mailbox.address })
      }
    >
      {({ mailbox, mail }) => (
        <ConnectSteps mailbox={mailbox} active={mail.active} onDone={() => goBack(mailboxHref(mailbox))} />
      )}
    </MailboxFormPage>
  )
}
