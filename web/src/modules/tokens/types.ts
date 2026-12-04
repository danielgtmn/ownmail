export type TokenAccess = 'read' | 'write'

export type Token = {
  id: string
  name: string
  access: TokenAccess
  created_at: string
  last_used_at: string | null
  expires_at: string | null
  expired: boolean
  // With write access: may make forwarding and forwarding addresses lead outside this server's domains.
  may_forward_outside: boolean
}

export type CreatedToken = Token & { token: string }

export type NewToken = {
  name: string
  access: TokenAccess
  expires_in_days: number | null
  may_forward_outside: boolean
}
