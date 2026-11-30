import { Button } from '@ui-sdk/react/button'
import { Meter, MeterIndicator, MeterTrack } from '@ui-sdk/react/meter'
import { toast } from '@ui-sdk/react/toast'
import { useState } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { AREA } from '../../shared/areas/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useQuery } from '../../shared/query/index.ts'
import { hrefFor, navigate } from '../../shared/routing/index.ts'
import {
  ArrowLeftIcon,
  EmptyState,
  ErrorState,
  LoadingState,
  PageHeader,
  RowActions,
  Section,
  StatusBadge,
  type MoreAction,
} from '../../shared/ui/index.ts'
import { mayUseAI } from './aiAccess.ts'
import { appleProfileHref, getMailDomain, listMailboxes } from './api.ts'
import { MailboxAISwitch } from './MailboxAISwitch.tsx'
import { MailboxAppPasswords } from './MailboxAppPasswords.tsx'
import { MailboxBackupSwitch } from './MailboxBackupSwitch.tsx'
import { useMailboxActions, type MailboxActions } from './mailboxActions.tsx'
import { MailboxImports } from './MailboxImports.tsx'
import { MailboxRestore } from './MailboxRestore.tsx'
import { MailboxRulesPanel } from './MailboxRulesPanel.tsx'
import { PersonalAccessPanel, SharedAccessPanel } from './MailboxSharing.tsx'
import { mailKeys } from './queries.ts'
import { RestoreDialog } from './RestoreDialog.tsx'
import { accessFacts, bookingFacts, sendLimitsText, showsBackupSwitch, usageShare, usageText } from './rules.ts'
import type { MailDomain, Mailbox } from './types.ts'

function Overview({ mailbox, actions }: { mailbox: Mailbox; actions: MailboxActions }) {
  const share = usageShare(mailbox)
  const blocked = mailbox.usage?.blocked ?? false
  const personal = mailbox.kind === 'personal'
  const more: MoreAction[] = [
    { id: 'display-name', label: 'Display name', onSelect: () => actions.displayName(mailbox) },
    { id: 'limits', label: 'Limits', onSelect: () => actions.limits(mailbox) },
    ...(personal ? [] : [{ id: 'kind-personal', label: 'Make personal', onSelect: () => actions.makePersonal(mailbox) }]),
    ...(mailbox.kind !== 'shared' ? [{ id: 'kind-shared', label: 'Make shared', onSelect: () => actions.makeShared(mailbox) }] : []),
    ...(actions.offerResource && mailbox.kind !== 'resource'
      ? [{ id: 'kind-resource', label: 'Make a room or equipment', onSelect: () => actions.makeResource(mailbox) }]
      : []),
    { id: 'delete', label: 'Delete mailbox', destructive: true, onSelect: () => actions.remove(mailbox) },
  ]
  const facts = [
    sendLimitsText(mailbox),
    ...(personal && mailbox.app_passwords_only ? ['Mail programs sign in with app passwords only'] : []),
    ...bookingFacts(mailbox),
    ...accessFacts(mailbox),
  ]
  return (
    <Section
      title="Overview"
      actions={
        <RowActions subject={mailbox.address} more={more}>
          {blocked ? (
            <Button pendingAnnouncement="Allowing" onClick={() => actions.unblock(mailbox)}>
              Allow sending
            </Button>
          ) : null}
          {personal ? <Button onClick={() => actions.setPassword(mailbox)}>Set password</Button> : null}
          {mailbox.kind === 'resource' ? <Button onClick={() => actions.booking(mailbox)}>Booking rules</Button> : null}
        </RowActions>
      }
    >
      <div className="mailbox-overview">
        {blocked ? (
          <p className="notice mail-blocked">
            {mailbox.usage?.blocked_reason || 'The mail server stopped this mailbox from sending.'}
          </p>
        ) : null}
        <div className="mail-usage">
          {share !== null ? (
            <Meter value={Math.round(share * 100)} aria-label={`Storage used by ${mailbox.address}`}>
              <MeterTrack>
                <MeterIndicator />
              </MeterTrack>
            </Meter>
          ) : null}
          <span>{usageText(mailbox)}</span>
          {mailbox.usage ? (
            <span className="muted">· {mailbox.usage.messages.toLocaleString('en')} messages</span>
          ) : null}
        </div>
        <ul className="record-facts">
          {facts.map((fact) => (
            <li key={fact}>{fact}</li>
          ))}
        </ul>
      </div>
    </Section>
  )
}

function DevicesSection({ mailbox, actions }: { mailbox: Mailbox; actions: MailboxActions }) {
  return (
    <Section
      title="Devices and mail programs"
      description="Read and send the mail of this mailbox on a phone or in a mail program."
      actions={
        <>
          <Button render={<a href={appleProfileHref(mailbox.id)} download />}>Download setup for Apple devices</Button>
          <Button data-variant="solid" onClick={() => actions.connect(mailbox)}>
            Connect a device
          </Button>
        </>
      }
    >
      <h3 className="mailbox-subhead">App passwords</h3>
      <MailboxAppPasswords mailbox={mailbox} onCreate={actions.addAppPassword} />
    </Section>
  )
}

function MovingSection({ mailbox, actions, onSettled }: { mailbox: Mailbox; actions: MailboxActions; onSettled: () => void }) {
  return (
    <Section
      title="Moving mail"
      description="Copy mail from another mail server or a file into this mailbox, or download all of it."
      actions={
        <>
          <Button onClick={() => actions.importMail(mailbox)}>Import mail</Button>
          <Button onClick={() => actions.download(mailbox)}>Download all mail</Button>
        </>
      }
    >
      <MailboxImports
        target={mailbox}
        onChoose={(job) => actions.importMail(mailbox, job)}
        onSettled={onSettled}
      />
    </Section>
  )
}

