import { renderToStaticMarkup } from 'react-dom/server'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../../shared/api/index.ts'
import { createTestQueryClient, withQuery } from '../../shared/query/testing.tsx'
import { buttonsOf, textOf } from '../../shared/testing.ts'
import { removePlace } from './actions.ts'
import type { BackupStatus } from './api.ts'
import { targetFixture } from './testing.ts'
import { TargetPage } from './TargetPage.tsx'

const ui = vi.hoisted(() => ({
  confirm: vi.fn(),
  toast: { success: vi.fn(), error: vi.fn(), warning: vi.fn() },
  request: vi.fn(),
}))
vi.mock('@ui-sdk/react/alert-dialog', async (original) => ({
  ...(await original<typeof import('@ui-sdk/react/alert-dialog')>()),
  confirm: ui.confirm,
}))
vi.mock('@ui-sdk/react/toast', async (original) => ({
  ...(await original<typeof import('@ui-sdk/react/toast')>()),
  toast: ui.toast,
}))
vi.mock('../../shared/api/index.ts', async (original) => ({
  ...(await original<typeof import('../../shared/api/index.ts')>()),
  request: ui.request,
}))

const { removeTarget } = await import('./api.ts')

beforeEach(() => {
  vi.clearAllMocks()
})

describe('removing a place for backups', () => {
  it('asks first, saying the backups there stay at the provider', async () => {
    ui.confirm.mockResolvedValue(false)
    const save = vi.fn()
    expect(await removePlace(targetFixture(), save)).toBe(false)
    expect(ui.confirm).toHaveBeenCalledWith({
      title: 'Remove Storage Box?',
      description: expect.stringContaining('No more backups go there. The backups already stored there stay at the provider'),
      confirmLabel: 'Remove place',
      cancelLabel: 'Cancel',
    })
    expect(save).not.toHaveBeenCalled()
    expect(ui.toast.success).not.toHaveBeenCalled()
  })

  it('says for backups of another server that mailboxes can no longer be restored from them', async () => {
    ui.confirm.mockResolvedValue(false)
    await removePlace(targetFixture({ restore_only: true, name: 'Old server' }), vi.fn())
    expect(ui.confirm).toHaveBeenCalledWith(
      expect.objectContaining({ title: 'Remove Old server?', description: expect.stringContaining('can no longer be restored') }),
    )
  })

  it('removes it once confirmed and says so', async () => {
    ui.confirm.mockResolvedValue(true)
    ui.request.mockResolvedValue(undefined)
    expect(await removePlace(targetFixture({ id: 't 1' }), (id) => removeTarget(id))).toBe(true)
    expect(ui.request).toHaveBeenCalledWith('/backups/targets/t%201', { method: 'DELETE' })
    expect(ui.toast.success).toHaveBeenCalledWith('Storage Box was removed.')
  })

  it('does not say it was removed when it failed', async () => {
    ui.confirm.mockResolvedValue(true)
    expect(await removePlace(targetFixture(), () => Promise.reject(new ApiError(500, 'locked')))).toBe(false)
    expect(ui.toast.success).not.toHaveBeenCalled()
  })
})

describe('the page of a place', () => {
  function page(status: BackupStatus | null, id = 't1') {
    const client = createTestQueryClient()
    if (status) client.setQueryData(['backups'], status)
    const html = renderToStaticMarkup(withQuery(<TargetPage id={id} />, client))
    return { html, text: textOf(html) }
  }

  it('ends with removing it, explained before the button', () => {
    const { html, text } = page({ recovery_key_set: true, targets: [targetFixture()] })
    expect(text).toContain('Remove this place No more backups go there.')
    expect(html).toMatch(/<section[^>]*data-tone="danger"/)
    expect(buttonsOf(html).at(-1)).toBe('Remove place')
  })

  it('says when the place is gone, with a way back to the list', () => {
    const { html, text } = page({ recovery_key_set: true, targets: [targetFixture()] }, 'gone')
    expect(buttonsOf(html)).not.toContain('Remove place')
    expect(html).toContain('href="#/backups"')
    expect(text).not.toContain('Storage Box')
  })
})
