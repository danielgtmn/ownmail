import { hrefFor } from '../../shared/routing/index.ts'
import type { Activity } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

// Where the thing an entry names lives now, read from the action and its target alone. Entries
// that removed the thing link nowhere.
export function activityLink({ action, target }: Pick<Activity, 'action' | 'target'>): string | null {
  if (!target || /\.delete$/.test(action)) return null
  const [area] = action.split('.')
  switch (area) {
    case 'mail': {
      // A mail domain's own entries name the domain.
      if (action.startsWith('mail.domain.')) return hrefFor('domains', target)
      if (action.startsWith('mail.organisation.')) return hrefFor('organisations')
      // Mailbox and forwarding entries name an address, the mail service's reports one when it has it
      // (else an internal id, which has no page). Others name the mail server or a spam list.
      const addressed =
        action.startsWith('mail.mailbox.') || action.startsWith('mail.alias.') || action === 'mail.delivery.not-forwarded'
      const at = target.lastIndexOf('@')
      if (!addressed || at < 0 || at === target.length - 1) return null
      return hrefFor('domains', target.slice(at + 1))
    }
    case 'admin':
      return hrefFor('admins')
    case 'settings':
      return hrefFor('settings')
    case 'update':
      return hrefFor('settings', 'updates')
    default:
      return null
  }
}

// The sentence split around where it names the target, so that part can be a link. `from` skips the
// actor at the start, whose name may contain the target's.
export function splitAtTarget(sentence: string, target: string, from = 0): [string, string, string] | null {
  const shown = target.startsWith('*@') ? t({ defaultMessage: 'all other addresses @{value}' }, { value: target.slice(2) }) : target
  const at = sentence.indexOf(shown, from)
  if (!shown || at < 0) return null
  return [sentence.slice(0, at), shown, sentence.slice(at + shown.length)]
}
