import type { ProgramRight } from './api.ts'
import { t } from '../shared/i18n/index.ts'

// The choices on the page where a program is connected, in the order shown. Read is always included.
export const programRights = (): { right: ProgramRight; label: string; description: string }[] => [
  { right: 'read', label: t({ defaultMessage: 'Read your mail' }), description: t({ defaultMessage: 'Search and read your messages and attachments. Always included.' }) },
  {
    right: 'organise',
    label: t({ defaultMessage: 'Organise your mail' }),
    description: t({ defaultMessage: 'Mark messages, move and delete them, manage folders and drafts, and turn your out-of-office reply off.' }),
  },
  {
    right: 'send-inside',
    label: t({ defaultMessage: 'Send mail within your organisation' }),
    description: t({ defaultMessage: 'Send, reply and forward to addresses of your organisation.' }),
  },
  {
    right: 'send-outside',
    label: t({ defaultMessage: 'Send mail to anyone' }),
    description: t({
      defaultMessage:
        'Send, reply and forward to any address, also outside your organisation, and turn on your out-of-office reply, which answers every sender.',
    }),
  },
]

// What the person starts with: reading only; everything else they choose.
export const DEFAULT_RIGHTS: ProgramRight[] = ['read']

// Turns a choice on or off. Read can't be turned off; sending to anyone includes sending within the organisation,
// which then can't be turned off on its own.
export function toggleRight(current: ProgramRight[], right: ProgramRight, on: boolean): ProgramRight[] {
  if (right === 'read') return current
  if (!on && right === 'send-inside' && current.includes('send-outside')) return current
  const next = new Set(current)
  next.add('read')
  if (on) next.add(right)
  else next.delete(right)
  if (next.has('send-outside')) next.add('send-inside')
  return programRights().map((r) => r.right).filter((r) => next.has(r))
}

// Whether a choice is fixed (can't be changed by the person right now).
export function rightLocked(current: ProgramRight[], right: ProgramRight): boolean {
  return right === 'read' || (right === 'send-inside' && current.includes('send-outside'))
}

// The rights of a connected program in words, for the list.
export function rightsText(rights: string[]): string {
  const organise = rights.includes('organise')
  const send = rights.includes('send-outside') ? 'anyone' : rights.includes('send-inside') ? 'inside' : 'none'
  return t(
    {
      defaultMessage:
        '{organise, select, yes {{send, select, anyone {May read, organise and send to anyone} inside {May read, organise and send within your organisation} other {May read and organise}}} other {{send, select, anyone {May read and send to anyone} inside {May read and send within your organisation} other {May read}}}}',
      description: 'What a connected program may do',
    },
    { organise: organise ? 'yes' : 'no', send },
  )
}

// A program's name, marked when the program gave it itself.
export function programName(program: { name: string; self_reported: boolean }): string {
  return program.self_reported ? t({ defaultMessage: '{name} (name given by the program)' }, { name: program.name }) : program.name
}

// The request id in the page's address (?connect=…), or null.
export function connectRequestId(search: string): string | null {
  const id = new URLSearchParams(search).get('connect')
  return id && id.trim() ? id.trim() : null
}

// Answers a request and sends the browser back to the program.
export async function answerAndReturn(
  answer: () => Promise<{ redirect_to: string }>,
  go: (url: string) => void,
): Promise<void> {
  const { redirect_to } = await answer()
  go(redirect_to)
}

// What stands in for the app password in the examples; the person puts in one of their own.
export const APP_PASSWORD_PLACEHOLDER = '<app password>'

// The command that adds the mailbox to Claude Code.
export function claudeCommand(url: string): string {
  return `claude mcp add --transport http mail ${url} --header "Authorization: Bearer ${APP_PASSWORD_PLACEHOLDER}"`
}

// The setting most other programs (Cursor, Claude Desktop with a configuration file, …) take.
export function programSettings(url: string): string {
  return JSON.stringify(
    { mcpServers: { mail: { type: 'http', url, headers: { Authorization: `Bearer ${APP_PASSWORD_PLACEHOLDER}` } } } },
    null,
    2,
  )
}
