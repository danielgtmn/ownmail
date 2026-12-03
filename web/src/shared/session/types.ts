// A signed-in administrator. They manage the whole server (all_domains) or only the domains listed; mailbox
// owners never sign in here.
export type Admin = {
  id: string
  email: string
  created_at: string
  all_domains: boolean
  domains: string[]
}

export type SessionInfo = {
  setup_required: boolean
  admin: Admin | null
}
