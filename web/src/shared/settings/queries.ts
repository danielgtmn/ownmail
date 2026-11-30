import { getSettings } from './api.ts'

// Query keys of the mail server's settings, shared by every page that loads them. A key always goes with the
// loader named next to it, so every page that shows them shares the cached answer.

/** `getSettings()`: the mail server's settings. Keys of other settings data start with it too. */
export const settingsKey = ['settings'] as const

export const settingsQuery = { queryKey: settingsKey, queryFn: getSettings }
