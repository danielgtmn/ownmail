import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { DialogClose } from '@ui-sdk/react/dialog'
import { Field, FieldDescription, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Meter, MeterIndicator, MeterTrack } from '@ui-sdk/react/meter'
import { toast } from '@ui-sdk/react/toast'
import { useEffect, useState, type FormEvent } from 'react'
import { errorMessage, isNotFound, isSavedButNotApplied } from '../../shared/api/index.ts'
import { ADD } from '../../shared/areas/index.ts'
import { formatDateTime } from '../../shared/format/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useSession } from '../../shared/session/index.ts'
import { useMutation, useQuery, wentThrough } from '../../shared/query/index.ts'
import { clearQuery, hrefFor, hrefWithQuery, navigate, navigateTo, replaceHash, useSearchParams } from '../../shared/routing/index.ts'
import {
  ArrowLeftIcon,
  EmptyState,
  ErrorState,
  FormDialog,
  LoadingState,
  PageHeader,
  RowActions,
  Section,
  StatusBadge,
  type MoreAction,
} from '../../shared/ui/index.ts'
import { AIAccessSection } from './AIAccessSection.tsx'
import { DeliverabilitySection } from './DeliverabilitySection.tsx'
import { EncryptedDeliverySection } from './EncryptedDeliverySection.tsx'
import { ClientHostSection } from './ClientHostSection.tsx'
import { ClientSettingsList } from './ConnectPage.tsx'
import {
  activateMailDomain,
  checkMailDomain,
  createMailbox,
  deleteAlias,
  deleteMailDomain,
  getMailDomain,
  getMailStatus,
  listAliases,
  listMailboxes,
} from './api.ts'
import { CreateMailboxDialog } from './MailboxDialogs.tsx'
import { saved, useMailboxActions, type MailboxActions } from './mailboxActions.tsx'
import { OrganisationSection } from './OrganisationSection.tsx'
import { connectHref, forwardingHref, importHref, mailboxHref, newForwardingHref } from './links.ts'
import { mailKeys } from './queries.ts'
import { RecordsSection } from './RecordsSection.tsx'
import { SignatureKeySection } from './SignatureKeySection.tsx'
import {
  aliasTitle,
  domainState,
  senderPolicyText,
  sortAliases,
  usageShare,
  usageText,
} from './rules.ts'
import type { MailAlias, MailDomain, Mailbox, MailStatus, NewMailbox } from './types.ts'

export type DomainTab = 'addresses' | 'dns' | 'settings'

const tabHref = (domain: string, tab: DomainTab) =>
  tab === 'addresses' ? hrefFor('domains', domain) : hrefFor('domains', domain, tab)

// The sub-pages of a domain are reached through the sidebar; their own title says which one is open.
const TAB_TITLE: Record<Exclude<DomainTab, 'addresses'>, string> = { dns: 'DNS records', settings: 'Settings' }

const tabDescription = (domain: string, tab: Exclude<DomainTab, 'addresses'>, wholeServer: boolean) =>
  tab === 'dns'
    ? `Records to enter at the DNS provider of ${domain}.`
    : wholeServer
      ? `The name for mail programs, encrypted delivery, the delivery check, connected programs, the organisation and deleting ${domain}.`
      : `The name for mail programs, encrypted delivery, the delivery check, connected programs and the organisation of ${domain}.`

// ---- status ----

function StatusSection({ mail, serverNamed }: { mail: MailDomain; serverNamed: boolean }) {
  const state = domainState(mail)
  const activateDomain = useMutation({ mutationFn: activateMailDomain, meta: { errorToast: true } })
  const checkDomain = useMutation({ mutationFn: checkMailDomain, meta: { errorToast: true } })
  // Receiving before the records point here is for administrators of the whole server.
  const mayActivate = useSession().admin.all_domains
  // A failure is shown by the change itself (meta.errorToast); the page shows the domain as the change left it.
  async function activate() {
    const next = await activateDomain.mutateAsync(mail.domain).catch(() => null)
    if (!next) return
    toast.success(`${mail.domain} now receives mail here.`)
  }
  async function check() {
    const next = await checkDomain.mutateAsync(mail.domain).catch(() => null)
    if (!next) return
    if (next.active) toast.success(`${mail.domain} now receives mail here.`)
    else toast.info('Not yet. The records are checked again every few minutes.')
  }
  if (mail.active) return null
  return (
    <Section
      title="Waiting for the mail records"
      actions={
        // Without a server name the records can't point here, so checking can't succeed.
        serverNamed ? (
          <>
            <Button render={<a href={tabHref(mail.domain, 'dns')} />}>Show the records</Button>
            <Button pendingAnnouncement="Checking" onClick={check}>
              Check now
            </Button>
          </>
        ) : null
      }
    >
      <div className="mail-waiting">
        <p>{state.sentence}</p>
        {mail.problem && serverNamed ? <p className="notice">{mail.problem}</p> : null}
        {mail.checked_at ? <p className="muted">Last checked {formatDateTime(mail.checked_at)}.</p> : null}
        {mayActivate ? (
          <p className="muted">
            Mail reaches this server another way, for example through a gateway, or you are trying things out?{' '}
            <Button pendingAnnouncement="Turning on" onClick={activate}>
              Receive mail here now
            </Button>
          </p>
        ) : null}
      </div>
    </Section>
  )
}

