import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { toast } from '@ui-sdk/react/toast'
import { useState } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { formatDateTime, isoTimestamp } from '../../shared/format/index.ts'
import { ADD, AREA } from '../../shared/areas/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useMutation, useQuery, wentThrough } from '../../shared/query/index.ts'
import { EmptyState, ErrorState, LoadingState, PageHeader, Section, StatusBadge } from '../../shared/ui/index.ts'
import { createToken, deleteToken, listTokens, tokensKey } from './api.ts'
import { connectedProgramsKey, disconnectProgram, listConnectedPrograms, type ConnectedProgram } from './connect.ts'
import { accessLabel, aiAddress, expiryLabel, forwardingLabel, lastUsedLabel } from './rules.ts'
import { SecretDialog } from './SecretDialog.tsx'
import { TokenFormDialog } from './TokenFormDialog.tsx'
import type { NewToken, Token } from './types.ts'

function TokenRow({ token, onDelete }: { token: Token; onDelete: (token: Token) => Promise<void> }) {
  return (
    <li className="record-row">
      <div className="record-main">
        <h3 className="record-title">{token.name}</h3>
        <ul className="record-facts">
          {token.expired ? (
            <li>
              <StatusBadge tone="warning">No longer works</StatusBadge>
            </li>
          ) : null}
          <li>{accessLabel(token.access)}</li>
          {forwardingLabel(token) ? <li>{forwardingLabel(token)}</li> : null}
          <li>
            Created <time dateTime={isoTimestamp(token.created_at)}>{formatDateTime(token.created_at)}</time>
          </li>
          <li>{lastUsedLabel(token)}</li>
          <li>{expiryLabel(token)}</li>
        </ul>
      </div>
      <div className="record-actions">
        <Button data-variant="destructive" pendingAnnouncement="Deleting" onClick={() => onDelete(token)}>
          Delete<span className="visually-hidden"> token {token.name}</span>
        </Button>
      </div>
    </li>
  )
}

// ConnectedPrograms lists the programs connected by signing in, each until it is disconnected.
function ConnectedPrograms() {
  const programs = useQuery({ queryKey: connectedProgramsKey, queryFn: listConnectedPrograms })
  const disconnect = useMutation({ mutationFn: disconnectProgram, meta: { errorToast: true } })

  async function remove(item: ConnectedProgram) {
    const yes = await confirm({
      title: `Disconnect ${item.program.name}?`,
      description: 'The program is turned away right away. To use it again, connect it again from the program.',
      confirmLabel: 'Disconnect',
      cancelLabel: 'Cancel',
    })
    if (!yes) return
    if (await wentThrough(disconnect.mutateAsync(item.program.id))) toast.success(`${item.program.name} was disconnected.`)
  }

  return (
    <Section
      title="Connected programs"
      description="Programs such as Claude or ChatGPT that you connected by signing in here, instead of with a token."
    >
      {programs.status === 'pending' ? <LoadingState label="Loading connected programs…" /> : null}
      {programs.status === 'error' ? (
        <ErrorState title="Couldn't load connected programs" message={errorMessage(programs.error)} onRetry={() => programs.refetch()} />
      ) : null}
      {programs.status === 'success' && programs.data.length === 0 ? (
        <p className="muted">
          None yet. In the program, add <code className="token-address">{aiAddress(window.location.origin)}</code> as a
          connector; it sends you here to sign in and agree.
        </p>
      ) : null}
      {programs.status === 'success' && programs.data.length > 0 ? (
        <ul className="record-list" aria-label="Connected programs">
          {programs.data.map((item) => (
            <li key={item.program.id} className="record-row">
              <div className="record-main">
                <h3 className="record-title">{item.program.name}</h3>
                <ul className="record-facts">
                  <li>{accessLabel(item.access)}</li>
                  {forwardingLabel(item) ? <li>{forwardingLabel(item)}</li> : null}
                  <li>
                    Connected <time dateTime={isoTimestamp(item.connected_at)}>{formatDateTime(item.connected_at)}</time>
                  </li>
                  {item.program.self_registered ? <li>Name given by the program itself</li> : null}
                </ul>
              </div>
              <div className="record-actions">
                <Button data-variant="destructive" pendingAnnouncement="Disconnecting" onClick={() => void remove(item)}>
                  Disconnect<span className="visually-hidden"> {item.program.name}</span>
                </Button>
              </div>
            </li>
          ))}
        </ul>
      ) : null}
    </Section>
  )
}

export function TokensPage() {
  const tokens = useQuery({ queryKey: tokensKey, queryFn: listTokens })
  const [creating, setCreating] = useState(false)
  const [secret, setSecret] = useState<string | null>(null)
  const [secretName, setSecretName] = useState('')
  // The new token is shown once from state, never kept with the mutation.
  const createNewToken = useMutation({ mutationFn: createToken, gcTime: 0 })
  const removeToken = useMutation({ mutationFn: deleteToken, meta: { errorToast: true } })
  usePageTitle(AREA.tokens)

  async function create(token: NewToken) {
    const result = await createNewToken.mutateAsync(token)
    setCreating(false)
    setSecretName(result.name)
    setSecret(result.token)
    // The answer holds the token: don't keep it with the mutation.
    createNewToken.reset()
  }

  async function remove(token: Token) {
    const yes = await confirm({
      title: `Delete ${token.name}?`,
      description: "Programs that use this token are turned away right away. This can't be undone.",
      confirmLabel: 'Delete token',
      cancelLabel: 'Cancel',
    })
    if (!yes) return
    if (await wentThrough(removeToken.mutateAsync(token.id))) toast.success(`${token.name} was deleted.`)
  }

  const addButton = (
    <Button data-variant="solid" onClick={() => setCreating(true)}>
      {ADD.token}
    </Button>
  )

  return (
    <>
      <PageHeader
        title={AREA.tokens}
        description="Let AI assistants and your own scripts manage this mail server for you, without your password."
        actions={tokens.status === 'success' && tokens.data.length > 0 ? addButton : null}
      />
      {tokens.status === 'pending' ? <LoadingState label="Loading your tokens…" /> : null}
      {tokens.status === 'error' ? (
        <ErrorState title="Couldn't load your tokens" message={errorMessage(tokens.error)} onRetry={() => tokens.refetch()} />
      ) : null}
      {tokens.status === 'success' && tokens.data.length === 0 ? (
        <EmptyState
          title="No access tokens yet"
          description="Add a token when an AI assistant or a script should manage domains and mailboxes for you."
          action={addButton}
        />
      ) : null}
      {tokens.status === 'success' && tokens.data.length > 0 ? (
        <Section title="Your tokens" description="Each one works until it expires or you delete it. Other administrators have their own.">
          <ul className="record-list" aria-label="Your access tokens">
            {tokens.data.map((token) => (
              <TokenRow key={token.id} token={token} onDelete={remove} />
            ))}
          </ul>
        </Section>
      ) : null}
      <ConnectedPrograms />
      <TokenFormDialog open={creating} onOpenChange={setCreating} onSubmit={create} />
      <SecretDialog name={secretName} secret={secret} onClose={() => setSecret(null)} />
    </>
  )
}
