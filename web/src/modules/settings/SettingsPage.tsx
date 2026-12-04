import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import {
  NumberInput,
  NumberInputControl,
  NumberInputDecrement,
  NumberInputGroup,
  NumberInputIncrement,
} from '@ui-sdk/react/number-input'
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/react/radio'
import { Switch, SwitchThumb } from '@ui-sdk/react/switch'
import { Textarea } from '@ui-sdk/react/textarea'
import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { AREA } from '../../shared/areas/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useMutation, useQuery, useQueryClient } from '../../shared/query/index.ts'
import { clearQuery, hrefFor, useSearchParams } from '../../shared/routing/index.ts'
import {
  announceSaved,
  LOCKED_NOTE,
  normalizeAddress,
  normalizeDomain,
  saveSettings,
  settingsKey,
  settingsQuery,
  validateAddress,
  validateEmail,
  validateMailHost,
  type ServerSettings,
} from '../../shared/settings/index.ts'
import { ErrorState, LoadingState, PageHeader, PageTabs, Section } from '../../shared/ui/index.ts'
import type { ModuleProps } from '../types.ts'
import { cancelOnEscape } from './inline.ts'
import { UpdatesSection } from './UpdatesPage.tsx'
import { RelayForm } from './RelayForm.tsx'
import { relayText } from './relay.ts'
import {
  JUNK_MAX,
  JUNK_MIN,
  MAX_LISTS,
  spamChange,
  spamDraft,
  validateSpamDraft,
  type ListMode,
  type SpamDraft,
  type SpamErrors,
} from './spamChecks.ts'

type FormProps = { settings: ServerSettings; onSaved: (settings: ServerSettings) => void }
type RowFormProps = FormProps & { onDone: () => void }

const HOST_LABEL = 'Name of the mail server'
const ADDRESSES_LABEL = 'Addresses of the server'
const CERTIFICATE_LABEL = 'E-mail for certificate notices'

function MailHostForm({ settings, onSaved, onDone }: RowFormProps) {
  const [draft, setDraft] = useState(settings.mail_host)
  const [error, setError] = useState<string | null>(null)
  const saveMailHost = useMutation({ mutationFn: saveSettings })

  async function save() {
    const host = normalizeDomain(draft)
    const problem = validateMailHost(host)
    if (problem) {
      setError(problem)
      return
    }
    if (host === settings.mail_host) {
      onDone()
      return
    }
    if (settings.mail_host) {
      const yes = await confirm({
        title: host ? `Rename the mail server to ${host}?` : 'Remove the name of the mail server?',
        description: host
          ? 'Mail programs and the DNS records of your domains have to use the new name. Mail for domains whose records still name the old one may not arrive.'
          : 'Without a name, no domain starts receiving mail here.',
        confirmLabel: host ? 'Rename mail server' : 'Remove name',
        cancelLabel: 'Cancel',
      })
      if (!yes) return
    }
    try {
      const result = await saveMailHost.mutateAsync({ mail_host: host })
      setDraft(result.settings.mail_host)
      onSaved(result.settings)
      announceSaved(result, host ? `The mail server is now called ${host}.` : 'Removed the name of the mail server.')
      onDone()
    } catch (caught) {
      setError(errorMessage(caught))
    }
  }

  return (
    <form className="form setting-form" onSubmit={(event: FormEvent) => event.preventDefault()} onKeyDown={cancelOnEscape(onDone)} noValidate>
      <Field invalid={error ? true : undefined}>
        <FieldLabel className="visually-hidden">{HOST_LABEL}</FieldLabel>
        <Input
          value={draft}
          placeholder="mail.example.com"
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          autoFocus
          onValueChange={(value) => {
            setDraft(value)
            setError(null)
          }}
        />
        <FieldDescription>Use a name of its own, like mail.example.com, that points to this server.</FieldDescription>
        {error ? <FieldError match>{error}</FieldError> : null}
      </Field>
      <div className="form-actions">
        <Button onClick={onDone}>Cancel</Button>
        <Button type="submit" data-variant="solid" pendingAnnouncement="Saving" onClick={save}>
          Save name
        </Button>
      </div>
    </form>
  )
}

