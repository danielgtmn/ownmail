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

// ConnectScreen asks the signed-in administrator whether a program may manage the server for them, and what it
// may do, like an access token. The answer sends the browser back to the program.
export function ConnectScreen({ id }: { id: string }) {
  usePageTitle('Connect a program')
  const pending = useQuery({ queryKey: ['connect-request', id], queryFn: () => getConnectRequest(id), retry: false })
  return (
    <div className="gate">
      <div className="gate-card connect-card">
        <div className="gate-head">
          <Brand />
        </div>
        {pending.status === 'pending' ? <LoadingState label="Loading the request…" /> : null}
        {pending.status === 'error' ? (
          <ErrorState title="This request can't be answered" message={errorMessage(pending.error)} />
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
        <h1>Connect {program.name}?</h1>
        <p className="muted">
          It will manage this mail server for you, as you, until you disconnect it under Access tokens. It can't read mail,
          see or set passwords, or add administrators.
        </p>
      </div>
      <ul className="connect-facts">
        <li>
          The program calls itself <strong>{program.name}</strong>
          {program.site ? ` (${program.site})` : ''}.
          {program.self_registered ? ' It registered itself, so this name is not checked.' : ''}
        </li>
        <li>
          After you answer, you go back to <strong>{request.return_to}</strong>.
        </li>
      </ul>
      <Field>
        <FieldLabel>What it may do</FieldLabel>
        <RadioGroup value={access} onValueChange={(value) => value && setAccess(value as TokenAccess)}>
          <Field>
            <Radio value="read">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>Read only</FieldLabel>
              <FieldDescription>Can look at domains, mailboxes, settings and the activity, but can't change anything.</FieldDescription>
            </div>
          </Field>
          <Field>
            <Radio value="write">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>Read and change</FieldLabel>
              <FieldDescription>Can also add and delete domains and mailboxes and change settings, like you.</FieldDescription>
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
            <FieldLabel>May forward mail to outside addresses</FieldLabel>
            <FieldDescription>
              Lets it make mailboxes and forwarding addresses send mail on to addresses outside this server. Leave this off
              unless the program needs it.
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
          Don't connect
        </Button>
        <Button data-variant="solid" disabled={busy} onClick={() => void answer(true)}>
          {busy ? 'Connecting…' : 'Connect'}
        </Button>
      </div>
    </div>
  )
}

// ConnectError is shown when a program's request can't even go back to it (an unknown program or a wrong return
// address).
export function ConnectError({ message }: { message: string }) {
  usePageTitle('Connect a program')
  return (
    <div className="gate">
      <div className="gate-card">
        <div className="gate-head">
          <Brand />
        </div>
        <ErrorState title="The program can't be connected" message={message} />
      </div>
    </div>
  )
}
