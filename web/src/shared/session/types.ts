// A signed-in administrator. Every admin manages everything; mailbox owners never sign in here.
export type Admin = {
  id: string
  email: string
  created_at: string
  // Signs in with a code from an authenticator app after the password.
  two_factor: boolean
}

export type SessionInfo = {
  setup_required: boolean
  admin: Admin | null
}