function PostmasterForm({ settings, onSaved, onDone }: RowFormProps) {
  const [draft, setDraft] = useState(settings.postmaster_address)
  const [error, setError] = useState<string | null>(null)
  const savePostmaster = useMutation({ mutationFn: saveSettings })

  async function save() {
    const address = draft.trim().toLowerCase()
    const problem = validateEmail(address)
    if (problem) {
      setError(problem)
      return
    }
    if (address === settings.postmaster_address) {
      onDone()
      return
    }
    try {
      const result = await savePostmaster.mutateAsync({ postmaster_address: address })
      setDraft(result.settings.postmaster_address)
      onSaved(result.settings)
      announceSaved(result, address ? `Reports about mail problems go to ${address}.` : 'Removed the postmaster address.')
      onDone()
    } catch (caught) {
      setError(errorMessage(caught))
    }
  }

  return (
    <form className="form setting-form" onSubmit={(event: FormEvent) => event.preventDefault()} onKeyDown={cancelOnEscape(onDone)} noValidate>
      <Field invalid={error ? true : undefined}>
        <FieldLabel className="visually-hidden">Postmaster address</FieldLabel>
        <Input
          type="email"
          value={draft}
          placeholder="you@example.com"
          autoComplete="email"
          autoFocus
          onValueChange={(value) => {
            setDraft(value)
            setError(null)
          }}
        />
        <FieldDescription>Leave it empty to stop forwarding these reports.</FieldDescription>
        {error ? <FieldError match>{error}</FieldError> : null}
      </Field>
      <div className="form-actions">
        <Button onClick={onDone}>Cancel</Button>
        <Button type="submit" data-variant="solid" pendingAnnouncement="Saving" onClick={save}>
          Save address
        </Button>
      </div>
    </form>
  )
}

// Where test messages of the deliverability check go: a service that answers each one automatically.
function CheckServiceForm({ settings, onSaved, onDone }: RowFormProps) {
  const [draft, setDraft] = useState(settings.mail_check_service_default ? '' : settings.mail_check_service)
  const [error, setError] = useState<string | null>(null)
  const saveService = useMutation({ mutationFn: saveSettings })

  async function save() {
    const address = draft.trim().toLowerCase()
    const problem = validateEmail(address)
    if (problem) {
      setError(problem)
      return
    }
    try {
      const result = await saveService.mutateAsync({ mail_check_service: address })
      onSaved(result.settings)
      announceSaved(
        result,
        result.settings.mail_check_service_default
          ? 'Test messages go to the built-in checking service.'
          : `Test messages go to ${result.settings.mail_check_service}.`,
      )
      onDone()
    } catch (caught) {
      setError(errorMessage(caught))
    }
  }

  return (
    <form className="form setting-form" onSubmit={(event: FormEvent) => event.preventDefault()} onKeyDown={cancelOnEscape(onDone)} noValidate>
      <Field invalid={error ? true : undefined}>
        <FieldLabel className="visually-hidden">Checking service</FieldLabel>
        <Input
          type="email"
          value={draft}
          placeholder="check-auth@verifier.port25.com"
          autoFocus
          onValueChange={(value) => {
            setDraft(value)
            setError(null)
          }}
        />
        <FieldDescription>
          The service must answer each message automatically with its results. Leave it empty for the built-in one.
        </FieldDescription>
        {error ? <FieldError match>{error}</FieldError> : null}
      </Field>
      <div className="form-actions">
        <Button onClick={onDone}>Cancel</Button>
        <Button type="submit" data-variant="solid" pendingAnnouncement="Saving" onClick={save}>
          Save service
        </Button>
      </div>
    </form>
  )
}

