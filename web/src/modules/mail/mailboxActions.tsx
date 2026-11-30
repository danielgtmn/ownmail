import { confirm } from '@ui-sdk/react/alert-dialog'
import { toast } from '@ui-sdk/react/toast'
import { useEffect, useState, type ReactNode } from 'react'
import { errorMessage, holdReload, isSavedButNotApplied } from '../../shared/api/index.ts'
import { useMutation, useQuery, useQueryClient, wentThrough } from '../../shared/query/index.ts'
import { BookingDialog } from './BookingDialog.tsx'
import { ConnectDeviceDialog } from './ConnectDeviceDialog.tsx'
import {
  createAppPassword,
  deleteMailbox,
  exportHref,
  getMailboxKinds,
  setMailboxKind,
  setMailboxLimits,
  setMailboxPassword,
  setResourceBooking,
  unblockMailbox,
  updateMailbox,
} from './api.ts'
import { ImportDialog } from './ImportDialog.tsx'
import {
  CreateAppPasswordDialog,
  DisplayNameDialog,
  MailboxLimitsDialog,
  MailboxPasswordDialog,
  MakePersonalDialog,
  NewAppPasswordDialog,
} from './MailboxDialogs.tsx'
import { mailKeys } from './queries.ts'
import type { BookingChange, LimitsChange, MailImport, Mailbox, MailboxChange, MailboxKind } from './types.ts'

// A change that is saved but not yet passed on to the mail server is not a failure for the person.
export async function saved(run: () => Promise<unknown>, success: string) {
  try {
    await run()
    toast.success(success)
  } catch (error) {
    if (!isSavedButNotApplied(error)) throw error
    toast.warning(errorMessage(error))
  }
}

// startDownload saves a file the server sends, like a click on a link.
function startDownload(href: string) {
  const link = document.createElement('a')
  link.href = href
  link.download = ''
  document.body.append(link)
  link.click()
  link.remove()
}

export type MailboxActions = {
  // The mail server offers rooms and equipment.
  offerResource: boolean
  setPassword: (mailbox: Mailbox) => void
  connect: (mailbox: Mailbox, created?: boolean) => void
  displayName: (mailbox: Mailbox) => void
  limits: (mailbox: Mailbox) => void
  addAppPassword: (mailbox: Mailbox) => void
  importMail: (mailbox: Mailbox, ready?: MailImport | null) => void
  // An import's list changed without a change of the data here (an upload ended, the dialog closed).
  refreshImports: (mailbox: Mailbox) => void
  download: (mailbox: Mailbox) => Promise<void>
  unblock: (mailbox: Mailbox) => Promise<void>
  remove: (mailbox: Mailbox) => Promise<boolean>
  makeShared: (mailbox: Mailbox) => Promise<void>
  makePersonal: (mailbox: Mailbox) => void
  makeResource: (mailbox: Mailbox) => Promise<void>
  booking: (mailbox: Mailbox) => void
  // The dialogs the actions open; render them once on the page.
  dialogs: ReactNode
}

