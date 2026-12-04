import { confirm } from '@ui-sdk/react/alert-dialog'
import { toast } from '@ui-sdk/react/toast'
import { wentThrough } from '../../shared/query/index.ts'
import type { Mailbox } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

// changeMailboxBackup leaves a mailbox out of backups (after asking) or
// takes it in again (at once). False when the person said no.
// save sends the change: the component's mutation, which shows a failure
// itself (meta.errorToast) and refreshes the page when it settles.
export async function changeMailboxBackup(
  mailbox: Pick<Mailbox, 'id' | 'address'>,
  excluded: boolean,
  save: (excluded: boolean) => Promise<unknown>,
): Promise<boolean> {
  if (excluded) {
    const yes = await confirm({
      title: t({ defaultMessage: 'Leave {address} out of backups?' }, { address: mailbox.address }),
      description:
        t({ defaultMessage: "Its mail, calendars and contacts won't be in backups made from now on, so they can't be brought back from there. Backups made before keep what they hold." }),
      confirmLabel: t({ defaultMessage: 'Leave out' }),
      cancelLabel: t({ defaultMessage: 'Cancel' }),
    })
    if (!yes) return false
  }
  if (await wentThrough(save(excluded))) {
    toast.success(
      excluded
        ? t({ defaultMessage: '{address} is left out of backups from now on.' }, { address: mailbox.address })
        : t({ defaultMessage: '{address} is backed up again from the next backup on.' }, { address: mailbox.address }),
    )
  }
  return true
}
