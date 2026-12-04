import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { toast } from '@ui-sdk/react/toast'
import { errorMessage, isSavedButNotApplied } from '../../shared/api/index.ts'
import { formatDate } from '../../shared/format/index.ts'
import { useMutation } from '../../shared/query/index.ts'
import { Section } from '../../shared/ui/index.ts'
import { cancelDKIMKeyChange, startDKIMKeyChange } from './api.ts'
import type { MailDomain } from './types.ts'
import { FormattedMessage, t } from '../../shared/i18n/index.ts'

// SignatureKeySection changes the key that signs the domain's mail: a new key waits until its DNS record
// is visible, then it signs and the old one is replaced (the records above show both meanwhile).
export function SignatureKeySection({ mail }: { mail: MailDomain }) {
  const change = mail.dkim_change ?? null
  const start = useMutation({ mutationFn: () => startDKIMKeyChange(mail.domain) })
  const cancel = useMutation({ mutationFn: () => cancelDKIMKeyChange(mail.domain) })

  async function run(action: () => Promise<unknown>, done: string) {
    try {
      await action()
      toast.success(done)
    } catch (error) {
      if (isSavedButNotApplied(error)) toast.warning(errorMessage(error))
      else toast.error(errorMessage(error))
    }
  }

  async function startChange() {
    const yes = await confirm({
      title: t({ defaultMessage: 'Change the signature key of {domain}?' }, { domain: mail.domain }),
      description:
        t({ defaultMessage: 'A new key is made, and a new record appears in the list above. Enter it at your DNS provider. As soon as it is visible, the new key signs the mail and the current one is replaced; until then nothing changes.' }),
      confirmLabel: t({ defaultMessage: 'Make a new key' }),
      cancelLabel: t({ defaultMessage: 'Cancel' }),
    })
    if (!yes) return
    await run(
      () => start.mutateAsync(),
      t({
        defaultMessage: 'A new key was made. Enter its record at your DNS provider.',
      }),
    )
  }

  async function cancelChange() {
    const yes = await confirm({
      title: t({ defaultMessage: 'Drop the new key?' }),
      description: t({ defaultMessage: 'The current key keeps signing. A record you entered for the new key can be removed again.' }),
      confirmLabel: t({ defaultMessage: 'Drop the new key' }),
      cancelLabel: t({ defaultMessage: 'Keep it' }),
    })
    if (!yes) return
    await run(
      () => cancel.mutateAsync(),
      t({
        defaultMessage: 'The new key was dropped; the current one keeps signing.',
      }),
    )
  }

  return (
    <Section
      title={t({ defaultMessage: 'Signature key' })}
      description={t({ defaultMessage: 'Mail from this domain is signed, so receivers can tell it really comes from here. Changing the key now and then limits the harm if it ever leaks.' })}
      actions={
        change ? (
          <Button data-variant="destructive" pendingAnnouncement={t({ defaultMessage: 'Dropping' })} onClick={cancelChange}>
            {t({ defaultMessage: 'Drop the new key' })}
          </Button>
        ) : (
          <Button pendingAnnouncement={t({ defaultMessage: 'Making a new key' })} onClick={startChange}>
            {t({ defaultMessage: 'Change the key' })}
          </Button>
        )
      }
    >
      {change ? (
        <p className="notice">
          {t(
            {
              defaultMessage:
                'A new key ({selector}, made {date}) waits for its record. Enter the record marked as the new signature key above. Once it is visible, the new key signs the mail; the list is checked every few minutes and each time this page opens.',
            },
            { selector: change.selector, date: formatDate(change.started_at) },
          )}
        </p>
      ) : (
        <p>
          <FormattedMessage
            defaultMessage="The key in use is <code>{selector}</code>."
            values={{ selector: mail.dkim_selector, code: (chunks) => <code>{chunks}</code> }}
          />
        </p>
      )}
    </Section>
  )
}