// Always open on the page: four settings that belong together, saved at once. The page gives it a new key
// whenever the saved settings change, so it starts again from them.
function SpamChecksForm({ settings, onSaved }: FormProps) {
  const [draft, setDraft] = useState<SpamDraft>(() => spamDraft(settings))
  const [errors, setErrors] = useState<SpamErrors>({})
  const [formError, setFormError] = useState<string | null>(null)
  const saveSpamChecks = useMutation({ mutationFn: saveSettings })
  const change = spamChange(draft, settings)
  const unchanged = Object.keys(change).length === 0

  function update(next: Partial<SpamDraft>) {
    setDraft((current) => ({ ...current, ...next }))
    setErrors({})
    setFormError(null)
  }

  function undo() {
    setDraft(spamDraft(settings))
    setErrors({})
    setFormError(null)
  }

  async function save() {
    const problems = validateSpamDraft(draft)
    if (problems.lists || problems.junkScore) {
      setErrors(problems)
      return
    }
    if (unchanged) return
    try {
      const result = await saveSpamChecks.mutateAsync(change)
      onSaved(result.settings)
      announceSaved(result, 'Saved the spam checks.')
    } catch (caught) {
      setFormError(errorMessage(caught))
    }
  }

  return (
    <form className="form spam-checks" onSubmit={(event: FormEvent) => event.preventDefault()} noValidate>
      <Field>
        <FieldLabel>Lists of known spam senders</FieldLabel>
        <FieldDescription>Mail from servers on these lists is turned away or counts towards Junk.</FieldDescription>
        <RadioGroup value={draft.mode} onValueChange={(value) => value && update({ mode: value as ListMode })}>
          <Field>
            <Radio value="default">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>Use the recommended list</FieldLabel>
              <FieldDescription>The list most mail servers use.</FieldDescription>
            </div>
          </Field>
          <Field>
            <Radio value="own">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>Use my own lists</FieldLabel>
              <FieldDescription>Up to {MAX_LISTS} lists, one name per line.</FieldDescription>
            </div>
          </Field>
          <Field>
            <Radio value="off">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>Don't check</FieldLabel>
              <FieldDescription>Mail isn't compared against any list.</FieldDescription>
            </div>
          </Field>
        </RadioGroup>
      </Field>
      {draft.mode === 'own' ? (
        <Field invalid={errors.lists ? true : undefined}>
          <FieldLabel>Lists</FieldLabel>
          <Textarea
            value={draft.lists}
            rows={3}
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            placeholder="zen.spamhaus.org"
            onValueChange={(value) => update({ lists: value })}
          />
          <FieldDescription>
            If you have a free Spamhaus key, enter your key followed by .zen.dq.spamhaus.net. The key is kept secret and
            shown as ••••.
          </FieldDescription>
          {errors.lists ? <FieldError match>{errors.lists}</FieldError> : null}
        </Field>
      ) : null}
      <Field invalid={errors.junkScore ? true : undefined}>
        <FieldLabel>Points for Junk</FieldLabel>
        <NumberInput
          value={draft.junkScore}
          min={JUNK_MIN}
          max={JUNK_MAX}
          step={0.5}
          format={{ useGrouping: false, maximumFractionDigits: 1 }}
          onValueChange={(value) => update({ junkScore: value })}
        >
          <NumberInputGroup>
            <NumberInputDecrement aria-label="Fewer points" />
            <NumberInputControl />
            <NumberInputIncrement aria-label="More points" />
          </NumberInputGroup>
        </NumberInput>
        <FieldDescription>
          Every sign of spam adds points, like a sender that can't be checked or a server on a list. Mail with this many
          points goes to the Junk folder instead of the inbox. Fewer points catch more spam, but also more wanted mail.
          Usually 5.
        </FieldDescription>
        {errors.junkScore ? <FieldError match>{errors.junkScore}</FieldError> : null}
      </Field>
      <Field className="setting-switch">
        <Switch checked={draft.greylisting} onCheckedChange={(next) => update({ greylisting: next === true })}>
          <SwitchThumb />
        </Switch>
        <div className="choice-text">
          <FieldLabel>Hold back first mail from unknown servers</FieldLabel>
          <FieldDescription>
            The first message from a server that can't show it may send for its domain is accepted only when it tries
            again. Real mail servers do that on their own, so such mail arrives some minutes later; much spam never
            comes back.
          </FieldDescription>
        </div>
      </Field>
      {formError ? (
        <Field invalid>
          <FieldError match>{formError}</FieldError>
        </Field>
      ) : null}
      <div className="form-actions">
        {unchanged ? null : <Button onClick={undo}>Undo changes</Button>}
        <Button type="submit" data-variant="solid" disabled={unchanged} pendingAnnouncement="Saving" onClick={save}>
          Save spam checks
        </Button>
      </div>
    </form>
  )
}

