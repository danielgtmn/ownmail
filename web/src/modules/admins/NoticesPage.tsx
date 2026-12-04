import { Field, FieldDescription, FieldLabel } from '@ui-sdk/react/field'
import { Switch, SwitchThumb } from '@ui-sdk/react/switch'
import { toast } from '@ui-sdk/react/toast'
import { AREA } from '../../shared/areas/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useMutation } from '../../shared/query/index.ts'
import { updateOwnAdmin, useSession } from '../../shared/session/index.ts'
import { ArrowLeftIcon, PageHeader, Section } from '../../shared/ui/index.ts'
import { setNotices } from './api.ts'
import { ADMINS_HREF } from './twoFactor.ts'
import { t } from '../../shared/i18n/index.ts'

const title = () => t({ defaultMessage: 'Mails about problems' })

// #/admins/notices: the signed-in admin turns the mails about problems on the server on or off.
export function NoticesPage() {
  const { admin } = useSession()
  const save = useMutation({ mutationFn: setNotices, meta: { errorToast: true } })
  usePageTitle(title())

  async function change(on: boolean) {
    let next
    try {
      next = await save.mutateAsync(on)
    } catch {
      return // the error is shown as a toast
    }
    updateOwnAdmin({ notices: next.notices })
    toast.success(next.notices ? t({ defaultMessage: 'You get mails about problems again.' }) : t({ defaultMessage: 'You get no more mails about problems.' }))
  }

  return (
    <>
      <PageHeader
        back={
          admin.all_domains ? (
            <a className="inline-link" href={ADMINS_HREF}>
              <ArrowLeftIcon />
              {AREA.admins}
            </a>
          ) : undefined
        }
        title={title()}
        description={t({ defaultMessage: 'When something needs an administrator, OwnMail sends a mail to your address instead of waiting until someone signs in here.' })}
      />
      <Section title={t({ defaultMessage: 'Your mails' })}>
        <Field className="notices-switch">
          <Switch checked={admin.notices} disabled={save.isPending} onCheckedChange={(next) => void change(next === true)}>
            <SwitchThumb />
          </Switch>
          <div className="choice-text">
            <FieldLabel>{t({ defaultMessage: 'Send me a mail when something needs attention' })}</FieldLabel>
            <FieldDescription>
              {admin.all_domains
                ? t({ defaultMessage: 'For example when the certificate is about to expire, the disk is nearly full, a backup failed, a mailbox was stopped from sending or the DNS records of a domain are wrong.' })
                : t({ defaultMessage: 'For example when a mailbox of your domains was stopped from sending or their DNS records are wrong.' })}{' '}
              {t({ defaultMessage: 'While a problem lasts, the mail comes again once a week. The mails go to {email}.' }, { email: admin.email })}
            </FieldDescription>
          </div>
        </Field>
      </Section>
    </>
  )
}
