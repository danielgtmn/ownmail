import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vitest'
import { RecoveryKeyView } from '../../shared/backups/index.ts'
import { withQuery } from '../../shared/query/testing.tsx'
import type { BackupRun } from './api.ts'
import { PartsChoice, RestoreHint } from './PartsChoice.tsx'
import { targetFixture } from './testing.ts'
import { RunRow, TargetCard } from './TargetCard.tsx'
import { newPlaceHref } from './links.ts'
import { modeFromQuery, newPageText, newTarget, removeText } from './rules.ts'
import { TargetForm, TestOutcome } from './TargetForm.tsx'

const noop = () => Promise.resolve()

const run: BackupRun = {
  id: 'run1',
  trigger: 'schedule',
  status: 'succeeded',
  started_at: '2026-11-28T03:00:00Z',
  finished_at: '2026-11-28T03:01:30Z',
  snapshot_id: 's1',
  files: 1200,
  bytes: 45_000_000,
  new_bytes: 2_000_000,
  uploaded: 3,
  pruned: 2,
  error: '',
}

function card(overrides: Parameters<typeof targetFixture>[0]) {
  return renderToStaticMarkup(
    withQuery(
      <TargetCard
        target={targetFixture(overrides)}
        onRun={noop}
        onTest={noop}
        onRemove={noop}
      />,
    ),
  )
}

describe('a run', () => {
  it('shows size, duration and what was cleaned up', () => {
    const html = renderToStaticMarkup(<RunRow run={run} />)
    expect(html).toContain('Backed up')
    expect(html).toContain('45 MB')
    expect(html).toContain('2.0 MB new')
    expect(html).toContain('Took 2 minutes')
    expect(html).toContain('2 old backups removed')
  })

  it('explains a failure in plain words', () => {
    const html = renderToStaticMarkup(
      <RunRow run={{ ...run, status: 'failed', error: 'the address of the target cannot be reached; check the host name or address and the port' }} />,
    )
    expect(html).toContain('Failed')
    expect(html).toContain('Nothing answered at this address')
    expect(html).not.toContain('host name or address and the port')
    expect(html).not.toContain('45 MB')
  })

  it('says when old backups could not be removed', () => {
    const html = renderToStaticMarkup(
      <RunRow run={{ ...run, error: 'the backup worked, but old backups could not be removed: there is no space left on the target' }} />,
    )
    expect(html).toContain('removing old backups did not')
    expect(html).toContain('The storage is full.')
  })

  it('shows the size of each part, the settings and their key as one, and mailboxes left out', () => {
    const html = renderToStaticMarkup(
      <RunRow
        run={{
          ...run,
          parts: [
            { name: 'ownmail.db', files: 1, bytes: 400_000, new_bytes: 0 },
            { name: 'secret.key', files: 1, bytes: 100_000, new_bytes: 0 },
            { name: 'mail', files: 1198, bytes: 44_500_000, new_bytes: 2_000_000 },
          ],
          excluded_mailboxes: 2,
        }}
      />,
    )
    expect(html).toContain('<dt>Server settings and accounts</dt><dd>2 files, 500 KB, nothing new</dd>')
    expect(html).toContain('<dt>Mail</dt><dd>1,198 files, 45 MB, 2.0 MB new</dd>')
    expect(html).toContain('2 mailboxes not backed up')
  })

  it('names the files a backup left out', () => {
    const html = renderToStaticMarkup(
      <RunRow run={{ ...run, skipped: 7, skipped_first: [{ path: 'mail/messages/x/sock', reason: 'special file' }] }} />,
    )
    expect(html).toContain('7 files were left out: they couldn&#x27;t be read or aren&#x27;t ordinary files')
    expect(html).toContain('mail/messages/x/sock')
    expect(html).toContain('and 6 more')
  })
})

describe('a target', () => {
  it('can be backed up now unless one runs', () => {
    expect(card({})).toMatch(/<button[^>]*>Back up now/)
    const running = card({ running: { trigger: 'manual', started_at: run.started_at } })
    expect(running).toMatch(/<button[^>]*disabled[^>]*>Back up now/)
    expect(running).toContain('Backing up…')
  })

  it('shows the last failure', () => {
    const html = card({ last_run: { ...run, status: 'failed', error: 'the target refused the sign-in; check the user name, password or key' } })
    expect(html).toContain('The last backup failed')
    expect(html).toContain('refused the sign-in')
  })

  it('warns when no recent backup worked', () => {
    const html = card({ overdue: true, last_success: run })
    expect(html).toContain('Overdue')
    expect(html).toContain('No backup has worked for more than 3 days.')
  })

  it('does not repeat a failed connection test that says the same', () => {
    const unreachable = 'the address of the target cannot be reached; check the host name or address and the port'
    const failed = { ...run, status: 'failed' as const, error: unreachable }
    const same = card({ last_run: failed, checked_at: run.finished_at, check_error: unreachable })
    expect(same).not.toContain('The last connection test failed')
    const other = card({ checked_at: run.finished_at, check_error: 'the target refused the sign-in; check the user name, password or key' })
    expect(other).toContain('The last connection test failed')
  })

  it('shows a folder on this server', () => {
    const html = card({ type: 'local', settings: { type: 'local', dir: '/mnt/backup' }, credentials_set: [] })
    expect(html).toContain('Folder on this server: /mnt/backup')
  })
})

