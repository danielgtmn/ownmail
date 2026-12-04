import { describe, expect, it } from 'vitest'
import { recoveryKeyGroups } from '../../shared/backups/index.ts'
import type { BackupProgress, BackupRun } from './api.ts'
import {
  chosenPartsText,
  cleanRecoveryKey,
  draftFromTarget,
  emptyDraft,
  excludedText,
  explainError,
  formatDuration,
  formatSize,
  groupRunParts,
  hasErrors,
  initialParts,
  isBusy,
  normalParts,
  partLabel,
  partsText,
  placeText,
  progressCounts,
  progressShare,
  progressSteps,
  providerLabel,
  pruneProblem,
  recoveryKeyProblem,
  retentionProblem,
  retentionText,
  runPartText,
  scheduleProblem,
  scheduleSavedText,
  scheduleText,
  settingsFromDraft,
  staleText,
  targetChange,
  targetState,
  validateDraft,
} from './rules.ts'
import { HOST_KEY, targetFixture } from './testing.ts'

describe('words', () => {
  it('says how long backups are kept', () => {
    expect(retentionText({ last: 0, daily: 7, weekly: 4, monthly: 6 })).toBe(
      'Keeps one a day for 7 days, one a week for 4 weeks, and one a month for 6 months.',
    )
    expect(retentionText({ last: 1, daily: 0, weekly: 0, monthly: 0 })).toBe('Keeps the newest backup.')
  })

  it('says when backups run', () => {
    expect(scheduleText({ times: ['15:30', '03:00'], alert_after_days: 3 })).toBe('Every day at 03:00 and 15:30')
  })

  it('formats sizes and durations', () => {
    expect(formatSize(512)).toBe('512 bytes')
    expect(formatSize(1_500_000)).toBe('1.5 MB')
    expect(formatSize(2_340_000_000)).toBe('2.3 GB')
    expect(formatDuration('2026-11-28T03:00:00Z', '2026-11-28T03:00:42Z')).toBe('42 seconds')
    expect(formatDuration('2026-11-28T03:00:00Z', '2026-11-28T04:05:00Z')).toBe('1 hour 5 min')
  })

  it('names what a stored backup holds in plain words, also for backups of another server', () => {
    expect(partsText(['ownmail.db', 'secret.key', 'mail', 'tls'])).toBe('Holds server settings and accounts, mail, and certificates')
    expect(partsText(['ownpanel.db', 'secret.key', 'sites', 'caddy', 'mail-tls', 'mail'])).toBe(
      'Holds settings, sites, certificates, and mail',
    )
  })

  it('names the parts of a run, however the server names them', () => {
    expect(partLabel('ownmail.db')).toBe('Server settings and accounts')
    expect(partLabel('server')).toBe('Server settings and accounts')
    expect(partLabel('tls')).toBe('Certificates')
    expect(partLabel('mail')).toBe('Mail')
    expect(partLabel('something-new')).toBe('something-new')
  })

  it('describes the place without technical names', () => {
    const box = targetFixture()
    expect(providerLabel(box)).toBe('Hetzner Storage Box')
    expect(placeText(box)).toBe('u12345.your-storagebox.de, folder ownmail')
    const s3 = targetFixture({
      type: 's3',
      settings: { type: 's3', endpoint: 'https://fsn1.your-objectstorage.com', region: 'fsn1', bucket: 'b', prefix: 'srv' },
    })
    expect(providerLabel(s3)).toBe('Cloud storage')
    expect(placeText(s3)).toBe('Bucket b/srv at fsn1.your-objectstorage.com')
    const local = targetFixture({ type: 'local', settings: { type: 'local', dir: '/mnt/backup' } })
    expect(providerLabel(local)).toBe('Folder on this server')
    expect(placeText(local)).toBe('/mnt/backup')
  })

  it('groups the recovery key in fives', () => {
    expect(recoveryKeyGroups('abcde-FGHIJ-klm')).toEqual(['ABCDE', 'FGHIJ', 'KLM'])
  })
})