// Everything that can be done to a mailbox, shared by the list of a domain and the mailbox's own page.
// active: the domain receives mail here already.
export function useMailboxActions({ active, onDeleted }: { active: boolean; onDeleted?: () => void }): MailboxActions {
  const queryClient = useQueryClient()
  // created: the dialog is the next step after creating the mailbox.
  const [connectFor, setConnectFor] = useState<{ mailbox: Mailbox; created: boolean } | null>(null)
  const [passwordFor, setPasswordFor] = useState<Mailbox | null>(null)
  const [limitsFor, setLimitsFor] = useState<Mailbox | null>(null)
  const [nameFor, setNameFor] = useState<Mailbox | null>(null)
  const [personalFor, setPersonalFor] = useState<Mailbox | null>(null)
  const [bookingFor, setBookingFor] = useState<Mailbox | null>(null)
  const [appFor, setAppFor] = useState<Mailbox | null>(null)
  // The new app password, shown once; dropped when its dialog closes.
  const [newApp, setNewApp] = useState<{ address: string; name: string; password: string } | null>(null)
  // While the new app password is shown, a newer OwnMail doesn't reload the page: it is shown only once.
  const showingApp = newApp !== null
  useEffect(() => (showingApp ? holdReload() : undefined), [showingApp])
  const [importInto, setImportInto] = useState<{ mailbox: Mailbox; ready: MailImport | null } | null>(null)
  const [importOpen, setImportOpen] = useState(false)
  // Rooms and equipment are offered once the mail server knows them.
  const kinds = useQuery({ queryKey: mailKeys.kinds, queryFn: getMailboxKinds })
  const offerResource = kinds.status === 'success' && kinds.data.includes('resource')

  // Making a mailbox personal and setting a password send the password: not kept after the answer.
  const changeKind = useMutation({
    mutationFn: ({ id, kind, password }: { id: string; kind: MailboxKind; password?: string }) =>
      setMailboxKind(id, kind, password),
    gcTime: 0,
  })
  // Making a mailbox shared comes from a confirmation, not a form, so its failure is a toast.
  const makeSharedMailbox = useMutation({
    mutationFn: (id: string) => setMailboxKind(id, 'shared'),
    meta: { errorToast: true },
  })
  const makeResourceMailbox = useMutation({
    mutationFn: (id: string) => setMailboxKind(id, 'resource'),
    meta: { errorToast: true },
  })
  const changeBooking = useMutation({
    mutationFn: ({ id, change }: { id: string; change: BookingChange }) => setResourceBooking(id, change),
  })
  const changeMailbox = useMutation({
    mutationFn: ({ id, change }: { id: string; change: MailboxChange }) => updateMailbox(id, change),
  })
  // The answer holds the new password: not kept once the dialog has it.
  const saveAppPassword = useMutation({
    mutationFn: ({ id, name }: { id: string; name: string }) => createAppPassword(id, name),
    gcTime: 0,
  })
  const changePassword = useMutation({
    mutationFn: ({ id, password }: { id: string; password: string }) => setMailboxPassword(id, password),
    gcTime: 0,
  })
  const changeLimits = useMutation({
    mutationFn: ({ id, change }: { id: string; change: LimitsChange }) => setMailboxLimits(id, change),
  })
  const allowSending = useMutation({ mutationFn: unblockMailbox, meta: { errorToast: true } })
  // Leaves a page about the mailbox before the refresh after the change would load it again and find nothing.
  const removeMailbox = useMutation({ mutationFn: deleteMailbox, meta: { errorToast: true }, onSuccess: () => onDeleted?.() })

  function refreshImports(mailbox: Mailbox) {
    void queryClient.invalidateQueries({ queryKey: mailKeys.imports(mailbox) })
  }

  async function download(mailbox: Mailbox) {
    const yes = await confirm({
      title: `Download all mail of ${mailbox.address}?`,
      description:
        'You get one .zip file with every folder of the mailbox. It can be imported here again or opened with mail programs that read .mbox files. The download is noted in the activity log.',
      confirmLabel: 'Download all mail',
      cancelLabel: 'Cancel',
    })
    if (yes) startDownload(exportHref(mailbox.domain, mailbox.local_part))
  }

  async function makeShared(mailbox: Mailbox) {
    const yes = await confirm({
      title: `Make ${mailbox.address} a shared mailbox?`,
      description:
        mailbox.kind === 'resource'
          ? 'Its calendar no longer answers invitations by itself, and its booking rules are removed. The people with access keep it, and the bookings stay in its calendar.'
          : 'Nobody can sign in to it directly any more: its password and app passwords are removed, and every mail program and phone signed in to it is signed out at once. The mail stays. Afterwards, choose the people of the organisation who may use it with their own sign-in.',
      confirmLabel: 'Make shared',
      cancelLabel: 'Cancel',
    })
    if (!yes) return
    if (await wentThrough(makeSharedMailbox.mutateAsync(mailbox.id))) toast.success(`${mailbox.address} is now a shared mailbox.`)
  }

  async function makeResource(mailbox: Mailbox) {
    const yes = await confirm({
      title: `Make ${mailbox.address} a room or equipment?`,
      description:
        mailbox.kind === 'personal'
          ? 'Nobody can sign in to it directly any more: its password and app passwords are removed, and every mail program and phone signed in to it is signed out at once. Its calendar then answers invitations from the organisation by itself. Afterwards, set its booking rules and who looks after its bookings.'
          : 'Its calendar then answers invitations from the organisation by itself. The people with access keep it; those with write access look after the bookings.',
      confirmLabel: 'Make a room or equipment',
      cancelLabel: 'Cancel',
    })
    if (!yes) return
    if (await wentThrough(makeResourceMailbox.mutateAsync(mailbox.id)))
      toast.success(`${mailbox.address} is now a room or equipment. Set its booking rules to choose who may book it.`)
  }

  async function saveBooking(change: BookingChange) {
    if (!bookingFor) return
    const mailbox = bookingFor
    await saved(
      () => changeBooking.mutateAsync({ id: mailbox.id, change }),
      `The booking rules of ${mailbox.address} were saved.`,
    )
    setBookingFor(null)
  }

  async function makePersonal(password: string) {
    if (!personalFor) return
    const mailbox = personalFor
    await saved(
      () => changeKind.mutateAsync({ id: mailbox.id, kind: 'personal', password }),
      `${mailbox.address} is now a personal mailbox.`,
    )
    setPersonalFor(null)
  }

  async function setDisplayName(name: string) {
    if (!nameFor) return
    if (name !== nameFor.display_name) {
      await saved(
        () => changeMailbox.mutateAsync({ id: nameFor.id, change: { display_name: name } }),
        name ? `${nameFor.address} now sends as “${name}”.` : `${nameFor.address} no longer shows a display name.`,
      )
    }
    setNameFor(null)
  }

  async function createApp(name: string) {
    if (!appFor) return
    const mailbox = appFor
    // Errors stay in the form. The server always answers a saved app password with its password.
    const created = await saveAppPassword.mutateAsync({ id: mailbox.id, name })
    setAppFor(null)
    setNewApp({ address: mailbox.address, name: created.name, password: created.password })
  }

  async function savePassword(password: string) {
    if (!passwordFor) return
    await saved(
      () => changePassword.mutateAsync({ id: passwordFor.id, password }),
      `The password of ${passwordFor.address} was changed.`,
    )
    setPasswordFor(null)
  }

  async function saveLimits(change: LimitsChange) {
    if (!limitsFor) return
    if (Object.keys(change).length > 0) {
      await saved(
        () => changeLimits.mutateAsync({ id: limitsFor.id, change }),
        `The limits of ${limitsFor.address} were changed.`,
      )
    }
    setLimitsFor(null)
  }

  async function unblock(mailbox: Mailbox) {
    if (await wentThrough(allowSending.mutateAsync(mailbox.id))) toast.success(`${mailbox.address} can send again.`)
  }

  async function remove(mailbox: Mailbox): Promise<boolean> {
    const yes = await confirm({
      title: `Delete ${mailbox.address}?`,
      description: "All mail stored in this mailbox is deleted, and mail to the address is turned away. This can't be undone.",
      confirmLabel: 'Delete mailbox',
      cancelLabel: 'Cancel',
    })
    if (!yes) return false
    if (await wentThrough(removeMailbox.mutateAsync(mailbox.id))) {
      toast.success(`${mailbox.address} was deleted.`)
      return true
    }
    return false
  }

  const dialogs = (
    <>
      <BookingDialog mailbox={bookingFor} onClose={() => setBookingFor(null)} onSubmit={saveBooking} />
      <ConnectDeviceDialog
        mailbox={connectFor?.mailbox ?? null}
        created={connectFor?.created}
        active={active}
        onClose={() => setConnectFor(null)}
      />
      <MakePersonalDialog mailbox={personalFor} onClose={() => setPersonalFor(null)} onSubmit={makePersonal} />
      <MailboxPasswordDialog mailbox={passwordFor} onClose={() => setPasswordFor(null)} onSubmit={savePassword} />
      <MailboxLimitsDialog mailbox={limitsFor} isAdmin onClose={() => setLimitsFor(null)} onSubmit={saveLimits} />
      <DisplayNameDialog mailbox={nameFor} onClose={() => setNameFor(null)} onSubmit={setDisplayName} />
      <CreateAppPasswordDialog mailbox={appFor} onClose={() => setAppFor(null)} onSubmit={createApp} />
      <NewAppPasswordDialog created={newApp} onClose={() => setNewApp(null)} />
      <ImportDialog
        key={importInto ? `${importInto.mailbox.id}:${importInto.ready?.id ?? 'new'}` : 'none'}
        target={importInto?.mailbox ?? null}
        ready={importInto?.ready ?? null}
        open={importOpen}
        onOpenChange={(open) => {
          setImportOpen(open)
          if (!open && importInto) refreshImports(importInto.mailbox)
        }}
      />
    </>
  )

  return {
    offerResource,
    setPassword: (mailbox) => setPasswordFor(mailbox),
    connect: (mailbox, created = false) => setConnectFor({ mailbox, created }),
    displayName: setNameFor,
    limits: setLimitsFor,
    addAppPassword: (mailbox) => setAppFor(mailbox),
    importMail: (mailbox, ready = null) => {
      setImportInto({ mailbox, ready })
      setImportOpen(true)
    },
    refreshImports,
    download,
    unblock,
    remove,
    makeShared,
    makePersonal: setPersonalFor,
    makeResource,
    booking: setBookingFor,
    dialogs,
  }
}
