// A signed-in administrator. Every admin manages everything; mailbox owners never sign in here.
export type Admin = {
  id: string
  email: string
  created_at: string
}

export type SessionInfo = {
  setup_required: boolean
  admin: Admin | null
}
