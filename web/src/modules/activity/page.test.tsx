import { renderToStaticMarkup } from 'react-dom/server'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../../shared/api/index.ts'
import { createTestQueryClient, withQuery } from '../../shared/query/testing.tsx'
import { buttonsOf, textOf } from '../../shared/testing.ts'
import { ActivityPage } from './ActivityPage.tsx'
import type { Activity } from './types.ts'

const request = vi.hoisted(() => vi.fn())
vi.mock('../../shared/api/index.ts', async (original) => ({
  ...(await original<typeof import('../../shared/api/index.ts')>()),
  request,
}))

const { listActivity } = await import('./api.ts')

const entry: Activity = { at: '2026-11-28T10:00:00Z', actor: 'anna@example.com', action: 'mail.domain.create', target: 'example.com', detail: '' }

async function page(entries: Activity[] | Error | null) {
  const client = createTestQueryClient()
  const key = ['activity', 50]
  if (entries instanceof Error) {
    await client.prefetchQuery({ queryKey: key, queryFn: () => Promise.reject(entries) })
    client.setQueryDefaults(key, { retryOnMount: false })
  } else if (entries) client.setQueryData(key, entries)
  const html = renderToStaticMarkup(withQuery(<ActivityPage />, client))
  return { html, text: textOf(html) }
}

beforeEach(() => {
  request.mockReset()
})

describe('the activity page', () => {
  it('tells what happened in sentences, the thing changed linked', async () => {
    const { html, text } = await page([entry])
    expect(html).toContain('<h1>Activity</h1>')
    expect(text).toMatch(/anna@example\.com .*example\.com/)
    expect(html).toMatch(/<a href="#\/domains\/example\.com"[^>]*>example\.com<\/a>/)
    expect(html).toContain('dateTime="2026-11-28T10:00:00.000Z"')
    // Fewer entries than asked for: there is no more to show.
    expect(buttonsOf(html)).toEqual([])
  })

  it('offers more when the page is full', async () => {
    const { html } = await page(Array.from({ length: 50 }, () => entry))
    expect(buttonsOf(html)).toEqual(['Show more'])
  })

  it('says when nothing happened yet', async () => {
    expect((await page([])).text).toContain('Nothing yet')
  })

  it('shows loading, then a failure with a way to try again', async () => {
    expect((await page(null)).text).toContain('Loading activity…')
    const { html, text } = await page(new ApiError(500, 'the log is locked'))
    expect(text).toContain("Couldn't load the activity")
    expect(text).toContain('the log is locked')
    expect(buttonsOf(html)).toEqual(['Try again'])
  })

  it('asks for as many entries as it shows, and copes with an empty answer', async () => {
    request.mockResolvedValue(null)
    expect(await listActivity(100)).toEqual([])
    expect(request).toHaveBeenCalledWith('/activity?limit=100')
  })
})
