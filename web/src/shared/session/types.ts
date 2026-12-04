// A signed-in administrator. They manage the whole server (all_domains) or only the domains listed; mailbox
// owners never sign in here.
export type Admin = {
  id: string
  email: string
  created_at: string
  all_domains: boolean
  domains: string[]
  // Signs in with a code from an authenticator app after the password.
  two_factor: boolean
  // Gets a mail when something on the server needs an administrator.
  notices: boolean
}

export type SessionInfo = {
  setup_required: boolean
  admin: Admin | null
}