describe('what is backed up', () => {
  it('shows the server settings and accounts as always included, with why', () => {
    const html = renderToStaticMarkup(<PartsChoice value={['server', 'mail']} onChange={() => {}} />)
    expect(html).toContain('Server settings and accounts')
    expect(html).toContain('Always included')
    expect(html).toContain('can be issued again')
    expect(html).toContain('href="#/domains"')
    expect(html).not.toMatch(/sites/i)
  })

  it('says on the card what is backed up and when', () => {
    expect(card({ parts: ['server', 'mail'] })).toContain('Server settings and accounts, and mail')
    const html = card({})
    expect(html).toContain('Everything')
    expect(html).toContain('Every day at 03:00')
    expect(html).toContain('Keeps one a day for 7 days')
    expect(html).toMatch(/<a href="#\/backups\/t1\?section=schedule"[^>]*>Schedule and keeping/)
  })

  it('links the guide to restoring a whole server', () => {
    const html = renderToStaticMarkup(<RestoreHint />)
    expect(html).toContain('href="https://github.com/ownlabs-dev/ownmail/blob/main/docs/Backups.md"')
    expect(html).toContain('the guide to restoring a server')
  })
})

describe('a backup under way', () => {
  const running = {
    trigger: 'manual' as const,
    started_at: '2026-11-28T03:00:00Z',
    progress: {
      part: 'mail',
      done: ['server'],
      files: 1500,
      bytes: 30_000_000,
      new_bytes: 2_500_000,
      uploaded: 4,
      updated_at: '2026-11-28T03:01:00Z',
    },
    expected_files: 3000,
  }

  it('shows its steps, counts and how far it is', () => {
    const html = card({ running })
    expect(html).toContain('Backing up mail…')
    expect(html).toMatch(/data-state="done"[^>]*>.*?Server settings and accounts/)
    expect(html).toMatch(/data-state="running"[^>]*aria-current="step"[^>]*>.*?Mail/)
    expect(html).toMatch(/data-state="waiting"[^>]*>.*?Certificates/)
    expect(html).toContain('1,500 files so far in this backup, 2.5 MB of it new')
    expect(html).toContain('3,000 files of the last backup')
    expect(html).toContain('aria-valuenow="50"')
  })

  it('announces only the heading, not the numbers of every look', () => {
    const html = card({ running })
    expect(html.match(/role="status"|aria-live/g)).toEqual(['role="status"'])
    expect(html).toContain('<strong role="status">Backing up mail…</strong>')
  })

  it('says how old the numbers are when the backup has been quiet', () => {
    vi.useFakeTimers({ now: Date.parse(running.progress.updated_at) + 4 * 60_000 })
    try {
      expect(card({ running })).toContain('Last news from the backup 4 minutes ago.')
      vi.setSystemTime(Date.parse(running.progress.updated_at) + 10_000)
      expect(card({ running })).not.toContain('Last news')
    } finally {
      vi.useRealTimers()
    }
  })

  it('gets ready before the first report, without an estimate', () => {
    const html = card({ running: { ...running, progress: null, expected_files: null } })
    expect(html).toContain('Backing up…')
    expect(html).toContain('Getting ready…')
    expect(html).not.toContain('of the last backup')
  })
})

describe('backups from another server', () => {
  const other = { restore_only: true, name: 'Old server', parts: [], schedule: { times: [], alert_after_days: 0 } }

  it('are only read: no backing up, schedule or choice of parts', () => {
    const html = card(other)
    expect(html).toContain('Backups from another server')
    expect(html).not.toContain('Back up now')
    expect(html).not.toContain('Schedule and keeping')
    expect(html).not.toContain('Choose what is backed up')
    expect(html).not.toContain('Last good backup')
    expect(html).toContain('never adds, changes or removes any')
    expect(html).toContain('Backups stored there')
  })

  it('say that mailboxes are restored from their pages', () => {
    const html = card(other)
    expect(html).toContain('href="#/domains"')
    expect(html).toContain('Restore from backup')
    expect(html).toContain('Test connection')
    expect(html).toContain('Remove')
  })

  it('are never shown as failed or overdue', () => {
    const html = card({ ...other, overdue: true, last_run: { ...run, status: 'failed', error: 'x' } })
    expect(html).not.toContain('Overdue')
    expect(html).not.toContain('The last backup failed')
  })

  it('are added with the recovery key of that server, without parts', () => {
    const settings = { type: 'local' as const, dir: '/mnt/old' }
    expect(
      newTarget({ name: 'Old server', settings, settingsChanged: true, parts: null, restore: { recoveryKey: ' abcde-fghij ' } }),
    ).toEqual({ name: 'Old server', settings, restore_only: true, recovery_key: 'ABCDEFGHIJ' })
    expect(
      newTarget({ name: 'Offsite', settings, settingsChanged: true, parts: ['server', 'mail'], restore: null }),
    ).toEqual({ name: 'Offsite', settings, parts: ['server', 'mail'] })
  })

  it('are removed with words that fit', () => {
    expect(removeText(targetFixture({ restore_only: true })).description).toContain('can no longer be restored')
    expect(removeText(targetFixture()).description).toContain('No more backups go there')
  })

  it('have their own title on the page that adds them', () => {
    expect(newPageText('restore', true).title).toBe('Add backups from another server')
    expect(newPageText('restore', true).description).not.toContain('recovery key: keep it ready')
    expect(newPageText('backup', true).description).toContain('recovery key: keep it ready')
    expect(newPageText('backup', true).title).toBe('Set up backups')
    expect(newPageText('backup', false).title).toBe('Add a place for backups')
  })
})

