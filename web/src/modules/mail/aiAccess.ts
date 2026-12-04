import { toast } from '@ui-sdk/react/toast'
import { wentThrough } from '../../shared/query/index.ts'
import type { MailDomain, Mailbox } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

// Older servers don't send may_use_ai: then it is allowed.
export const mayUseAI = (item: Pick<Mailbox | MailDomain, 'may_use_ai'>) => item.may_use_ai !== false

// The line under the mailbox's switch: what the switch does, or why it has no effect now.
export function mailboxAIText(mailbox: Pick<Mailbox, 'kind' | 'domain'>, domainAllowed: boolean): string {
  if (!domainAllowed) return t({ defaultMessage: 'Turned off for every mailbox of {domain}.' }, { domain: mailbox.domain })
  // Nobody signs in to a shared mailbox or a room or equipment: only the people with access.
  return mailbox.kind !== 'personal'
    ? t({ defaultMessage: "Programs such as AI assistants of the people with access can read and organise this mailbox's mail." })
    : t({ defaultMessage: "Programs such as AI assistants can read and organise this mailbox's mail with an app password." })
}

// changeAIAccess saves the switch and says so when it went through. save sends the change: the
// component's mutation, which shows a failure itself (meta.errorToast) and refreshes the page when it
// settles.
export async function changeAIAccess(
  name: string,
  allowed: boolean,
  save: (allowed: boolean) => Promise<unknown>,
): Promise<boolean> {
  if (!(await wentThrough(save(allowed)))) return false
  toast.success(allowed ? t({ defaultMessage: 'Connected programs may use {name} again.' }, { name }) : t({ defaultMessage: 'Connected programs can no longer use {name}.' }, { name }))
  return true
}
