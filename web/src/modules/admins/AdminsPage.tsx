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
import { AddAdminDialog } from './AddAdminDialog.tsx'
import { adminsKey, createAdmin, deleteAdmin, listAdmins } from './api.ts'
import { TWO_FACTOR_HREF } from './twoFactor.ts'
import { TwoFactorPage } from './TwoFactorPage.tsx'

export function AdminsPage({ segments }: ModuleProps) {
  if (segments[0] === 'two-factor') return <TwoFactorPage />
  return <AdminsList />
}

function AdminsList() {
  const { admin: me } = useSession()
  const admins = useQuery({ queryKey: adminsKey, queryFn: listAdmins })
  const [adding, setAdding] = useState(false)
  const addAdmin = useMutation({ mutationFn: (input: { email: string; password: string }) => createAdmin(input.email, input.password), gcTime: 0 })
  const removeAdmin = useMutation({ mutationFn: deleteAdmin, meta: { errorToast: true } })
  usePageTitle(AREA.admins)

  async function add(email: string, password: string) {
    await addAdmin.mutateAsync({ email, password })
    setAdding(false)
    toast.success(`${email} can sign in now.`)
  }

  async function remove(admin: Admin) {
    const yes = await confirm({
      title: `Remove ${admin.email}?`,
      description: `${admin.email} can no longer sign in here and is signed out everywhere. Mailboxes are not affected.`,
      confirmLabel: 'Remove administrator',
      cancelLabel: 'Cancel',
    })
    if (!yes) return
    if (await wentThrough(removeAdmin.mutateAsync(admin.id))) toast.success(`${admin.email} was removed.`)
  }

  return (
    <>
      <PageHeader
        title={AREA.admins}
        description="Everyone who can sign in here. Each of them manages the whole mail server."
        actions={
          <Button data-variant="solid" onClick={() => setAdding(true)}>
            {ADD.admin}
          </Button>
        }
      />
      {admins.status === 'pending' ? <LoadingState label="Loading administrators…" /> : null}
      {admins.status === 'error' ? (
        <ErrorState title="Couldn't load the administrators" message={errorMessage(admins.error)} onRetry={() => admins.refetch()} />
      ) : null}
      {admins.status === 'success' ? (
        <Section title="Who can sign in">
          <ul className="record-list" aria-label={AREA.admins}>
            {admins.data.map((admin) => {
              const self = admin.id === me.id
              return (
                <li className="record-row" key={admin.id}>
                  <div className="record-main">
                    <h3 className="record-title record-email">
                      {admin.email} {self ? <StatusBadge tone="neutral">You</StatusBadge> : null}
                    </h3>
                    <ul className="record-facts">
                      <li>
                        Since <time dateTime={isoTimestamp(admin.created_at)}>{formatDate(admin.created_at)}</time>
                      </li>
                      <li>{admin.two_factor ? 'Signs in with a code from an app' : 'Signs in with the password alone'}</li>
                    </ul>
                  </div>
                  {self ? (
                    <div className="record-actions">
                      <Button render={<a href={TWO_FACTOR_HREF} />}>Two-factor sign-in</Button>
                    </div>
                  ) : (
                    <div className="record-actions">
                      <Button data-variant="destructive" pendingAnnouncement="Removing" onClick={() => remove(admin)}>
                        Remove<span className="visually-hidden"> {admin.email}</span>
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
    </>
  )
}
