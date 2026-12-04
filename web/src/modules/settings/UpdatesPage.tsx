import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/react/radio'
import { Switch, SwitchThumb } from '@ui-sdk/react/switch'
import { toast } from '@ui-sdk/react/toast'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { formatDate, formatDateTime } from '../../shared/format/index.ts'
import { useMutation, useQuery, useQueryClient, wentThrough } from '../../shared/query/index.ts'
import { guideHref } from '../../shared/routing/index.ts'
import {
  checkForUpdates,
  METHOD_LABEL,
  saveUpdateSettings,
  startUpdate,
  updatesKey,
  updatesQuery,
  type UpdateInfo,
  type UpdateMethod,
  type UpdateResult,
} from '../../shared/updates/index.ts'
import { ErrorState, LoadingState, Section, StatusBadge } from '../../shared/ui/index.ts'
import {
  describeMethod,
  hookSite,
  methodChange,
  methodDraft,
  notesBlocks,
  resultBadge,
  validateMethodDraft,
  type MethodDraft,
} from './updates.ts'

const DOCS = guideHref('Updates')

function ManualSteps() {
  return (
    <div className="update-steps">
      <p>To update by hand:</p>
      <ul>
        <li>
          With Docker Compose, in the folder with the compose file: <code>docker compose pull && docker compose up -d</code>
        </li>
        <li>On Coolify: open the resource and choose Redeploy.</li>
        <li>As a service on the server: replace the program with the new version and restart the service.</li>
      </ul>
      <p>
        <a href={DOCS} target="_blank" rel="noreferrer">
          Step by step
        </a>
      </p>
    </div>
  )
}

function Notes({ text }: { text: string }) {
  // Headings and list items of the release notes, shown as plain text (it comes from outside); the image
  // section is for the update container.
  const blocks = notesBlocks(text)
  if (blocks.length === 0) return null
  return (
    <div className="update-notes">
      {blocks.map((block, index) =>
        block.kind === 'heading' ? (
          <h4 key={index}>{block.text}</h4>
        ) : block.kind === 'items' ? (
          <ul key={index}>
            {block.items.map((item, i) => (
              <li key={i}>{item}</li>
            ))}
          </ul>
        ) : (
          <p key={index}>{block.text}</p>
        ),
      )}
    </div>
  )
}

function VersionSection({ info }: { info: UpdateInfo }) {
  const queryClient = useQueryClient()
  const check = useMutation({ mutationFn: checkForUpdates, meta: { errorToast: true } })
  const update = useMutation({ mutationFn: startUpdate, meta: { errorToast: true } })
  const latest = info.latest

  async function lookNow() {
    const next = await check.mutateAsync().catch(() => null)
    if (next) queryClient.setQueryData(updatesKey, next)
  }

  async function updateNow() {
    if (!latest) return
    const yes = await confirm({
      title: `Update to version ${latest.version}?`,
      description:
        info.method === 'hook'
          ? 'OwnMail asks your hosting platform to install the new version. Mail programs reconnect by themselves, and mail that arrives meanwhile is delivered once the server is back.'
          : 'OwnMail restarts with the new version. Mail programs reconnect by themselves, and mail that arrives meanwhile is delivered once the server is back. If the new version doesn’t start properly, the old one comes back.',
      confirmLabel: 'Update now',
      cancelLabel: 'Cancel',
    })
    if (!yes) return
    if (await wentThrough(update.mutateAsync(latest.version))) {
      toast.success(info.method === 'hook' ? 'Asked for the update.' : 'The update has started.')
    }
  }

  const canUpdate = info.available && info.method !== 'manual' && !info.in_progress
  return (
    <Section
      title="Version"
      description="Which version runs, and whether a newer one is out."
      actions={
        !info.development && info.check_enabled ? (
          <Button pendingAnnouncement="Looking" onClick={lookNow}>
            Check now
          </Button>
        ) : null
      }
    >
      <div className="update-facts">
        <div className="update-fact">
          <span className="update-fact-label">Running</span>
          <span className="update-fact-value" data-mono="">{info.version}</span>
        </div>
        <div className="update-fact">
          <span className="update-fact-label">Newest</span>
          <span className="update-fact-value" data-mono="">{latest ? latest.version : '—'}</span>
        </div>
        <div className="update-fact">
          <span className="update-fact-label">Last looked</span>
          <span className="update-fact-value">{info.checked_at ? formatDateTime(info.checked_at) : 'Not yet'}</span>
        </div>
      </div>
      {info.development ? (
        <p className="notice">
          This is a development build. It changes with every new build and is not offered updates; switch to a release to
          get them.
        </p>
      ) : null}
      {!info.development && !info.check_enabled ? <p className="muted">Looking for new versions is turned off.</p> : null}
      {info.check_error ? <p className="notice">{info.check_error}</p> : null}
      {!info.development && latest && !info.available ? <p className="muted">This is the newest version.</p> : null}
      {info.available && latest ? (
        <div className="update-available">
          <div className="update-available-head">
            <div>
              <h3>Version {latest.version} is available</h3>
              <p className="muted">
                Published {formatDate(latest.published_at)} ·{' '}
                <a href={latest.url} target="_blank" rel="noreferrer">
                  Release page
                </a>
              </p>
            </div>
            {canUpdate ? (
              <Button data-variant="solid" pendingAnnouncement="Starting the update" onClick={updateNow}>
                Update now
              </Button>
            ) : null}
          </div>
          <Notes text={latest.notes} />
          {info.method === 'manual' ? <ManualSteps /> : null}
        </div>
      ) : null}
    </Section>
  )
}

