import type { UpdateInfo, UpdateMethod, UpdateResult, UpdateSettingsChange } from '../../shared/updates/index.ts'
import { t } from '../../shared/i18n/index.ts'

export function describeMethod(method: UpdateMethod): string {
  switch (method) {
    case 'container':
      return t({
        defaultMessage:
          'A second container on this server replaces OwnMail with the new version, keeps all settings and mail, and goes back to the old version if the new one doesn’t start properly.',
      })
    case 'hook':
      return t({ defaultMessage: 'OwnMail calls an address of your hosting platform, such as Coolify, which downloads the newest version and restarts the server.' })
  }
  return t({ defaultMessage: 'OwnMail tells you when a new version is out; you install it yourself.' })
}

const RESULT = (): Record<UpdateResult['state'], { tone: 'positive' | 'warning' | 'neutral'; label: string }> => ({
  requested: { tone: 'neutral', label: t({ defaultMessage: 'Waiting' }) },
  running: { tone: 'neutral', label: t({ defaultMessage: 'Updating' }) },
  done: { tone: 'positive', label: t({ defaultMessage: 'Updated' }) },
  failed: { tone: 'warning', label: t({ defaultMessage: 'Not updated' }) },
  rolled_back: { tone: 'warning', label: t({ defaultMessage: 'Went back' }) },
})

export function resultBadge(state: UpdateResult['state']): { tone: 'positive' | 'warning' | 'neutral'; label: string } {
  return RESULT()[state] ?? { tone: 'neutral', label: state }
}

// The deploy hook's address: a full web address without a user name or password.
export function validateHookUrl(value: string): string | null {
  if (!value) return t({ defaultMessage: 'Enter the address of the deploy hook.' })
  let url: URL
  try {
    url = new URL(value)
  } catch {
    return t({ defaultMessage: 'Enter the full address, starting with https://.' })
  }
  if (url.protocol !== 'https:' && url.protocol !== 'http:') return t({ defaultMessage: 'Enter the full address, starting with https://.' })
  if (url.username || url.password) return t({ defaultMessage: 'Leave the user name and password out; put a token in its own field.' })
  if (url.hash) return t({ defaultMessage: 'Leave out the part after #.' })
  return null
}

/** Where a deploy hook's address goes: its scheme and host, without the path and query where some platforms
 * keep a secret. */
export function hookSite(value: string): string {
  try {
    const url = new URL(value)
    return url.host ? `${url.protocol}//${url.host}` : ''
  } catch {
    return ''
  }
}

// The inline form for how this server updates. The saved address and token are never filled in: a new one
// replaces them, an empty field keeps them.
export type MethodDraft = { method: UpdateMethod; url: string; token: string; removeToken: boolean }

export function methodDraft(info: UpdateInfo): MethodDraft {
  return { method: info.method, url: '', token: '', removeToken: false }
}

/** What saving the draft sends; null when nothing would change. */
export function methodChange(draft: MethodDraft, info: UpdateInfo): UpdateSettingsChange | null {
  const change: UpdateSettingsChange = { method: draft.method }
  if (draft.method === 'hook') {
    const url = draft.url.trim()
    const token = draft.token.trim()
    if (url) change.hook_url = url
    if (token) change.hook_token = token
    else if (draft.removeToken && info.hook_token) change.hook_token = ''
  }
  return draft.method === info.method && Object.keys(change).length === 1 ? null : change
}

/** A problem with the draft, shown at the address field, or null. */
export function validateMethodDraft(draft: MethodDraft, info: UpdateInfo): string | null {
  if (draft.method !== 'hook') return null
  const url = draft.url.trim()
  if (!url && info.hook_url) return null
  return validateHookUrl(url)
}

export type NotesBlock = { kind: 'heading'; text: string } | { kind: 'items'; items: string[] } | { kind: 'text'; text: string }

// The release notes as headings, lists and paragraphs, up to the image section (which only the update
// container reads).
export function notesBlocks(notes: string): NotesBlock[] {
  const blocks: NotesBlock[] = []
  for (const raw of notes.split(/\r?\n/)) {
    const line = raw.trim()
    if (/^#{1,6}\s+image$/i.test(line) || line.startsWith('Image: ')) break
    if (!line) continue
    const heading = /^#{1,6}\s+(.*)$/.exec(line)
    const item = /^[-*]\s+(.*)$/.exec(line)
    const last = blocks[blocks.length - 1]
    if (heading) blocks.push({ kind: 'heading', text: heading[1] })
    else if (item && last?.kind === 'items') last.items.push(item[1])
    else if (item) blocks.push({ kind: 'items', items: [item[1]] })
    else blocks.push({ kind: 'text', text: line.replace(/\*\*/g, '') })
  }
  return blocks
}