type RowProps = {
  label: string
  // Given when editing is also started from outside, like a link to Settings.
  editing?: boolean
  onEditingChange?: (editing: boolean) => void
  description: string
  locked?: boolean
  children: ReactNode
  form: (onDone: () => void) => ReactNode
}

/** One setting: its current value on the page, changed right there in place of the value. */
function SettingRow({ label, description, locked, children, form, ...control }: RowProps) {
  const [ownEditing, setOwnEditing] = useState(false)
  const editing = (control.editing ?? ownEditing) && !locked
  const setEditing = control.onEditingChange ?? setOwnEditing
  const change = useRef<HTMLButtonElement>(null)
  const wasEditing = useRef(editing)
  useEffect(() => {
    // Back from the form, the focus returns to the row's button instead of the start of the page.
    if (wasEditing.current && !editing) change.current?.focus()
    wasEditing.current = editing
  }, [editing])
  return (
    <li className="mail-setting" data-editing={editing ? '' : undefined}>
      <div className="mail-setting-main">
        <h3>{label}</h3>
        {editing ? null : <div className="mail-setting-value">{children}</div>}
        <p className="muted">{locked ? `${LOCKED_NOTE}, so it can't be changed here.` : description}</p>
        {editing ? form(() => setEditing(false)) : null}
      </div>
      {locked || editing ? null : (
        <Button ref={change} onClick={() => setEditing(true)}>
          Change<span className="visually-hidden"> {label.toLowerCase()}</span>
        </Button>
      )}
    </li>
  )
}

// One address per line; the addresses the server found itself are offered when none are saved.
function AddressesForm({ settings, onSaved, onDone }: RowFormProps) {
  const suggested = settings.detected_ips.filter((detected) => detected.public).map((detected) => detected.ip)
  const [draft, setDraft] = useState((settings.server_ips.length > 0 ? settings.server_ips : suggested).join('\n'))
  const [error, setError] = useState<string | null>(null)
  const saveAddresses = useMutation({ mutationFn: saveSettings })

  async function save() {
    const addresses: string[] = []
    for (const line of draft.split(/[\s,]+/)) {
      if (!line.trim()) continue
      const problem = validateAddress(line, addresses)
      if (problem) {
        setError(`${line.trim()}: ${problem}`)
        return
      }
      addresses.push(normalizeAddress(line))
    }
    try {
      const result = await saveAddresses.mutateAsync({ server_ips: addresses })
      onSaved(result.settings)
      announceSaved(result, addresses.length > 0 ? 'Saved the addresses of the server.' : 'Removed the addresses of the server.')
      onDone()
    } catch (caught) {
      setError(errorMessage(caught))
    }
  }

  return (
    <form className="form setting-form" onSubmit={(event: FormEvent) => event.preventDefault()} onKeyDown={cancelOnEscape(onDone)} noValidate>
      <Field invalid={error ? true : undefined}>
        <FieldLabel className="visually-hidden">{ADDRESSES_LABEL}</FieldLabel>
        <Textarea
          value={draft}
          rows={3}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          placeholder="203.0.113.5"
          autoFocus
          onValueChange={(value) => {
            setDraft(value)
            setError(null)
          }}
        />
        <FieldDescription>
          One address per line, the ones the internet reaches this server at. Behind a router or a proxy, these are not
          the addresses the server sees itself.
        </FieldDescription>
        {error ? <FieldError match>{error}</FieldError> : null}
      </Field>
      {settings.detected_ips.length > 0 ? (
        <p className="muted detected-addresses">
          Found on this server: {settings.detected_ips.map((detected) => detected.ip + (detected.public ? '' : ' (private)')).join(', ')}
        </p>
      ) : null}
      <div className="form-actions">
        <Button onClick={onDone}>Cancel</Button>
        <Button type="submit" data-variant="solid" pendingAnnouncement="Saving" onClick={save}>
          Save addresses
        </Button>
      </div>
    </form>
  )
}

