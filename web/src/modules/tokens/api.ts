import { encodeSegment, request } from '../../shared/api/index.ts'
import type { CreatedToken, NewToken, Token } from './types.ts'

export const tokensKey = ['tokens'] as const

export async function listTokens(): Promise<Token[]> {
  return (await request<Token[] | null>('/tokens')) ?? []
}

export const createToken = (token: NewToken) => request<CreatedToken>('/tokens', { method: 'POST', body: token })

export const deleteToken = (id: string) => request<void>(`/tokens/${encodeSegment(id)}`, { method: 'DELETE' })