// ---- mailboxes ----

function kindBadge(mailbox: Mailbox): string | null {
  if (mailbox.kind === 'resource') return mailbox.booking?.type === 'equipment' ? 'Equipment' : 'Room'
  if (mailbox.kind === 'shared') return 'Shared'
  return null
}

// One mailbox in the list of its domain: its address leads to its own page with everything else.
export function MailboxRow({ mailbox, actions }: { mailbox: Mailbox; actions: MailboxActions }) {
  const share = usageShare(mailbox)
  const blocked = mailbox.usage?.blocked ?? false
  const personal = mailbox.kind === 'personal'
  const badge = kindBadge(mailbox)
  const more: MoreAction[] = [
    { id: 'open', label: 'Show details', href: mailboxHref(mailbox) },
    ...(personal ? [{ id: 'connect', label: 'Connect a device', href: connectHref(mailbox) }] : []),
    { id: 'limits', label: 'Limits', onSelect: () => actions.limits(mailbox) },
    { id: 'import', label: 'Import mail', href: importHref(mailbox) },
    { id: 'delete', label: 'Delete mailbox', destructive: true, onSelect: () => actions.remove(mailbox) },
  ]
  return (
    <li className="record-row mail-mailbox-row">
      <div className="record-main">
        <h3 className="record-title">
          <a href={mailboxHref(mailbox)}>{mailbox.address}</a>
          {badge ? <StatusBadge tone="neutral">{badge}</StatusBadge> : null}
          {blocked ? <StatusBadge tone="warning">Can't send</StatusBadge> : null}
          {mailbox.usage?.out_of_office ? <StatusBadge tone="neutral">Out of office</StatusBadge> : null}
        </h3>
        <div className="mail-usage">
          {share !== null ? (
            <Meter value={Math.round(share * 100)} aria-label={`Storage used by ${mailbox.address}`}>
              <MeterTrack>
                <MeterIndicator />
              </MeterTrack>
            </Meter>
          ) : null}
          <span className="muted">{usageText(mailbox)}</span>
          {mailbox.display_name ? <span className="muted">· {mailbox.display_name}</span> : null}
        </div>
      </div>
      <RowActions subject={mailbox.address} more={more}>
        {blocked && actions.wholeServer ? (
          <Button pendingAnnouncement="Allowing" onClick={() => actions.unblock(mailbox)}>
            Allow sending<span className="visually-hidden"> from {mailbox.address}</span>
          </Button>
        ) : null}
        {personal ? (
          <Button onClick={() => actions.setPassword(mailbox)}>
            Set password<span className="visually-hidden"> of {mailbox.address}</span>
          </Button>
        ) : (
          <Button render={<a href={mailboxHref(mailbox)} />}>
            {mailbox.kind === 'resource' ? 'Booking and access' : 'People with access'}
            <span className="visually-hidden"> of {mailbox.address}</span>
          </Button>
        )}
      </RowActions>
    </li>
  )
}

function MailboxesSection({ domain, active }: { domain: string; active: boolean }) {
  const mailboxes = useQuery({ queryKey: mailKeys.mailboxes(domain), queryFn: () => listMailboxes(domain) })
  const actions = useMailboxActions()
  const [creating, setCreating] = useState(false)
  // ?new=mailbox: "Add mailbox" from the sidebar opens the dialog.
  const wantsNew = useSearchParams().get('new') === 'mailbox'
  const addMailbox = useMutation({ mutationFn: (mailbox: NewMailbox) => createMailbox(domain, mailbox), gcTime: 0 })

  async function create(mailbox: NewMailbox) {
    const address = `${mailbox.local_part}@${domain}`
    const result: { created?: Mailbox } = {}
    await saved(
      async () => {
        result.created = await addMailbox.mutateAsync(mailbox)
      },
      mailbox.kind === 'shared'
        ? `${address} was created. Choose who may use it on its page.`
        : mailbox.kind === 'resource'
          ? `${address} was created. Set its booking rules on its page.`
          : `${address} was created.`,
    )
    setCreating(false)
    clearQuery()
    // The next step for a personal mailbox: a device to read it on.
    if (result.created && mailbox.kind === 'personal') navigateTo(connectHref(result.created, true))
  }

  const addButton = (
    // While the domain waits for its records, setting them up is the page's primary action.
    <Button data-variant={active ? 'solid' : undefined} onClick={() => setCreating(true)}>
      {ADD.mailbox}
    </Button>
  )
  const list = mailboxes.status === 'success' ? mailboxes.data : []

  return (
    <Section title="Mailboxes" description="Each mailbox keeps the mail of one address." actions={list.length > 0 ? addButton : null}>
      {mailboxes.status === 'pending' ? <LoadingState label="Loading mailboxes…" /> : null}
      {mailboxes.status === 'error' ? (
        <ErrorState title="Couldn't load the mailboxes" message={errorMessage(mailboxes.error)} onRetry={() => mailboxes.refetch()} />
      ) : null}
      {mailboxes.status === 'success' && list.length === 0 ? (
        <EmptyState inSection title="No mailboxes yet" description={`Create one, like info@${domain}.`} action={addButton} />
      ) : null}
      {list.length > 0 ? (
        <ul className="record-list" aria-label={`Mailboxes on ${domain}`}>
          {list.map((mailbox) => (
            <MailboxRow key={mailbox.id} mailbox={mailbox} actions={actions} />
          ))}
        </ul>
      ) : null}
      <CreateMailboxDialog
        open={creating || wantsNew}
        onOpenChange={(open) => {
          setCreating(open)
          if (!open) clearQuery()
        }}
        domain={domain}
        offerResource={actions.offerResource}
        onSubmit={create}
      />
      {actions.dialogs}
    </Section>
  )
}

// ---- forwarding ----

function AliasesSection({ domain }: { domain: string }) {
  const aliases = useQuery({ queryKey: mailKeys.aliases(domain), queryFn: () => listAliases(domain) })
  // Older addresses opened the editor here: ?new=forwarding adds one, ?forwarding=<id> edits that one.
  // They lead to the forwarding's own page now, without leaving this one in the history.
  const query = useSearchParams()
  const wantsNew = query.get('new') === 'forwarding'
  const wanted = query.get('forwarding')
  const removeAlias = useMutation({ mutationFn: deleteAlias, meta: { errorToast: true } })
  const list = aliases.status === 'success' ? sortAliases(aliases.data) : []
  const asked = wanted ? (list.find((alias) => alias.id === wanted) ?? null) : null
  const listLoaded = aliases.status !== 'pending'
  useEffect(() => {
    if (wantsNew) replaceHash(newForwardingHref(domain))
    else if (asked) replaceHash(forwardingHref(asked))
    else if (wanted && listLoaded) clearQuery()
  }, [wantsNew, asked, wanted, listLoaded, domain])

  async function remove(alias: MailAlias) {
    const yes = await confirm({
      title: `Delete the forwarding of ${aliasTitle(alias)}?`,
      description: 'Mail to this address is no longer passed on and is turned away, unless a mailbox has the address.',
      confirmLabel: 'Delete forwarding',
      cancelLabel: 'Cancel',
    })
    if (!yes) return
    if (await wentThrough(removeAlias.mutateAsync(alias.id))) toast.success('The forwarding was deleted.')
  }

  const addButton = <Button render={<a href={newForwardingHref(domain)} />}>{ADD.forwarding}</Button>

  return (
    <Section
      title="Forwarding"
      description="Addresses without a mailbox that pass mail on to other addresses."
      actions={list.length > 0 ? addButton : null}
    >
      {aliases.status === 'pending' ? <LoadingState label="Loading forwarding…" /> : null}
      {aliases.status === 'error' ? (
        <ErrorState title="Couldn't load the forwarding" message={errorMessage(aliases.error)} onRetry={() => aliases.refetch()} />
      ) : null}
      {aliases.status === 'success' && list.length === 0 ? (
        <EmptyState
          inSection
          title="No forwarding yet"
          description={`Pass mail to sales@${domain} or to every unknown address on to a mailbox.`}
          action={addButton}
        />
      ) : null}
      {list.length > 0 ? (
        <ul className="record-list" aria-label={`Forwarding on ${domain}`}>
          {list.map((alias) => (
            <li className="record-row" key={alias.id}>
              <div className="record-main">
                <h3 className="record-title">{aliasTitle(alias)}</h3>
                <p className="muted mail-targets">Goes to {alias.targets.join(', ')}</p>
                {senderPolicyText(alias.sender_policy) || alias.hide_from_directory ? (
                  <ul className="record-facts">
                    {senderPolicyText(alias.sender_policy) ? <li>{senderPolicyText(alias.sender_policy)}</li> : null}
                    {alias.hide_from_directory ? <li>Hidden from the address book</li> : null}
                  </ul>
                ) : null}
              </div>
              <div className="record-actions">
                <Button render={<a href={forwardingHref(alias)} />}>
                  Edit<span className="visually-hidden"> {aliasTitle(alias)}</span>
                </Button>
                <Button data-variant="destructive" pendingAnnouncement="Deleting" onClick={() => remove(alias)}>
                  Delete<span className="visually-hidden"> {aliasTitle(alias)}</span>
                </Button>
              </div>
            </li>
          ))}
        </ul>
      ) : null}
    </Section>
  )
}

// ---- settings for mail programs ----

function ClientSection({ data }: { data: MailStatus }) {
  if (!data.client.server) return null
  return (
    <Section
      title="Settings for mail programs"
      description="Enter these in a mail program or on a phone to read and send mail of a mailbox."
    >
      <ClientSettingsList client={data.client} />
      <p className="muted mail-client-auto">
        Most mail programs fill these in by themselves from the address. For a step by step setup, open a mailbox and
        choose Connect a device.
      </p>
      {data.problem ? <p className="notice mail-client-problem">{data.problem}</p> : null}
    </Section>
  )
}

// ---- delete ----

function DeleteForm({ domain, onDelete }: { domain: string; onDelete: (confirm: string) => Promise<void> }) {
  const [typed, setTyped] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const matches = typed.trim().toLowerCase() === domain

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!matches) return
    setBusy(true)
    setError(null)
    try {
      await onDelete(typed.trim().toLowerCase())
    } catch (failure) {
      setError(errorMessage(failure))
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      <Field name="confirm">
        <FieldLabel>Type {domain} to confirm</FieldLabel>
        <Input
          value={typed}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          autoFocus
          onValueChange={(value) => {
            setTyped(value)
            setError(null)
          }}
        />
        <FieldDescription>The Delete button works once the name matches.</FieldDescription>
      </Field>
      {error ? (
        <p className="form-error" role="alert">
          {error}
        </p>
      ) : null}
      <div className="form-actions">
        <DialogClose disabled={busy}>Cancel</DialogClose>
        <Button type="submit" data-variant="destructive" disabled={!matches || busy}>
          {busy ? 'Deleting…' : 'Delete domain'}
        </Button>
      </div>
    </form>
  )
}

