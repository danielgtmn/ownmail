import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { toast } from '@ui-sdk/react/toast'
import { formatDateTime } from '../shared/format/index.ts'
import { useMutation, useQuery, wentThrough } from '../shared/query/index.ts'
import { copyText, Section } from '../shared/ui/index.ts'
import { APP_PASSWORD_PLACEHOLDER, claudeCommand, programName, programSettings, rightsText } from './aiPrograms.ts'
import {
  accountErrorMessage,
  isSessionEnded,
  loadConnectedPrograms,
  removeConnectedProgram,
  type AIPrograms,
  type ConnectedProgram,
} from './api.ts'
import { connectedProgramsKey } from './queries.ts'
import { t } from '../shared/i18n/index.ts'

// AI programs: those connected to the mailbox (with what they may do), and the address and example settings
// for programs set up by hand with an app password.
export function AIProgramsSection({
  ai,
  onCreateAppPassword,
}: {
  ai: AIPrograms
  // Opens the dialog that creates an app password; absent when the server can't create them.
  onCreateAppPassword?: () => void
}) {
  const programs = useQuery({ queryKey: connectedProgramsKey, queryFn: loadConnectedPrograms, enabled: ai.allowed })
  const remove = useMutation({
    mutationFn: (program: ConnectedProgram) => removeConnectedProgram(program.id),
    // A session that ended leads back to signing in; nothing to say then.
    meta: { errorToast: (err) => (isSessionEnded(err) ? null : accountErrorMessage(err)) },
  })

  if (!ai.allowed) {
    return (
      <Section title={t({ defaultMessage: 'Connected programs' })} description={t({ defaultMessage: 'Programs such as AI assistants that read and organise your mail.' })}>
        <p className="muted account-empty">
          {t({ defaultMessage: 'The people who manage your mail turned this off for your mailbox. Ask them if you need it.' })}
        </p>
      </Section>
    )
  }

  async function disconnect(program: ConnectedProgram) {
    const yes = await confirm({
      title: t({ defaultMessage: 'Remove {name}?' }, { name: program.name }),
      description: t({ defaultMessage: "It can't use your mailbox any more, at once. To use it again, connect it again from the program." }),
      confirmLabel: t({ defaultMessage: 'Remove program' }),
      cancelLabel: t({ defaultMessage: 'Keep it' }),
    })
    if (!yes) return
    if (await wentThrough(remove.mutateAsync(program))) toast.success(t({ defaultMessage: '{name} was removed.' }, { name: program.name }))
  }

  const listError = programs.isError && !isSessionEnded(programs.error) ? accountErrorMessage(programs.error) : ''
  const examples = [
    { label: t({ defaultMessage: 'Claude Code' }), value: claudeCommand(ai.url) },
    { label: t({ defaultMessage: 'Other programs' }), value: programSettings(ai.url) },
  ]
  return (
    <Section
      title={t({ defaultMessage: 'Connected programs' })}
      description={t({ defaultMessage: 'An AI assistant can search and read your mail, and that of mailboxes you have access to. What else it may do, you decide when you connect it.' })}
    >
      <div className="account-apps">
        <h4 className="account-collection-title">{t({ defaultMessage: 'Connected now' })}</h4>
        {listError ? (
          <p className="form-error" role="alert">
            {listError}
          </p>
        ) : programs.data ? (
          <ConnectedProgramsList programs={programs.data} onRemove={(program) => void disconnect(program)} />
        ) : (
          <p className="muted account-empty">{t({ defaultMessage: 'Loading…' })}</p>
        )}
      </div>
      <p className="muted">
        {t({ defaultMessage: 'To connect a program such as Claude or ChatGPT, give it the address below. It sends you here to sign in and choose what it may do.' })}
      </p>
      <dl className="account-client">
        <div>
          <dt>{t({ defaultMessage: 'Address' })}</dt>
          <dd>
            <code>{ai.url}</code>
            <Button className="copy-button" onClick={() => copyText(ai.url)}>
              {t({ defaultMessage: 'Copy' })}<span className="visually-hidden"> {t({ defaultMessage: 'address for programs' })}</span>
            </Button>
          </dd>
        </div>
        <div>
          <dt>{t({ defaultMessage: 'Set up by hand' })}</dt>
          <dd className="account-by-hand">
            <span>
              {t({
                defaultMessage:
                  'Programs you set up yourself use an app password of their own; delete it to cut the program off. They may do everything, including sending mail.',
              })}
            </span>
            {onCreateAppPassword ? (
              <Button onClick={onCreateAppPassword}>
                {t({ defaultMessage: 'Add app password' })}<span className="visually-hidden"> {t({ defaultMessage: 'for a program' })}</span>
              </Button>
            ) : null}
          </dd>
        </div>
      </dl>
      {examples.map((example) => (
        <div className="account-example" key={example.label}>
          <div className="account-example-head">
            <strong>{example.label}</strong>
            <Button className="copy-button" onClick={() => copyText(example.value)}>
              {t({ defaultMessage: 'Copy' })}<span className="visually-hidden"> {t({ defaultMessage: 'setting for {label}' }, { label: example.label })}</span>
            </Button>
          </div>
          <pre>
            <code>{example.value}</code>
          </pre>
        </div>
      ))}
      <p className="muted">
        {t(
          {
            defaultMessage:
              'Replace {placeholder} with the app password. Mail can contain text written to mislead an assistant: check what it suggests before you let it move, delete or send mail.',
          },
          { placeholder: APP_PASSWORD_PLACEHOLDER },
        )}
      </p>
    </Section>
  )
}

export function ConnectedProgramsList({
  programs,
  onRemove,
}: {
  programs: ConnectedProgram[]
  onRemove: (program: ConnectedProgram) => void
}) {
  if (programs.length === 0) {
    return (
      <p className="muted account-empty">
        {t({ defaultMessage: 'No programs connected yet. When you connect one, it shows up here and you can remove it again.' })}
      </p>
    )
  }
  return (
    <ul aria-label={t({ defaultMessage: 'Connected programs' })}>
      {programs.map((program) => (
        <li className="account-app" key={program.id}>
          <div className="account-app-main">
            <strong>{programName(program)}</strong>
            <ul className="record-facts">
              <li>{program.host}</li>
              <li>{rightsText(program.rights)}</li>
              <li>{t({ defaultMessage: 'Connected {when}' }, { when: formatDateTime(program.created_at) })}</li>
              <li>{program.last_used_at ? `Last used ${formatDateTime(program.last_used_at)}` : t({ defaultMessage: 'Not used yet' })}</li>
            </ul>
          </div>
          <Button data-variant="destructive" pendingAnnouncement={t({ defaultMessage: 'Removing' })} onClick={() => onRemove(program)}>
            {t({ defaultMessage: 'Remove' })}<span className="visually-hidden"> {program.name}</span>
          </Button>
        </li>
      ))}
    </ul>
  )
}