describe('errors in plain words', () => {
  it('turns the server words into what to check', () => {
    expect(explainError('the address of the target cannot be reached; check the host name or address and the port')).toBe(
      'Nothing answered at this address. Check the server name and port, and that the storage is turned on.',
    )
    expect(explainError('the target refused the sign-in; check the user name, password or key')).toMatch(/refused the sign-in/)
    expect(explainError("the server's host key does not match the one given; check the host key")).toMatch(/identify it/)
  })

  it('points a place of another server to restoring', () => {
    expect(explainError('the backups there were made with another recovery key')).toMatch(/backups from another server/)
    expect(explainError('the target holds backups of another server; add it as restore only')).toMatch(/restore mailboxes/)
    expect(explainError('the recovery key does not open the backups there')).toMatch(/doesn't open the backups/)
  })

  it('falls back to the message itself, as a sentence', () => {
    expect(explainError('the backup target could not be used; the server log has the details')).toBe(
      'The backup target could not be used; the server log has the details.',
    )
    expect(explainError('')).toBe('Something went wrong.')
  })

  it('finds why old backups could not be removed', () => {
    expect(pruneProblem('the backup worked, but old backups could not be removed: there is no space left on the target')).toBe(
      'there is no space left on the target',
    )
    expect(pruneProblem('the target did not answer in time')).toBeNull()
  })
})

describe('the setup form', () => {
  it('asks for what a server needs', () => {
    const errors = validateDraft(emptyDraft('storagebox'), null)
    expect(Object.keys(errors).sort()).toEqual(['host', 'hostKeys', 'name', 'password', 'user'])
  })

  it('keeps stored secrets when editing', () => {
    const draft = { ...draftFromTarget(targetFixture()) }
    expect(validateDraft(draft, ['password'])).toEqual({})
    expect(settingsFromDraft(draft)).toEqual({
      type: 'sftp',
      addr: 'u12345.your-storagebox.de:23',
      user: 'u12345',
      host_keys: [HOST_KEY],
      root: 'ownmail',
    })
  })

  it('refuses a fingerprint that is not one', () => {
    const draft = { ...draftFromTarget(targetFixture()), hostKeys: 'hello' }
    expect(validateDraft(draft, ['password']).hostKeys).toMatch(/key type/)
  })

  it('checks the folder on a server quickly, also for long odd input', () => {
    const draft = { ...draftFromTarget(targetFixture()) }
    for (const folder of ['ownmail', 'backups/ownmail/', '/srv/ownmail']) {
      expect(validateDraft({ ...draft, folder }, ['password']).folder).toBeUndefined()
    }
    expect(validateDraft({ ...draft, folder: 'my backups' }, ['password']).folder).toMatch(/without spaces/)
    expect(validateDraft({ ...draft, folder: 'a\\b' }, ['password']).folder).toMatch(/without spaces/)
    const started = performance.now()
    expect(validateDraft({ ...draft, folder: '!/'.repeat(40) + ' x' }, ['password']).folder).toMatch(/without spaces/)
    expect(performance.now() - started).toBeLessThan(200)
  })

  it('builds cloud storage settings', () => {
    const draft = {
      ...emptyDraft('s3'),
      name: 'Cloud',
      endpoint: 'https://fsn1.your-objectstorage.com/',
      region: 'fsn1',
      bucket: 'my-backups',
      prefix: '/srv/',
      accessKeyId: 'AK',
      secretAccessKey: 'SK',
    }
    expect(validateDraft(draft, null)).toEqual({})
    expect(settingsFromDraft(draft)).toEqual({
      type: 's3',
      endpoint: 'https://fsn1.your-objectstorage.com',
      region: 'fsn1',
      bucket: 'my-backups',
      prefix: 'srv',
      path_style: false,
      access_key_id: 'AK',
      secret_access_key: 'SK',
    })
    expect(validateDraft({ ...draft, endpoint: 'http://example.com' }, null).endpoint).toMatch(/https/)
    expect(validateDraft({ ...draft, bucket: 'b' }, null).bucket).toMatch(/3 to 63/)
  })

  it('builds a folder on this server from its whole path', () => {
    const draft = { ...emptyDraft('local'), name: 'Second disk', dir: ' /mnt/backup/ ' }
    expect(validateDraft(draft, null)).toEqual({})
    expect(settingsFromDraft(draft)).toEqual({ type: 'local', dir: '/mnt/backup' })
    expect(validateDraft({ ...draft, dir: '' }, null).dir).toMatch(/Enter the folder/)
    expect(validateDraft({ ...draft, dir: 'backup' }, null).dir).toMatch(/starting with \//)
    expect(validateDraft({ ...draft, dir: '/mnt/../etc' }, null).dir).toMatch(/plain path/)
    const target = targetFixture({ type: 'local', settings: { type: 'local', dir: '/mnt/backup' }, credentials_set: [] })
    expect(draftFromTarget(target)).toMatchObject({ provider: 'local', dir: '/mnt/backup', name: 'Storage Box' })
  })
})

describe('the recovery key of another server', () => {
  // A key of the right shape, made up here: 55 letters and digits.
  const key = Array.from({ length: 11 }, (_, i) => 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.slice(i, i + 5)).join('-')

  it('is accepted in groups, in any case', () => {
    expect(recoveryKeyProblem(key)).toBeNull()
    expect(recoveryKeyProblem(key.toLowerCase().replaceAll('-', ' '))).toBeNull()
    expect(cleanRecoveryKey(` ${key.toLowerCase()} `)).toBe(key.replaceAll('-', ''))
  })

  it('says what is wrong with it', () => {
    expect(recoveryKeyProblem('')).toMatch(/Enter the recovery key/)
    expect(recoveryKeyProblem('ABCDE-FGHIJ')).toMatch(/55 letters and digits.*this has 10/)
    expect(recoveryKeyProblem(key.replace('A', '!'))).toMatch(/only letters and digits/)
  })
})

describe('schedule and retention', () => {
  it('checks times and days', () => {
    expect(scheduleProblem(['03:00'], 3)).toBeNull()
    expect(scheduleProblem([], 3)).toMatch(/at least one time/)
    expect(scheduleProblem([null], 3)).toMatch(/Enter every time/)
    expect(scheduleProblem(['03:00', '03:00'], 3)).toMatch(/only be there once/)
    expect(scheduleProblem(['03:00'], 400)).toMatch(/0 to 365/)
  })

  it('keeps at least one backup', () => {
    expect(retentionProblem({ last: 0, daily: 0, weekly: 0, monthly: 0 })).toMatch(/at least one/)
    expect(retentionProblem({ last: 0, daily: 7, weekly: 0, monthly: 0 })).toBeNull()
  })
})

describe('target state', () => {
  const run = {
    id: 'r',
    trigger: 'manual' as const,
    status: 'failed' as const,
    started_at: '2026-11-28T03:00:00Z',
    finished_at: '2026-11-28T03:00:05Z',
    snapshot_id: '',
    files: 0,
    bytes: 0,
    new_bytes: 0,
    uploaded: 0,
    pruned: 0,
    error: 'x',
  }
  it('shows running before failure, failure before success', () => {
    expect(targetState(targetFixture()).label).toBe('No backup yet')
    expect(isBusy(targetFixture())).toBe(false)
    expect(isBusy(targetFixture({ running: { trigger: 'manual', started_at: run.started_at } }))).toBe(true)
    expect(targetState(targetFixture({ last_run: run, last_success: { ...run, status: 'succeeded' } })).label).toBe('Last backup failed')
    expect(targetState(targetFixture({ last_run: run, running: { trigger: 'manual', started_at: run.started_at } })).label).toBe('Backing up')
    expect(targetState(targetFixture({ overdue: true, last_success: { ...run, status: 'succeeded' } }))).toEqual({
      tone: 'warning',
      label: 'Overdue',
    })
  })

  it('shows a place with backups of another server as such', () => {
    expect(targetState(targetFixture({ restore_only: true, overdue: true }))).toEqual({
      tone: 'neutral',
      label: 'Backups from another server',
    })
  })
})

describe('changing a place', () => {
  const target = targetFixture()
  const settings = settingsFromDraft(draftFromTarget(target))

  it('wants the secret of a sign-in method that has none stored', () => {
    const toKey = { ...draftFromTarget(target), auth: 'key' as const }
    expect(validateDraft(toKey, ['password']).privateKey).toBe('Paste the private key.')
    expect(validateDraft(toKey, ['private_key'])).toEqual({})
    const toPassword = { ...draftFromTarget(targetFixture({ credentials_set: ['private_key'] })), auth: 'password' as const }
    expect(toPassword.password).toBe('')
    expect(validateDraft(toPassword, ['private_key']).password).toBe('Enter the password.')
    expect(validateDraft({ ...toPassword, password: 'new' }, ['private_key'])).toEqual({})
  })

  it('sends only what changed', () => {
    const all = initialParts(target)
    expect(targetChange(target, target.name, settings, false, all)).toBeNull()
    expect(targetChange(target, 'Offsite', settings, false, all)).toEqual({ name: 'Offsite' })
    expect(targetChange(target, target.name, settings, true, all)).toEqual({ settings })
    expect(targetChange(target, 'Offsite', settings, true, all)).toEqual({ name: 'Offsite', settings })
    expect(targetChange(target, target.name, settings, false, ['mail', 'server'])).toEqual({ parts: ['server', 'mail'] })
    // Nothing but the server settings is an explicit choice, never left out.
    expect(targetChange(target, target.name, settings, false, [])).toEqual({ parts: ['server'] })
    expect(targetChange(targetFixture({ parts: ['server'] }), target.name, settings, false, ['server'])).toBeNull()
  })

  it('never sends parts for a place with backups of another server', () => {
    const other = targetFixture({ restore_only: true, parts: [] })
    expect(targetChange(other, other.name, settings, false, null)).toBeNull()
    expect(targetChange(other, 'Old server', settings, false, null)).toEqual({ name: 'Old server' })
  })

  it('keeps parts this page does not know', () => {
    const newer = targetFixture({ parts: ['server', 'mail', 'calendars'] })
    expect(initialParts(newer)).toEqual(['server', 'mail'])
    expect(targetChange(newer, newer.name, settings, false, ['server', 'mail'])).toBeNull()
    expect(targetChange(newer, newer.name, settings, false, ['server'])).toEqual({ parts: ['server', 'calendars'] })
  })

  it('starts a new place with every part, a changed one with its own', () => {
    expect(initialParts(null)).toEqual(['server', 'mail', 'certificates'])
    expect(initialParts(targetFixture({ parts: [] }))).toEqual(['server'])
    // Stored names mean the same choice.
    expect(initialParts(targetFixture({ parts: ['ownmail.db', 'secret.key', 'tls'] }))).toEqual(['server', 'certificates'])
  })
})

const progress: BackupProgress = {
  part: 'mail',
  done: ['server'],
  files: 1500,
  bytes: 30_000_000,
  new_bytes: 2_500_000,
  uploaded: 4,
  updated_at: '2026-11-28T03:01:00Z',
}

describe('parts', () => {
  it('always include the server settings, in the usual order', () => {
    expect(normalParts([])).toEqual(['server'])
    expect(normalParts(['certificates', 'mail'])).toEqual(['server', 'mail', 'certificates'])
    expect(normalParts(['mail', 'unknown'])).toEqual(['server', 'mail'])
  })

  it('are named in plain words', () => {
    expect(chosenPartsText(['server', 'mail', 'certificates'])).toBe('Everything')
    expect(chosenPartsText(['server', 'mail'])).toBe('Server settings and accounts, and mail')
    expect(chosenPartsText(['server'])).toBe('Server settings and accounts')
  })
})

describe('progress', () => {
  it('shows the parts as steps', () => {
    expect(progressSteps(['server', 'mail', 'certificates'], progress)).toEqual([
      { part: 'server', state: 'done' },
      { part: 'mail', state: 'running' },
      { part: 'certificates', state: 'waiting' },
    ])
    expect(progressSteps(['server', 'mail'], null).map((s) => s.state)).toEqual(['waiting', 'waiting'])
    // A part the target no longer backs up but the backup under way does.
    expect(progressSteps(['server'], { ...progress, part: 'certificates' }).map((s) => s.part)).toEqual(['server', 'certificates'])
  })

  it('counts the settings and their key as one step, however the server names them', () => {
    expect(progressSteps(['server', 'mail'], { ...progress, done: ['ownmail.db'], part: 'secret.key' })).toEqual([
      { part: 'server', state: 'running' },
      { part: 'mail', state: 'waiting' },
    ])
    expect(progressSteps(['server', 'mail', 'certificates'], { ...progress, done: ['ownmail.db', 'secret.key', 'mail'], part: 'tls' })).toEqual([
      { part: 'server', state: 'done' },
      { part: 'mail', state: 'done' },
      { part: 'certificates', state: 'running' },
    ])
  })

  it('estimates how far it is from the last backup, never finished', () => {
    expect(progressShare(progress, 3000)).toBe(50)
    expect(progressShare({ ...progress, files: 4000 }, 3000)).toBe(99)
    expect(progressShare(progress, null)).toBeNull()
    expect(progressShare(progress, 0)).toBeNull()
    expect(progressShare(null, 3000)).toBeNull()
  })

  it('counts files and new data', () => {
    expect(progressCounts(progress)).toBe('1,500 files so far in this backup, 2.5 MB of it new')
    expect(progressCounts({ ...progress, files: 1, new_bytes: 0 })).toBe('1 file so far in this backup, nothing new yet')
  })

  it('says how old the numbers are once the backup has been quiet for a minute', () => {
    const at = Date.parse(progress.updated_at)
    expect(staleText(progress, at + 30_000)).toBeNull()
    expect(staleText(progress, at + 59_000)).toBeNull()
    expect(staleText(progress, at + 3 * 60_000)).toBe('Last news from the backup 3 minutes ago.')
    expect(staleText(progress, at + 65 * 60_000)).toBe('Last news from the backup 1 hour 5 min ago.')
    expect(staleText(null, at + 3 * 60_000)).toBeNull()
    expect(staleText({ ...progress, updated_at: '' }, at)).toBeNull()
  })
})

describe('history', () => {
  const run = { excluded_mailboxes: 0 } as BackupRun

  it('says how many mailboxes were left out', () => {
    expect(excludedText(run)).toBeNull()
    expect(excludedText({ ...run, excluded_mailboxes: 2 })).toBe('2 mailboxes not backed up, as set on their pages.')
    expect(excludedText({ ...run, excluded_mailboxes: 1 })).toBe('1 mailbox not backed up, as set on its page.')
    expect(excludedText({} as BackupRun)).toBeNull()
  })

  it('gives the size of a part', () => {
    expect(runPartText({ name: 'mail', files: 1200, bytes: 45_000_000, new_bytes: 0 })).toBe('1,200 files, 45 MB, nothing new')
    expect(runPartText({ name: 'mail', files: 1, bytes: 2000, new_bytes: 2000 })).toBe('1 file, 2.0 KB, 2.0 KB new')
  })

  it('puts the settings and their key together', () => {
    expect(
      groupRunParts([
        { name: 'ownmail.db', files: 1, bytes: 10, new_bytes: 5 },
        { name: 'secret.key', files: 1, bytes: 1, new_bytes: 0 },
        { name: 'tls', files: 3, bytes: 7, new_bytes: 0 },
      ]),
    ).toEqual([
      { name: 'server', files: 2, bytes: 11, new_bytes: 5 },
      { name: 'certificates', files: 3, bytes: 7, new_bytes: 0 },
    ])
    expect(groupRunParts(null)).toEqual([])
  })
})

describe('scheduleSavedText', () => {
  const daily = { times: ['18:00', '03:00'], alert_after_days: 3 }
  const keep = { last: 0, daily: 7, weekly: 0, monthly: 0 }
  it('says what was saved for which place', () => {
    expect(scheduleSavedText('Box', { schedule: daily, retention: null })).toBe('Box is backed up every day at 03:00 and 18:00.')
    expect(scheduleSavedText('Box', { schedule: null, retention: keep })).toBe('Box now keeps one a day for 7 days.')
    expect(scheduleSavedText('Box', { schedule: daily, retention: keep })).toBe(
      'Box is backed up every day at 03:00 and 18:00, and keeps one a day for 7 days.',
    )
    expect(scheduleSavedText('Box', { schedule: null, retention: null })).toBeNull()
  })
})

describe('checking the form of a place', () => {
  const server = { ...draftFromTarget(targetFixture()), password: 'secret' }

  it('wants a name of at most 100 characters', () => {
    expect(validateDraft({ ...server, name: '  ' }, null).name).toBe('Give this place a name.')
    expect(validateDraft({ ...server, name: 'x'.repeat(101) }, null).name).toBe('Use at most 100 characters.')
    expect(validateDraft({ ...server, name: 'x'.repeat(100) }, null).name).toBeUndefined()
  })

  it('wants the server name alone, without a port or path', () => {
    for (const host of ['u12345.your-storagebox.de:23', 'sftp://u12345.your-storagebox.de', 'my server']) {
      expect(validateDraft({ ...server, host }, null).host).toMatch(/name only/)
    }
  })

  it('wants a port from 1 to 65535, and takes 22 when left empty', () => {
    for (const port of ['0', '65536', 'ssh', '2.5']) expect(validateDraft({ ...server, port }, null).port).toMatch(/1 to 65535/)
    expect(validateDraft({ ...server, port: '' }, null)).toEqual({})
    expect(settingsFromDraft({ ...server, port: '' }).addr).toBe('u12345.your-storagebox.de:22')
  })

  it('wants the password or the whole private key of a new place', () => {
    expect(validateDraft({ ...server, password: '' }, null).password).toBe('Enter the password.')
    const key = { ...server, auth: 'key' as const, password: '' }
    expect(validateDraft(key, null).privateKey).toBe('Paste the private key.')
    expect(validateDraft({ ...key, privateKey: 'AAAAC3NzaC1lZDI1NTE5' }, null).privateKey).toMatch(/from the line with BEGIN/)
    const whole = '-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXk\n-----END OPENSSH PRIVATE KEY-----'
    expect(validateDraft({ ...key, privateKey: whole }, null)).toEqual({})
    // A key saved before is kept when the field stays empty; a stored password does not count for a key.
    expect(validateDraft(key, ['private_key'])).toEqual({})
    expect(validateDraft(key, ['password']).privateKey).toBe('Paste the private key.')
  })

  it('takes the lines that identify the server without comments, at most 32', () => {
    expect(validateDraft({ ...server, hostKeys: `# from ssh-keyscan\n\n${HOST_KEY}\n` }, null).hostKeys).toBeUndefined()
    expect(validateDraft({ ...server, hostKeys: '# only a comment' }, null).hostKeys).toMatch(/Paste the lines that identify the server/)
    expect(validateDraft({ ...server, hostKeys: Array(33).fill(HOST_KEY).join('\n') }, null).hostKeys).toBe('Paste at most 32 lines.')
  })

  it('wants what cloud storage needs, and its secret key only for a new place', () => {
    const errors = validateDraft({ ...emptyDraft('s3'), name: 'Cloud' }, null)
    expect(Object.keys(errors).sort()).toEqual(['accessKeyId', 'bucket', 'region', 'secretAccessKey'])
    expect(validateDraft({ ...emptyDraft('s3'), name: 'Cloud' }, ['secret_access_key']).secretAccessKey).toBeUndefined()
  })

  it('wants the address of cloud storage alone, encrypted unless on this computer', () => {
    const cloud = { ...emptyDraft('s3'), name: 'Cloud', region: 'fsn1', bucket: 'backups', accessKeyId: 'AK', secretAccessKey: 'SK' }
    expect(validateDraft({ ...cloud, endpoint: 'https://s3.example.com/bucket' }, null).endpoint).toMatch(/address only/)
    expect(validateDraft({ ...cloud, endpoint: 'http://s3.example.com' }, null).endpoint).toMatch(/https/)
    expect(validateDraft({ ...cloud, endpoint: 'http://localhost:9000' }, null).endpoint).toBeUndefined()
    expect(validateDraft({ ...cloud, endpoint: 'http://127.0.0.1:9000/' }, null).endpoint).toBeUndefined()
    expect(validateDraft({ ...cloud, endpoint: '' }, null)).toEqual({})
    expect(validateDraft({ ...cloud, bucket: 'My_Backups' }, null).bucket).toMatch(/3 to 63/)
    expect(validateDraft({ ...cloud, prefix: 'my backups' }, null).prefix).toMatch(/letters, digits/)
  })

  it('tells whether anything is wrong', () => {
    expect(hasErrors({})).toBe(false)
    expect(hasErrors({ name: undefined })).toBe(false)
    expect(hasErrors({ name: 'Give this place a name.' })).toBe(true)
  })

  it('reads the server and its port back from a saved place, also an address in brackets', () => {
    const target = targetFixture({ settings: { type: 'sftp', addr: '[2001:db8::5]:2222', user: 'backup', host_keys: [HOST_KEY], root: '' } })
    expect(draftFromTarget(target)).toMatchObject({ provider: 'sftp', host: '2001:db8::5', port: '2222', auth: 'password' })
    expect(settingsFromDraft({ ...draftFromTarget(target), password: '' }).addr).toBe('[2001:db8::5]:2222')
    expect(draftFromTarget(targetFixture({ credentials_set: ['private_key'] })).auth).toBe('key')
  })
})
