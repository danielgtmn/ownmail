import { confirm } from '@ui-sdk/react/alert-dialog'

// Asks before the account page takes over filters written in a mail program.
export function confirmReplace(): Promise<boolean> {
  return confirm({
    title: 'Replace the filters from your mail program?',
    description:
      'The filters written in your mail program stop working once you save here, and only what you set on this page is used. Your mail program may still show its old filters.',
    confirmLabel: 'Replace them',
    cancelLabel: 'Cancel',
  })
}
