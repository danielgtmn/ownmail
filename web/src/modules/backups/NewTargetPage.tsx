import { toast } from '@ui-sdk/react/toast'
import { AREA } from '../../shared/areas/index.ts'
import { showRecoveryKey } from '../../shared/backups/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import { useMutation } from '../../shared/query/index.ts'
import { replaceHash, useSearchParams } from '../../shared/routing/index.ts'
import { ArrowLeftIcon, LoadingState, PageHeader } from '../../shared/ui/index.ts'
import { addTarget } from './api.ts'
import { BACKUPS_HREF, newPlaceHref, placeHref } from './links.ts'
import { useBackups } from './queries.ts'
import { modeFromQuery, newPageText, newTarget, type Mode, type SaveRequest } from './rules.ts'
import { TargetForm } from './TargetForm.tsx'
import { t } from '../../shared/i18n/index.ts'

export function BackToBackups() {
  return (
    <a className="inline-link" href={BACKUPS_HREF}>
      <ArrowLeftIcon />
      {AREA.backups}
    </a>
  )
}

// #/backups/new?for=backup|restore: adds a place to back up to, or one with backups of another server.
export function NewTargetPage() {
  const query = useSearchParams()
  const mode = modeFromQuery(query)
  const backups = useBackups()
  // The recovery key of a new place is shown above the pages as soon as the answer is there, before
  // the refresh after the change loads a state that asks for it again. The settings carry passwords
  // and keys: nothing of them is kept once the change is done.
  const createTarget = useMutation({
    mutationFn: addTarget,
    gcTime: 0,
    onSuccess: (added) => {
      if (added.recovery_key) showRecoveryKey(added.recovery_key)
    },
  })
  const first = !backups.data?.recovery_key_set
  const text = newPageText(mode, first)
  usePageTitle(text.title)

  // The choice is kept in the address, without a history entry for each click.
  function switchMode(next: Mode) {
    replaceHash(newPlaceHref(next))
  }

  async function save(request: SaveRequest) {
    // When the answer got lost, the place may be set up anyway: the state loaded after the change
    // brings its recovery key back.
    const added = await createTarget.mutateAsync(newTarget(request))
    // The new place's page, in place of this one: going back leads to the list, not to a form that
    // would set it up again. A recovery key stays on top until it is confirmed.
    replaceHash(placeHref(added.target))
    if (request.restore) {
      toast.success(t({ defaultMessage: '{name} was added. Mailboxes can now be restored from its backups on their pages.' }, { name: request.name }))
    } else if (!added.recovery_key) {
      toast.success(t({ defaultMessage: '{name} is set up. The first backup runs at the next scheduled time.' }, { name: request.name }))
    }
  }

  return (
    <>
      <PageHeader back={<BackToBackups />} title={text.title} description={text.description} />
      {backups.status === 'pending' ? <LoadingState label={t({ defaultMessage: 'Loading backups…' })} /> : null}
      {/* Without the state, the form still works: only the hint about the recovery key may be missing. */}
      {backups.status !== 'pending' ? (
        <TargetForm target={null} mode={mode} onModeChange={switchMode} onSubmit={save} cancelHref={BACKUPS_HREF} />
      ) : null}
    </>
  )
}
