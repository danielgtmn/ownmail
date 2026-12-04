import { confirm } from '@ui-sdk/react/alert-dialog'
import { toast } from '@ui-sdk/react/toast'
import { wentThrough } from '../../shared/query/index.ts'
import type { Admin } from '../../shared/session/index.ts'
import { accessText } from './access.ts'
import { t } from '../../shared/i18n/index.ts'

// The actions on another administrator's row. Each takes the page's mutation (`save`), which shows a
// failure itself (a toast, or next to the fields) and refreshes the page when it settles.

// removeAdmin asks first, then removes and says so; true when they were removed.
export async function removeAdmin(admin: Pick<Admin, 'id' | 'email'>, save: (id: string) => Promise<unknown>): Promise<boolean> {
  const yes = await confirm({
    title: t({ defaultMessage: 'Remove {email}?' }, { email: admin.email }),
    description: t({ defaultMessage: '{email} can no longer sign in here and is signed out everywhere. Mailboxes are not affected.' }, { email: admin.email }),
    confirmLabel: t({ defaultMessage: 'Remove administrator' }),
    cancelLabel: t({ defaultMessage: 'Cancel' }),
  })
  if (!yes) return false
  if (!(await wentThrough(save(admin.id)))) return false
  toast.success(t({ defaultMessage: '{email} was removed.' }, { email: admin.email }))
  return true
}

// changeAccess saves what they manage and says so. A failure is thrown on, for the dialog to show it.
export async function changeAccess(admin: Pick<Admin, 'email'>, save: () => Promise<Pick<Admin, 'all_domains' | 'domains'>>): Promise<void> {
  const next = await save()
  toast.success(`${admin.email}: ${accessText(next).toLowerCase()}.`)
}