describe('the pages of places', () => {
  it('have addresses: adding one says what it is for', () => {
    expect(newPlaceHref('backup')).toBe('#/backups/new?for=backup')
    expect(newPlaceHref('restore')).toBe('#/backups/new?for=restore')
    expect(modeFromQuery(new URLSearchParams('for=restore'))).toBe('restore')
    expect(modeFromQuery(new URLSearchParams('for=backup'))).toBe('backup')
    expect(modeFromQuery(new URLSearchParams(''))).toBe('backup')
    expect(modeFromQuery(new URLSearchParams('for=<x>'))).toBe('backup')
  })

  it('are opened by links from the list', () => {
    const html = card({})
    expect(html).toContain('href="#/backups/t1"')
    expect(html).toContain('href="#/backups/t1?section=parts"')
    expect(html).toContain('href="#/backups/t1?section=schedule"')
    expect(card({ restore_only: true, parts: [] })).toContain('href="#/backups/t1"')
  })

  it('add a place in sections, with Cancel back to the list', () => {
    const html = renderToStaticMarkup(
      withQuery(<TargetForm target={null} mode="backup" onSubmit={noop} cancelHref="#/backups" />),
    )
    const headings = [...html.matchAll(/<h2[^>]*>([^<]*)<\/h2>/g)].map((match) => match[1])
    expect(headings).toEqual(['What it&#x27;s for', 'Where the backups go', 'Connection', 'What is backed up'])
    expect(html).toContain('href="#/backups"')
    expect(html).toContain('Set up backups')
    expect(html).not.toContain('Recovery key of that server')
  })

  it('ask for the other server\'s recovery key when restoring', () => {
    const html = renderToStaticMarkup(withQuery(<TargetForm target={null} mode="restore" onSubmit={noop} cancelHref="#/backups" />))
    expect(html).toContain('Where the backups are')
    expect(html).toContain('Recovery key of that server')
    expect(html).not.toContain('What is backed up')
    expect(html).toContain('Add place')
  })

  it('change a place in the connection section only, without Cancel', () => {
    const html = renderToStaticMarkup(withQuery(<TargetForm target={targetFixture()} mode="backup" onSubmit={noop} />))
    const headings = [...html.matchAll(/<h2[^>]*>([^<]*)<\/h2>/g)].map((match) => match[1])
    expect(headings).toEqual(['Connection'])
    expect(html).not.toContain('Cancel')
    expect(html).not.toContain('What this place is for')
    expect(html).toContain('Leave empty to keep the saved password. Enter it again when you change the server')
  })
})

describe('the connection test', () => {
  const html = (result: Parameters<typeof TestOutcome>[0]['result'], mode: 'backup' | 'restore', withSwitch = true) =>
    renderToStaticMarkup(<TestOutcome result={result} mode={mode} onSwitch={withSwitch ? () => {} : undefined} />)

  it('offers restoring from a place that holds backups of another server', () => {
    const found = html({ ok: true, state: 'other' }, 'backup')
    expect(found).toContain('already in use')
    expect(found).toContain('Use it for restoring instead')
    expect(html({ ok: true, state: 'other' }, 'backup', false)).not.toContain('Use it for restoring instead')
  })

  it('is fine for restoring when backups of another server are there', () => {
    const found = html({ ok: true, state: 'other' }, 'restore')
    expect(found).toContain('Connected')
    expect(found).not.toContain('Use it for')
    expect(html({ ok: true, state: 'empty' }, 'restore')).toContain('no backups there')
    expect(html({ ok: true, state: 'ours' }, 'restore')).toContain('Use it for backing up instead')
  })

  it('explains a failure in plain words', () => {
    expect(html({ ok: false, error: 'the target refused the sign-in; check the user name, password or key' }, 'restore')).toContain(
      'The storage refused the sign-in',
    )
  })
})

describe('the recovery key', () => {
  it('is shown in groups', () => {
    const html = renderToStaticMarkup(<RecoveryKeyView recoveryKey="ABCDE-FGHIJ-KLMNO" />)
    expect(html.match(/<li>/g)).toHaveLength(3)
    expect(html).toContain('<li>FGHIJ</li>')
  })
})