function CertificateEmailForm({ settings, onSaved, onDone }: RowFormProps) {
  const [draft, setDraft] = useState(settings.acme_email)
  const [error, setError] = useState<string | null>(null)
  const saveEmail = useMutation({ mutationFn: saveSettings })

  async function save() {
    const email = draft.trim()
    const problem = validateEmail(email)
    if (problem) {
      setError(problem)
      return
    }
    if (email === settings.acme_email) {
      onDone()
      return
    }
    try {
      const result = await saveEmail.mutateAsync({ acme_email: email })
      onSaved(result.settings)
      announceSaved(result, email ? 'Saved the e-mail for certificate notices.' : 'Removed the e-mail for certificate notices.')
      onDone()
    } catch (caught) {
      setError(errorMessage(caught))
    }
  }

  return (
    <form className="form setting-form" onSubmit={(event: FormEvent) => event.preventDefault()} onKeyDown={cancelOnEscape(onDone)} noValidate>
      <Field invalid={error ? true : undefined}>
        <FieldLabel className="visually-hidden">{CERTIFICATE_LABEL}</FieldLabel>
        <Input
          type="email"
          value={draft}
          placeholder="you@example.com"
          autoComplete="email"
          autoFocus
          onValueChange={(value) => {
            setDraft(value)
            setError(null)
          }}
        />
        <FieldDescription>Optional. Leave it empty to get no notices.</FieldDescription>
        {error ? <FieldError match>{error}</FieldError> : null}
      </Field>
      <div className="form-actions">
        <Button onClick={onDone}>Cancel</Button>
        <Button type="submit" data-variant="solid" pendingAnnouncement="Saving" onClick={save}>
          Save e-mail
        </Button>
      </div>
    </form>
  )
}

const CERTIFICATE_TEXT: Record<string, string> = {
  acme: 'Requested and renewed automatically once the name points to this server.',
  internal: "The server's own certificate. Mail programs warn about it until a trusted one is used.",
  files: 'Read from files given when the server starts.',
  auto: 'Read from files given when the server starts. While they are missing or out of date, requested and renewed automatically once the name points to this server.',
}

