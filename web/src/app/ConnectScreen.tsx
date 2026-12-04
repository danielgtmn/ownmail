import { Button } from '@ui-sdk/react/button'
import { Checkbox, CheckboxIndicator } from '@ui-sdk/react/checkbox'
import { Field, FieldDescription, FieldLabel } from '@ui-sdk/react/field'
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/react/radio'
import { useState } from 'react'
import { errorMessage } from '../shared/api/index.ts'
import { usePageTitle } from '../shared/hooks/index.ts'
import { useQuery } from '../shared/query/index.ts'
import { ErrorState, LoadingState } from '../shared/ui/index.ts'
import { decideConnectRequest, getConnectRequest, type ConnectRequest } from '../modules/tokens/connect.ts'
import type { TokenAccess } from '../modules/tokens/types.ts'
import { Brand } from './Brand.tsx'
import { FormattedMessage, t } from '../shared/i18n/index.ts'

// ConnectScreen asks the signed-in administrator whether a program may manage the server for them, and what it
// may do, like an access token. The answer sends the browser back to the program.
export function ConnectScreen({ id }: { id: string }) {
  usePageTitle(t({ defaultMessage: 'Connect a program' }))
  const pending = useQuery({ queryKey: ['connect-request', id], queryFn: () => getConnectRequest(id), retry: false })
  return (
    <div className="gate">
      <div className="gate-card connect-card">
        <div className="gate-head">
          <Brand />
        </div>
        {pending.status === 'pending' ? <LoadingState label={t({ defaultMessage: 'Loading the request…' })} /> : null}
        {pending.status === 'error' ? (
          <ErrorState title={t({ defaultMessage: "This request can't be answered" })} message={errorMessage(pending.error)} />
        ) : null}
        {pending.status === 'success' ? <ConnectForm id={id} request={pending.data} /> : null}
      </div>
    </div>
  )
}

function ConnectForm({ id, request }: { id: string; request: ConnectRequest }) {
  const [access, setAccess] = useState<TokenAccess>(request.access || 'read')
  const [forwardOutside, setForwardOutside] = useState(request.may_forward_outside)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const { program } = request

  async function answer(accept: boolean) {
    setBusy(true)
    setError(null)
    try {
      const result = await decideConnectRequest(
        id,
        accept ? { accept, access, may_forward_outside: access === 'write' && forwardOutside } : { accept },
      )
      window.location.assign(result.redirect_to)
    } catch (caught) {
      setError(errorMessage(caught))
      setBusy(false)
    }
  }

  return (
    <div className="form">
      <div className="gate-head">
        <h1>{t({ defaultMessage: 'Connect {name}?' }, { name: program.name })}</h1>
        <p className="muted">
          {t({ defaultMessage: "It will manage this mail server for you, as you, until you disconnect it under Access tokens. It can't read mail, see or set passwords, or add administrators." })}
        </p>
      </div>
      <ul className="connect-facts">
        <li>
          {program.site ? (
            <FormattedMessage
              defaultMessage="The program calls itself <b>{name}</b> ({site})."
              values={{ name: program.name, site: program.site, b: (chunks) => <strong>{chunks}</strong> }}
            />
          ) : (
            <FormattedMessage defaultMessage="The program calls itself <b>{name}</b>." values={{ name: program.name, b: (chunks) => <strong>{chunks}</strong> }} />
          )}
          {program.self_registered ? ' ' + t({ defaultMessage: 'It registered itself, so this name is not checked.' }) : ''}
        </li>
        <li>
          <FormattedMessage
            defaultMessage="After you answer, you go back to <b>{host}</b>."
            values={{ host: request.return_to, b: (chunks) => <strong>{chunks}</strong> }}
          />
        </li>
      </ul>
      <Field>
        <FieldLabel>{t({ defaultMessage: 'What it may do' })}</FieldLabel>
        <RadioGroup value={access} onValueChange={(value) => value && setAccess(value as TokenAccess)}>
          <Field>
            <Radio value="read">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>{t({ defaultMessage: 'Read only' })}</FieldLabel>
              <FieldDescription>{t({ defaultMessage: "Can look at domains, mailboxes, settings and the activity, but can't change anything." })}</FieldDescription>
            </div>
          </Field>
          <Field>
            <Radio value="write">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>{t({ defaultMessage: 'Read and change' })}</FieldLabel>
              <FieldDescription>{t({ defaultMessage: 'Can also add and delete domains and mailboxes and change settings, like you.' })}</FieldDescription>
            </div>
          </Field>
        </RadioGroup>
      </Field>
      {access === 'write' ? (
        <Field className="token-outside">
          <Checkbox checked={forwardOutside} onCheckedChange={(next) => setForwardOutside(next === true)}>
            <CheckboxIndicator />
          </Checkbox>
          <div className="choice-text">
            <FieldLabel>{t({ defaultMessage: 'May forward mail to outside addresses' })}</FieldLabel>
            <FieldDescription>
              {t({ defaultMessage: 'Lets it make mailboxes and forwarding addresses send mail on to addresses outside this server. Leave this off unless the program needs it.' })}
            </FieldDescription>
          </div>
        </Field>
      ) : null}
      {error ? (
        <p className="form-error" role="alert">
          {error}
        </p>
      ) : null}
      <div className="form-actions">
        <Button disabled={busy} onClick={() => void answer(false)}>
          {t({ defaultMessage: "Don't connect" })}
        </Button>
        <Button data-variant="solid" disabled={busy} onClick={() => void answer(true)}>
          {busy ? t({ defaultMessage: 'Connecting…' }) : t({ defaultMessage: 'Connect' })}
        </Button>
      </div>
    </div>
  )
}

// ConnectError is shown when a program's request can't even go back to it (an unknown program or a wrong return
// address).
export function ConnectError({ message }: { message: string }) {
  usePageTitle(t({ defaultMessage: 'Connect a program' }))
  return (
    <div className="gate">
      <div className="gate-card">
        <div className="gate-head">
          <Brand />
        </div>
        <ErrorState title={t({ defaultMessage: "The program can't be connected" })} message={message} />
      </div>
    </div>
  )
}
