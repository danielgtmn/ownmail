import { afterEach, describe, expect, it, vi } from 'vitest'
import { getSettings } from './api.ts'
import { saveSettings } from './save.ts'
import { call, json, mockFetch, settingsFixture } from './testing.ts'

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('saving settings', () => {
  it('sends only the changed field with the request marker', async () => {
    const saved = settingsFixture({ mail_host: 'mail.example.com' })
    const fetchMock = mockFetch(json(saved))
    const result = await saveSettings({ mail_host: 'mail.example.com' })
    const [url, init] = call(fetchMock, 0)
    expect(url).toBe('/api/settings')
    expect(init.method).toBe('PUT')
    expect(init.body).toBe('{"mail_host":"mail.example.com"}')
    expect((init.headers as Record<string, string>)['X-Ownmail-Request']).toBe('1')
    expect(result).toEqual({ settings: saved, applied: true })
  })

  it('reads the saved state back when the change is stored but not in effect yet', async () => {
    const saved = settingsFixture({ server_ips: ['203.0.113.5'] })
    const fetchMock = mockFetch(json({ error: 'saved, but not applied yet', code: 'not_applied' }, 502), json(saved))
    const result = await saveSettings({ server_ips: ['203.0.113.5'] })
    expect(call(fetchMock, 1)[0]).toBe('/api/settings')
    expect(call(fetchMock, 1)[1].method).toBe('GET')
    expect(result).toEqual({ settings: saved, applied: false })
  })

  it('passes other errors on with the server message', async () => {
    mockFetch(json({ error: 'This value is set when the server starts and cannot be changed here.' }, 409))
    await expect(saveSettings({ mail_host: 'x.example.com' })).rejects.toMatchObject({ status: 409 })
  })

  it('fills in missing lists', async () => {
    mockFetch(json({ ...settingsFixture(), server_ips: null, detected_ips: null }))
    const settings = await getSettings()
    expect(settings.server_ips).toEqual([])
    expect(settings.detected_ips).toEqual([])
  })
})