function DangerSection({ mail }: { mail: MailDomain }) {
  const [open, setOpen] = useState(false)
  // Leaves the page as soon as the domain is gone here, before the refresh after the change would load it
  // again and find nothing. Saved but not applied yet: it is gone anyway.
  const leave = () => {
    setOpen(false)
    navigate('domains')
  }
  const deleteDomain = useMutation({
    mutationFn: ({ domain, confirm }: { domain: string; confirm: string }) => deleteMailDomain(domain, confirm),
    onSuccess: leave,
    onError: (error) => {
      if (isSavedButNotApplied(error)) leave()
    },
  })

  async function remove(typed: string) {
    try {
      await deleteDomain.mutateAsync({ domain: mail.domain, confirm: typed })
      toast.success(`${mail.domain} was deleted.`)
    } catch (error) {
      if (!isSavedButNotApplied(error)) throw error
      toast.warning(errorMessage(error))
    }
  }

  return (
    <Section
      title="Delete this domain"
      tone="danger"
      description="Deletes every mailbox with all its stored mail and every forwarding of the domain."
      actions={
        <Button data-variant="destructive" onClick={() => setOpen(true)}>
          Delete domain
        </Button>
      }
    >
      <FormDialog
        open={open}
        onOpenChange={setOpen}
        title={`Delete ${mail.domain}?`}
        description={`Every mailbox of ${mail.domain} (now ${mail.mailboxes}) with all its stored mail, and every forwarding, is deleted. Mail to its addresses is turned away. This can't be undone.`}
      >
        <DeleteForm domain={mail.domain} onDelete={remove} />
      </FormDialog>
    </Section>
  )
}

