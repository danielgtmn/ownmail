import type { Mailbox } from '../../modules/mail/types.ts'
import { request } from '../../shared/api/index.ts'

// Every mailbox of the server with how much it stores and whether it may send (GET /api/mail/mailboxes). Only
// the start page needs all of them at once; the mail pages load them per domain (mailKeys.mailboxes).
export const allMailboxesKey = ['mail', 'all-mailboxes'] as const

export async function listAllMailboxes(): Promise<Mailbox[]> {
  return (await request<Mailbox[] | null>('/mail/mailboxes')) ?? []
}

// The keys and loaders the start page shares with other pages (one key, one loader).
export const backupsKey = ['backups'] as const
export const activityKey = (limit: number) => ['activity', limit] as const
