import { createContext, useContext } from 'react'
import type { Admin } from './types.ts'

export type Session = {
  admin: Admin
  refresh: () => Promise<void>
  signOut: () => Promise<void>
}

export const SessionContext = createContext<Session | null>(null)

export function useSession(): Session {
  const session = useContext(SessionContext)
  if (!session) throw new Error('useSession needs a signed-in admin.')
  return session
}
