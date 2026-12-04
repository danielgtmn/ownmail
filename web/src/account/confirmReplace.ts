import { confirm } from '@ui-sdk/react/alert-dialog'
import { t } from '../shared/i18n/index.ts'

// Asks before the account page takes over filters written in a mail program.
export function confirmReplace(): Promise<boolean> {
  return confirm({
    title: t({ defaultMessage: 'Replace the filters from your mail program?' }),
    description:
      t({ defaultMessage: 'The filters written in your mail program stop working once you save here, and only what you set on this page is used. Your mail program may still show its old filters.' }),
    confirmLabel: t({ defaultMessage: 'Replace them' }),
    cancelLabel: t({ defaultMessage: 'Cancel' }),
  })
}
