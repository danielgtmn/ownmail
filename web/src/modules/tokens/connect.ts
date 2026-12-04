import { request } from '../../shared/api/index.ts'
import type { TokenAccess } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

// Programs that connect by signing in (OAuth): the authorization server sends the browser to /admin/ with
// ?return_to=<its address> to sign in first, then with ?request=<id> to ask, or with ?error=… when the program's
// request can't go back to it.

const AUTHORIZE_PATH = '/api/oauth/oauth2/authorize?'

export type ConnectStep =
  | { kind: 'none' }
  | { kind: 'return'; to: string }
  | { kind: 'request'; id: string }
  | { kind: 'error'; message: string }

// connectStep reads what the address asks for. return_to is only followed back to the authorization server, so the
// sign-in page can't be used to send people elsewhere.
export function connectStep(search: string): ConnectStep {
  const q = new URLSearchParams(search)
  const to = q.get('return_to')
  if (to && to.startsWith(AUTHORIZE_PATH)) return { kind: 'return', to }
  const id = q.get('request')
  if (id) return { kind: 'request', id }
  if (q.get('error')) {
    return { kind: 'error', message: q.get('error_description') || t({ defaultMessage: 'The program’s request is not valid.' }) }
  }
  return { kind: 'none' }
}

export type Program = { id: string; name: string; site?: string; self_registered: boolean }

export type ConnectRequest = {
  program: Program
  return_to: string
  access: TokenAccess | ''
  may_forward_outside: boolean
}

export type ConnectDecision = { accept: boolean; access?: TokenAccess; may_forward_outside?: boolean }

export type ConnectedProgram = {
  program: Program
  access: TokenAccess
  may_forward_outside: boolean
  connected_at: string
}

export const connectedProgramsKey = ['connected-programs'] as const

export const getConnectRequest = (id: string) => request<ConnectRequest>(`/connect/requests/${encodeURIComponent(id)}`)

export const decideConnectRequest = (id: string, decision: ConnectDecision) =>
  request<{ redirect_to: string }>(`/connect/requests/${encodeURIComponent(id)}`, { method: 'POST', body: decision })

export async function listConnectedPrograms(): Promise<ConnectedProgram[]> {
  return (await request<ConnectedProgram[] | null>('/connect/programs')) ?? []
}

export const disconnectProgram = (id: string) =>
  request<void>('/connect/programs/disconnect', { method: 'POST', body: { id } })
