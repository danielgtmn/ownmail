import { confirm } from '@ui-sdk/react/alert-dialog'
import { toast } from '@ui-sdk/react/toast'
import { wentThrough } from '../../shared/query/index.ts'
import type { BackupTarget } from './api.ts'
import { removeText } from './rules.ts'
import { t } from '../../shared/i18n/index.ts'

// removePlace asks first, with words that fit what the place is for, then removes it and says so; true
// when it was removed. save is the page's mutation, which shows a failure itself (meta.errorToast).
export async function removePlace(target: BackupTarget, save: (id: string) => Promise<unknown>): Promise<boolean> {
  const yes = await confirm({ ...removeText(target), confirmLabel: t({ defaultMessage: 'Remove place' }), cancelLabel: t({ defaultMessage: 'Cancel' }) })
  if (!yes) return false
  if (!(await wentThrough(save(target.id)))) return false
  toast.success(t({ defaultMessage: '{name} was removed.' }, { name: target.name }))
  return true
}
