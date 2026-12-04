import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { toast } from '@ui-sdk/react/toast'
import { useState } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { formatDate, isoTimestamp } from '../../shared/format/index.ts'
import { ADD, AREA } from '../../shared/areas/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useMutation, useQuery, wentThrough } from '../../shared/query/index.ts'
import { useSession, type Admin } from '../../shared/session/index.ts'
import { ErrorState, LoadingState, PageHeader, Section, StatusBadge } from '../../shared/ui/index.ts'
import type { ModuleProps } from '../types.ts'
import './admins.css'
import { AccessDialog } from './AccessDialog.tsx'
import { AddAdminDialog, type NewAdmin } from './AddAdminDialog.tsx'
import { accessText } from './access.ts'
import { adminsKey, createAdmin, deleteAdmin, listAdmins, setAdminAccess, type AdminAccess } from './api.ts'
import { NOTICES_HREF, TWO_FACTOR_HREF } from './twoFactor.ts'
import { TwoFactorPage } from './TwoFactorPage.tsx'
import { NoticesPage } from './NoticesPage.tsx'
import { FormattedMessage, t } from '../../shared/i18n/index.ts'

export function AdminsPage({ segments }: ModuleProps) {
  if (segments[0] === 'two-factor') return <TwoFactorPage />
  if (segments[0] === 'notices') return <NoticesPage />
  return <AdminsList />
}

function AdminsList() {
  const { admin: me } = useSession()
  const admins = useQuery({ queryKey: adminsKey, queryFn: listAdmins })
  const [adding, setAdding] = useState(false)
  const [changing, setChanging] = useState<Admin | null>(null)
  const addAdmin = useMutation({ mutationFn: (input: NewAdmin) => createAdmin(input.email, input.password, input.access), gcTime: 0 })
  const changeAccess = useMutation({ mutationFn: (input: { id: string; access: AdminAccess }) => setAdminAccess(input.id, input.access) })
  const removeAdmin = useMutation({ mutationFn: deleteAdmin, meta: { errorToast: true } })
  usePageTitle(AREA.admins)

  async function add(input: NewAdmin) {
    await addAdmin.mutateAsync(input)
    setAdding(false)
    toast.success(t({ defaultMessage: '{email} can sign in now.' }, { email: input.email }))
  }

  async function change(admin: Admin, access: AdminAccess) {
    const next = await changeAccess.mutateAsync({ id: admin.id, access })
    setChanging(null)
    toast.success(`${admin.email}: ${accessText(next).toLowerCase()}.`)
  }

  async function remove(admin: Admin) {
    const yes = await confirm({
      title: t({ defaultMessage: 'Remove {email}?' }, { email: admin.email }),
      description: t({ defaultMessage: '{email} can no longer sign in here and is signed out everywhere. Mailboxes are not affected.' }, { email: admin.email }),
      confirmLabel: t({ defaultMessage: 'Remove administrator' }),
      cancelLabel: t({ defaultMessage: 'Cancel' }),
    })
    if (!yes) return
    if (await wentThrough(removeAdmin.mutateAsync(admin.id))) toast.success(t({ defaultMessage: '{email} was removed.' }, { email: admin.email }))
  }

  return (
    <>
      <PageHeader
        title={AREA.admins}
        description={t({ defaultMessage: 'Everyone who can sign in here: for the whole mail server, or for some domains only.' })}
        actions={
          <Button data-variant="solid" onClick={() => setAdding(true)}>
            {ADD.admin}
          </Button>
        }
      />
      {admins.status === 'pending' ? <LoadingState label={t({ defaultMessage: 'Loading administrators…' })} /> : null}
      {admins.status === 'error' ? (
        <ErrorState title={t({ defaultMessage: "Couldn't load the administrators" })} message={errorMessage(admins.error)} onRetry={() => admins.refetch()} />
      ) : null}
      {admins.status === 'success' ? (
        <Section title={t({ defaultMessage: 'Who can sign in' })}>
          <ul className="record-list" aria-label={AREA.admins}>
            {admins.data.map((admin) => {
              const self = admin.id === me.id
              return (
                <li className="record-row" key={admin.id}>
                  <div className="record-main">
                    <h3 className="record-title record-email">
                      {admin.email} {self ? <StatusBadge tone="neutral">{t({ defaultMessage: 'You' })}</StatusBadge> : null}
                    </h3>
                    <ul className="record-facts">
                      <li>{accessText(admin)}</li>
                      <li>
                        <FormattedMessage
                          defaultMessage="Since <time>{when}</time>"
                          values={{ when: formatDate(admin.created_at), time: (c) => <time dateTime={isoTimestamp(admin.created_at)}>{c}</time> }}
                        />
                      </li>
                      <li>{admin.two_factor ? t({ defaultMessage: 'Signs in with a code from an app' }) : t({ defaultMessage: 'Signs in with the password alone' })}</li>
                      <li>{admin.notices ? t({ defaultMessage: 'Gets mails about problems' }) : t({ defaultMessage: 'No mails about problems' })}</li>
                    </ul>
                  </div>
                  {self ? (
                    <div className="record-actions">
                      <Button render={<a href={TWO_FACTOR_HREF} />}>{t({ defaultMessage: 'Two-factor sign-in' })}</Button>
                      <Button render={<a href={NOTICES_HREF} />}>{t({ defaultMessage: 'Mails about problems' })}</Button>
                    </div>
                  ) : (
                    <div className="record-actions">
                      <Button onClick={() => setChanging(admin)}>
                        {t({ defaultMessage: 'Change domains' })}<span className="visually-hidden"> {t({ defaultMessage: 'of {address}', description: 'Hidden words after a button label, for screen readers' }, { address: admin.email })}</span>
                      </Button>
                      <Button data-variant="destructive" pendingAnnouncement={t({ defaultMessage: 'Removing' })} onClick={() => remove(admin)}>
                        {t({ defaultMessage: 'Remove' })}<span className="visually-hidden"> {admin.email}</span>
                      </Button>
                    </div>
                  )}
                </li>
              )
            })}
          </ul>
        </Section>
      ) : null}
      <AddAdminDialog open={adding} onOpenChange={setAdding} onSubmit={add} />
      <AccessDialog admin={changing} onOpenChange={(open) => (open ? null : setChanging(null))} onSubmit={change} />
    </>
  )
}