// ---- page ----

export function MailDomainPage({ domain, tab }: { domain: string; tab: DomainTab }) {
  const { admin } = useSession()
  const resource = useQuery({ queryKey: mailKeys.domain(domain), queryFn: () => getMailDomain(domain) })
  // The mail service's own state: changes don't wait for it.
  const status = useQuery({ queryKey: mailKeys.status, queryFn: getMailStatus, meta: { slow: true } })
  usePageTitle(tab === 'addresses' ? domain : `${TAB_TITLE[tab]} · ${domain}`)

  // A sub-page leads back to its domain, the domain to all domains.
  const back =
    tab === 'addresses' ? (
      <a className="inline-link" href={hrefFor('domains')}>
        <ArrowLeftIcon />
        All domains
      </a>
    ) : (
      <a className="inline-link" href={hrefFor('domains', domain)}>
        <ArrowLeftIcon />
        {domain}
      </a>
    )

  if (resource.status === 'pending') return <LoadingState label="Loading the domain…" />
  if (resource.status === 'error') {
    if (isNotFound(resource.error)) {
      return (
        <EmptyState
          title="No such domain"
          description={`${domain} doesn't receive mail on this server.`}
          action={<a href={hrefFor('domains')}>Show all domains</a>}
        />
      )
    }
    return <ErrorState title="Couldn't load the domain" message={errorMessage(resource.error)} onRetry={() => resource.refetch()} />
  }

  const mail = resource.data
  // Deleting the domain and naming the server are for administrators of the whole server.
  const wholeServer = admin.all_domains
  // Until the status is known, assume the server has a name rather than flashing a warning.
  const serverNamed = status.status !== 'success' || Boolean(status.data.client.server)
  const state = domainState(mail)

  return (
    <>
      <PageHeader
        back={back}
        title={tab === 'addresses' ? mail.domain : TAB_TITLE[tab]}
        description={tab === 'addresses' ? `Mailboxes and forwarding for addresses @${mail.domain}.` : tabDescription(mail.domain, tab, wholeServer)}
        meta={
          <>
            <StatusBadge tone={state.tone}>{state.label}</StatusBadge>
            {mail.organisation ? <span className="muted">Part of {mail.organisation.name}</span> : null}
          </>
        }
      />
      {serverNamed ? null : (
        <div className="notice mail-unnamed" role="status">
          <p>E-mail can't work yet: the mail server has no name.</p>
          {wholeServer ? (
            <a href={hrefWithQuery(['settings'], { edit: 'name' })}>Name the mail server</a>
          ) : (
            <p className="muted">An administrator of the whole server names it.</p>
          )}
        </div>
      )}
      {tab === 'addresses' ? (
        <>
          <StatusSection mail={mail} serverNamed={serverNamed} />
          <MailboxesSection domain={mail.domain} active={mail.active} />
          <AliasesSection domain={mail.domain} />
          {mail.active && status.status === 'success' ? <ClientSection data={status.data} /> : null}
        </>
      ) : null}
      {tab === 'dns' ? (
        serverNamed ? (
          <>
            <RecordsSection domain={mail.domain} />
            <SignatureKeySection mail={mail} />
          </>
        ) : (
          <EmptyState
            title="No records yet"
            description={
              wholeServer
                ? 'The records point to the name of the mail server. Name it first.'
                : 'The records point to the name of the mail server. An administrator of the whole server names it first.'
            }
            action={wholeServer ? <a href={hrefWithQuery(['settings'], { edit: 'name' })}>Name the mail server</a> : undefined}
          />
        )
      ) : null}
      {tab === 'settings' ? (
        <>
          <ClientHostSection mail={mail} mailHost={status.status === 'success' ? status.data.mail_host : ''} />
          <EncryptedDeliverySection mail={mail} />
          <DeliverabilitySection mail={mail} />
          <AIAccessSection mail={mail} />
          <OrganisationSection mail={mail} />
          {wholeServer ? <DangerSection mail={mail} /> : null}
        </>
      ) : null}
    </>
  )
}