function SettingsForms({ settings, onSaved }: FormProps) {
  const wanted = useSearchParams().get('edit')
  const [nameEditing, setNameEditing] = useState(false)
  // A link from another page (?edit=name) opens the field that names the mail server.
  const [seen, setSeen] = useState<string | null>(null)
  if (wanted !== seen) {
    setSeen(wanted)
    if (wanted === 'name' && !settings.mail_host_locked) setNameEditing(true)
  }
  useEffect(() => {
    if (wanted) clearQuery()
  }, [wanted])

  return (
    <>
      <Section title="Mail server" description="How the mail server is called and where other servers find it.">
        <ul className="mail-settings" aria-label="Mail server">
          <SettingRow
            label={HOST_LABEL}
            description="Mail programs connect to this name, and the mail records of your domains point to it."
            locked={settings.mail_host_locked}
            editing={nameEditing}
            onEditingChange={setNameEditing}
            form={(onDone) => <MailHostForm settings={settings} onSaved={onSaved} onDone={onDone} />}
          >
            {settings.mail_host ? <code>{settings.mail_host}</code> : <span>Not set yet. No domain receives mail until it is.</span>}
          </SettingRow>
          <SettingRow
            label={ADDRESSES_LABEL}
            description="The name of the mail server points to these. They also appear in the records your domains need."
            locked={settings.server_ips_locked}
            form={(onDone) => <AddressesForm settings={settings} onSaved={onSaved} onDone={onDone} />}
          >
            {settings.server_ips.length > 0 ? (
              <code>{settings.server_ips.join(', ')}</code>
            ) : (
              <span>Not set. The records to enter then leave the addresses out.</span>
            )}
          </SettingRow>
          <SettingRow
            label="Postmaster address"
            description="Other mail servers send reports about problems to postmaster@ and abuse@; they go on to this address."
            form={(onDone) => <PostmasterForm settings={settings} onSaved={onSaved} onDone={onDone} />}
          >
            {settings.postmaster_address ? <span>{settings.postmaster_address}</span> : <span>Not set</span>}
          </SettingRow>
        </ul>
      </Section>
      <Section title="Sending" description="How mail from your domains reaches other mail servers.">
        <ul className="mail-settings" aria-label="Sending">
          <SettingRow
            label="Relay for outgoing mail"
            description="Some hosting providers block the port mail servers send on. Then a mail provider's server can send the mail on for this one. Add that provider's servers to the SPF record of each domain, as the provider describes."
            form={(onDone) => <RelayForm settings={settings} onSaved={onSaved} onDone={onDone} />}
          >
            <span>{relayText(settings.mail_relay)}</span>
          </SettingRow>
          <SettingRow
            label="Checking service for test messages"
            description="A domain's settings can send a test message here; the service answers with how the message was received."
            form={(onDone) => <CheckServiceForm settings={settings} onSaved={onSaved} onDone={onDone} />}
          >
            <span>
              {settings.mail_check_service}
              {settings.mail_check_service_default ? ' (built in)' : ''}
            </span>
          </SettingRow>
        </ul>
      </Section>
      <Section title="Spam checks" description="How incoming mail is checked before it reaches a mailbox.">
        <SpamChecksForm key={JSON.stringify(spamDraft(settings))} settings={settings} onSaved={onSaved} />
      </Section>
      <Section title="Certificate" description="Keeps connections of mail programs and other mail servers private.">
        <ul className="mail-settings" aria-label="Certificate">
          <li className="mail-setting">
            <div className="mail-setting-main">
              <h3>How it is issued</h3>
              <p>{CERTIFICATE_TEXT[settings.tls_mode] ?? 'Set when the server starts.'}</p>
              <p className="muted">Set when the server starts.</p>
            </div>
          </li>
          {settings.tls_mode === 'acme' || settings.tls_mode === 'auto' ? (
            <SettingRow
              label={CERTIFICATE_LABEL}
              description="The service that issues the certificate may write to this address, for example before it expires."
              locked={settings.acme_email_locked}
              form={(onDone) => <CertificateEmailForm settings={settings} onSaved={onSaved} onDone={onDone} />}
            >
              {settings.acme_email ? <span>{settings.acme_email}</span> : <span>Not set</span>}
            </SettingRow>
          ) : null}
        </ul>
      </Section>
    </>
  )
}

function ServerSettingsTab() {
  const settings = useQuery(settingsQuery)
  const queryClient = useQueryClient()
  const onSaved = (next: ServerSettings) => queryClient.setQueryData(settingsKey, next)
  return (
    <>
      {settings.status === 'pending' ? <LoadingState label="Loading settings…" /> : null}
      {settings.status === 'error' ? (
        <ErrorState title="Couldn't load the settings" message={errorMessage(settings.error)} onRetry={() => settings.refetch()} />
      ) : null}
      {settings.status === 'success' ? <SettingsForms settings={settings.data} onSaved={onSaved} /> : null}
    </>
  )
}

export function SettingsPage({ segments }: ModuleProps) {
  const tab = segments[0] === 'updates' ? 'updates' : 'server'
  usePageTitle(tab === 'updates' ? `Updates · ${AREA.settings}` : AREA.settings)

  return (
    <>
      <PageHeader
        title={AREA.settings}
        description={
          tab === 'updates'
            ? 'The version of OwnMail, new versions and how this server updates.'
            : "The mail server's name, addresses, spam checks and certificate."
        }
      />
      <PageTabs
        label="Pages of the settings"
        current={tab}
        tabs={[
          { id: 'server', label: 'Mail server', href: hrefFor('settings') },
          { id: 'updates', label: 'Updates', href: hrefFor('settings', 'updates') },
        ]}
      />
      {tab === 'updates' ? <UpdatesSection /> : <ServerSettingsTab />}
    </>
  )
}