// Always open on the page. The saved address of the deploy hook is never filled in or shown in full, since some
// platforms keep a secret in it; like the token, a new one replaces it and an empty field keeps it. The page
// gives the form a new key whenever the saved method changes, so it starts again from it.
function MethodForm({ info }: { info: UpdateInfo }) {
  const queryClient = useQueryClient()
  const [draft, setDraft] = useState<MethodDraft>(() => methodDraft(info))
  const [error, setError] = useState<string | null>(null)
  const save = useMutation({ mutationFn: saveUpdateSettings })
  const change = methodChange(draft, info)
  const site = hookSite(info.hook_url)

  function update(next: Partial<MethodDraft>) {
    setDraft((current) => ({ ...current, ...next }))
    setError(null)
  }

  async function submit() {
    const problem = validateMethodDraft(draft, info)
    if (problem) {
      setError(problem)
      return
    }
    if (!change) return
    try {
      const next = await save.mutateAsync(change)
      queryClient.setQueryData(updatesKey, next)
      toast.success('Saved how this server updates.')
    } catch (caught) {
      setError(errorMessage(caught))
    }
  }

  return (
    <form className="form method-form" onSubmit={(event: FormEvent) => event.preventDefault()} noValidate>
      <Field>
        <FieldLabel className="visually-hidden">How this server updates</FieldLabel>
        <RadioGroup value={draft.method} onValueChange={(value) => value && update({ method: value as UpdateMethod })}>
          {info.methods.map((m) => (
            <Field key={m}>
              <Radio value={m}>
                <RadioIndicator />
              </Radio>
              <div className="choice-text">
                <FieldLabel>{METHOD_LABEL[m]}</FieldLabel>
                <FieldDescription>{describeMethod(m)}</FieldDescription>
                {m === 'container' ? (
                  <FieldDescription>
                    <StatusBadge tone={info.updater_running ? 'positive' : 'warning'}>
                      {info.updater_running ? 'Running' : 'Not running'}
                    </StatusBadge>{' '}
                    The update container can control Docker on this server: whoever takes it over could take over the
                    server. Remove it from the compose file to update by hand instead.
                  </FieldDescription>
                ) : null}
              </div>
            </Field>
          ))}
        </RadioGroup>
      </Field>
      {draft.method === 'hook' ? (
        <div className="method-hook">
          <Field invalid={error ? true : undefined}>
            <FieldLabel>Address of the deploy hook</FieldLabel>
            <Input
              value={draft.url}
              placeholder={site ? 'Saved; enter a new one to replace it' : 'https://coolify.example.com/api/v1/deploy?uuid=…'}
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              onValueChange={(value) => update({ url: value })}
            />
            {site ? (
              <FieldDescription>
                The saved address goes to <code>{site}</code>.
              </FieldDescription>
            ) : null}
            <FieldDescription>
              OwnMail calls this address to have your hosting platform download the newest version and restart. On Coolify,
              it's the deploy webhook of the resource. Only where it goes is shown again, since it can hold a secret.
            </FieldDescription>
            {error ? <FieldError match>{error}</FieldError> : null}
          </Field>
          <Field>
            <FieldLabel>Token</FieldLabel>
            <Input
              type="password"
              value={draft.token}
              placeholder={info.hook_token ? 'Saved; enter a new one to replace it' : 'Optional'}
              autoComplete="off"
              onValueChange={(value) => update({ token: value, removeToken: false })}
            />
            <FieldDescription>
              Sent along so the platform knows the call is allowed. It is kept secret and never shown again, and goes only to
              the place it was saved for: when the address goes somewhere else, enter the token again or remove it.
            </FieldDescription>
          </Field>
          {info.hook_token && !draft.token ? (
            <Field className="setting-switch">
              <Switch checked={draft.removeToken} onCheckedChange={(next) => update({ removeToken: next === true })}>
                <SwitchThumb />
              </Switch>
              <div className="choice-text">
                <FieldLabel>Remove the saved token</FieldLabel>
              </div>
            </Field>
          ) : null}
        </div>
      ) : error ? (
        <p className="form-error" role="alert">
          {error}
        </p>
      ) : null}
      <div className="form-actions">
        {change ? (
          <Button
            onClick={() => {
              setDraft(methodDraft(info))
              setError(null)
            }}
          >
            Undo changes
          </Button>
        ) : null}
        <Button type="submit" data-variant="solid" disabled={!change} pendingAnnouncement="Saving" onClick={submit}>
          Save
        </Button>
      </div>
    </form>
  )
}