// Leaving the mailbox out of backups, and bringing its mail back from one.
export function BackupsSection({ mailbox, onRestore, onSettled }: { mailbox: Mailbox; onRestore: () => void; onSettled: () => void }) {
  return (
    <Section
      title="Backups"
      description="Bring back the mail of this mailbox from a backup, into a new folder."
      actions={<Button onClick={onRestore}>Restore from backup</Button>}
    >
      {showsBackupSwitch(mailbox) ? (
        <MailboxBackupSwitch mailbox={mailbox} />
      ) : mailbox.backup_excluded ? null : (
        <p className="muted">
          The mail of this server isn't backed up anywhere yet. Set that up under{' '}
          <a className="inline-link" href={hrefFor('backups')}>
            {AREA.backups}
          </a>
          .
        </p>
      )}
      <MailboxRestore target={mailbox} onSettled={onSettled} />
    </Section>
  )
}

function MailboxContent({ mail, mailbox, onSettled }: { mail: MailDomain; mailbox: Mailbox; onSettled: () => void }) {
  const actions = useMailboxActions({ active: mail.active, onDeleted: () => navigate('domains', mail.domain) })
  const [restoreFor, setRestoreFor] = useState<Mailbox | null>(null)
  const personal = mailbox.kind === 'personal'
  return (
    <>
      <Overview mailbox={mailbox} actions={actions} />
      {personal ? <DevicesSection mailbox={mailbox} actions={actions} /> : null}
      <Section
        title={personal ? 'Sharing' : 'People with access'}
        description={
          personal
            ? 'Mailboxes this one can use, and who it is shared with. Only mailboxes of the same organisation can share.'
            : 'People of the organisation who use this mailbox with their own sign-in.'
        }
      >
        {personal ? <PersonalAccessPanel mailbox={mailbox} /> : <SharedAccessPanel mailbox={mailbox} />}
      </Section>
      <Section
        title="Out-of-office and forwarding"
        description="An automatic reply while the person is away, and passing mail on to another address."
      >
        <MailboxRulesPanel mailbox={mailbox} />
      </Section>
      <Section title="Connected programs" description="Programs with AI that read and write mail for the person.">
        <MailboxAISwitch mailbox={mailbox} domainAllowed={mayUseAI(mail)} />
      </Section>
      <MovingSection mailbox={mailbox} actions={actions} onSettled={onSettled} />
      <BackupsSection
        mailbox={mailbox}
        onRestore={() => setRestoreFor(mailbox)}
        onSettled={() => {
          actions.refreshImports(mailbox)
          onSettled()
        }}
      />
      {actions.dialogs}
      <RestoreDialog
        target={restoreFor}
        onClose={() => setRestoreFor(null)}
        onStarted={() => {
          const address = restoreFor?.address
          setRestoreFor(null)
          toast.success(`Restoring the mail of ${address} has started. It goes on if you leave this page.`)
        }}
      />
    </>
  )
}

export function MailboxPage({ domain, localPart }: { domain: string; localPart: string }) {
  const resource = useQuery({ queryKey: mailKeys.domain(domain), queryFn: () => getMailDomain(domain) })
  const mailboxes = useQuery({ queryKey: mailKeys.mailboxes(domain), queryFn: () => listMailboxes(domain) })
  const address = `${localPart}@${domain}`
  usePageTitle(address)

  const back = (
    <a className="inline-link" href={hrefFor('domains', domain)}>
      <ArrowLeftIcon />
      {domain}
    </a>
  )

  if (resource.status === 'pending' || mailboxes.status === 'pending') return <LoadingState label="Loading the mailbox…" />
  if (resource.status === 'error' || mailboxes.status === 'error') {
    const failed = resource.status === 'error' ? resource : mailboxes
    return (
      <ErrorState
        title="Couldn't load the mailbox"
        message={errorMessage(failed.error)}
        onRetry={() => {
          void resource.refetch()
          void mailboxes.refetch()
        }}
      />
    )
  }
  const mailbox = mailboxes.data.find((candidate) => candidate.local_part === localPart)
  if (!mailbox) {
    return (
      <EmptyState
        title="No such mailbox"
        description={`${address} has no mailbox on this server.`}
        action={<a href={hrefFor('domains', domain)}>Show the mailboxes of {domain}</a>}
      />
    )
  }
  const badge =
    mailbox.kind === 'resource'
      ? mailbox.booking?.type === 'equipment'
        ? 'Equipment'
        : 'Room'
      : mailbox.kind === 'shared'
        ? 'Shared mailbox'
        : 'Personal mailbox'

  return (
    <>
      <PageHeader
        back={back}
        title={mailbox.address}
        description={mailbox.display_name ? `Sends as “${mailbox.display_name}”.` : undefined}
        meta={
          <>
            <StatusBadge tone="neutral">{badge}</StatusBadge>
            {mailbox.usage?.blocked ? <StatusBadge tone="warning">Can't send</StatusBadge> : null}
            {mailbox.usage?.out_of_office ? <StatusBadge tone="neutral">Out of office</StatusBadge> : null}
            {resource.data.active ? null : <StatusBadge tone="warning">Domain waits for its mail records</StatusBadge>}
          </>
        }
      />
      <MailboxContent mail={resource.data} mailbox={mailbox} onSettled={() => void mailboxes.refetch()} />
    </>
  )
}
