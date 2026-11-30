import { Checkbox } from '@ui-sdk/react/checkbox'
import { Field } from '@ui-sdk/react/field'
import { isValidElement, type ReactElement, type ReactNode } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { BackupPart } from './api.ts'
import { PartsChoice } from './PartsChoice.tsx'
import { initialParts } from './rules.ts'

const request = vi.hoisted(() => vi.fn())
vi.mock('../../shared/api/index.ts', () => ({ request, encodeSegment: encodeURIComponent }))

const { addTarget, getBackups, updateTarget } = await import('./api.ts')

type Props = { children?: ReactNode; checked?: boolean; disabled?: boolean; onCheckedChange?: (checked: boolean) => void }

function elements(node: ReactNode): ReactElement<Props>[] {
  if (Array.isArray(node)) return node.flatMap(elements)
  if (!isValidElement<Props>(node)) return []
  return [node, ...elements(node.props.children)]
}

// The checkbox of one part, as PartsChoice draws it. The tests run without a
// browser page, so the box is "clicked" by calling what a click calls.
function box(tree: ReactNode, part: BackupPart): ReactElement<Props> {
  const field = elements(tree).find((element) => element.type === Field && element.key === part)
  const checkbox = elements(field?.props.children).find((element) => element.type === Checkbox)
  if (!checkbox) throw new Error(`no checkbox for ${part}`)
  return checkbox
}

beforeEach(() => {
  request.mockReset()
})

describe('choosing what is backed up', () => {
  it('unticking the certificates leaves the other parts', () => {
    const onChange = vi.fn()
    const tree = PartsChoice({ value: initialParts(null), onChange })
    const certificates = box(tree, 'certificates')
    expect(certificates.props.checked).toBe(true)
    certificates.props.onCheckedChange?.(false)
    expect(onChange).toHaveBeenCalledWith(['server', 'mail'])
  })

  it('ticking a part puts it back in its place', () => {
    const onChange = vi.fn()
    box(PartsChoice({ value: ['server', 'certificates'], onChange }), 'mail').props.onCheckedChange?.(true)
    expect(onChange).toHaveBeenCalledWith(['server', 'mail', 'certificates'])
  })

  it('never lets the server settings be unticked', () => {
    const server = box(PartsChoice({ value: [], onChange: () => {} }), 'server')
    expect(server.props.checked).toBe(true)
    expect(server.props.disabled).toBe(true)
  })

  it('focuses the first part that can be chosen when asked to', () => {
    const tree = PartsChoice({ value: ['server'], autoFocus: true, onChange: () => {} })
    expect((box(tree, 'mail').props as { autoFocus?: boolean }).autoFocus).toBe(true)
    expect((box(tree, 'certificates').props as { autoFocus?: boolean }).autoFocus).toBeUndefined()
  })
})

describe('the requests', () => {
  const settings = { type: 'sftp' as const, addr: 'backup.example.com:22', user: 'backup', host_keys: [], root: '' }

  it('set up a new place with the full list of parts, never a missing one', async () => {
    request.mockResolvedValue({ target: {} })
    await addTarget({ name: 'Offsite', settings, parts: initialParts(null) })
    expect(request).toHaveBeenCalledWith('/backups/targets', {
      method: 'POST',
      body: { name: 'Offsite', settings, parts: ['server', 'mail', 'certificates'] },
    })
  })

  it('set up a new place with what was left after unticking', async () => {
    request.mockResolvedValue({ target: {} })
    let parts = initialParts(null)
    box(PartsChoice({ value: parts, onChange: (next) => (parts = next) }), 'certificates').props.onCheckedChange?.(false)
    await addTarget({ name: 'Offsite', settings, parts })
    expect(request.mock.calls[0][1].body.parts).toEqual(['server', 'mail'])
  })

  it('send parts this page does not know back unchanged', async () => {
    request.mockResolvedValue({})
    await updateTarget('t1', { parts: ['server', 'calendars'] })
    expect(request).toHaveBeenCalledWith('/backups/targets/t1', { method: 'PATCH', body: { parts: ['server', 'calendars'] } })
  })

  it('read a missing list as everything and an empty one as the server settings only', async () => {
    const target = { id: 't1', schedule: { times: null } }
    request.mockResolvedValue({ targets: [{ ...target, parts: null }, { ...target, parts: [] }, { ...target, parts: ['server', 'calendars'] }] })
    const status = await getBackups()
    expect(status.targets.map((t) => t.parts)).toEqual([['server', 'mail', 'certificates'], [], ['server', 'calendars']])
    expect(status.targets.map((t) => initialParts(t))).toEqual([['server', 'mail', 'certificates'], ['server'], ['server']])
    expect(status.targets.map((t) => t.restore_only)).toEqual([false, false, false])
  })

  it('add a place with backups of another server with its recovery key and nothing to back up', async () => {
    request.mockResolvedValue({ target: {} })
    await addTarget({ name: 'Old server', settings, restore_only: true, recovery_key: 'ABCDE' })
    expect(request).toHaveBeenCalledWith('/backups/targets', {
      method: 'POST',
      body: { name: 'Old server', settings, restore_only: true, recovery_key: 'ABCDE' },
    })
  })

  it('read the lists of runs and stored backups, bare or wrapped', async () => {
    const { listRuns, listSnapshots } = await import('./api.ts')
    request.mockResolvedValueOnce([{ id: 'r1' }]).mockResolvedValueOnce({ runs: null })
    expect(await listRuns('t1')).toEqual([{ id: 'r1' }])
    expect(await listRuns('t1')).toEqual([])
    expect(request).toHaveBeenCalledWith('/backups/targets/t1/runs?limit=20')
    request.mockResolvedValueOnce({ snapshots: [{ id: 's1' }] }).mockResolvedValueOnce(null)
    expect(await listSnapshots('t1')).toEqual([{ id: 's1' }])
    expect(await listSnapshots('t1')).toEqual([])
  })
})