function MethodSection({ info }: { info: UpdateInfo }) {
  const site = hookSite(info.hook_url)
  return (
    <Section title="How this server updates" description="What happens when you choose Update now.">
      <p className="method-current">
        Now: <strong>{METHOD_LABEL[info.method]}</strong>
        {info.method === 'hook' ? (
          <span className="muted">
            {' '}
            · calls <code>{site}</code> {info.hook_token ? 'with a saved token' : 'without a token'}
          </span>
        ) : null}
      </p>
      <MethodForm key={`${info.method} ${info.hook_url} ${info.hook_token}`} info={info} />
      {info.method === 'manual' && !info.available ? <ManualSteps /> : null}
    </Section>
  )
}

function LastSection({ last }: { last: UpdateResult }) {
  const badge = resultBadge(last.state)
  return (
    <Section title="Last update">
      <div className="update-last">
        <div className="update-last-head">
          <StatusBadge tone={badge.tone}>{badge.label}</StatusBadge>
          <span>
            {last.from ? `${last.from} → ` : ''}
            {last.version}
          </span>
          <span className="muted">{formatDateTime(last.finished_at ?? last.started_at)}</span>
        </div>
        <p>{last.message}</p>
      </div>
    </Section>
  )
}

function CheckSection({ info }: { info: UpdateInfo }) {
  const queryClient = useQueryClient()
  const save = useMutation({ mutationFn: saveUpdateSettings, meta: { errorToast: true } })
  async function toggle(next: boolean) {
    const result = await save.mutateAsync({ check: next }).catch(() => null)
    if (result) queryClient.setQueryData(updatesKey, result)
  }
  return (
    <Section title="Looking for new versions">
      <Field className="setting-switch">
        <Switch checked={info.check_enabled} disabled={info.check_locked || save.isPending} onCheckedChange={(next) => toggle(next === true)}>
          <SwitchThumb />
        </Switch>
        <div className="choice-text">
          <FieldLabel>Look for new versions every 6 hours</FieldLabel>
          <FieldDescription>
            {info.check_locked
              ? 'Turned off when the server was started, so it can’t be turned on here.'
              : 'OwnMail asks the list of its published versions. Nothing about this server is sent.'}
          </FieldDescription>
        </div>
      </Field>
    </Section>
  )
}

export function UpdatesSection() {
  // Asked again whenever the page opens: the server may have looked meanwhile.
  const updates = useQuery({ ...updatesQuery, refetchOnMount: 'always' })
  if (updates.status === 'pending') return <LoadingState label="Loading updates…" />
  if (updates.status === 'error') {
    return <ErrorState title="Couldn't load the updates" message={errorMessage(updates.error)} onRetry={() => updates.refetch()} />
  }
  const info = updates.data
  return (
    <>
      <VersionSection info={info} />
      {info.last ? <LastSection last={info.last} /> : null}
      {info.development ? null : <MethodSection info={info} />}
      {info.development ? null : <CheckSection info={info} />}
    </>
  )
}
