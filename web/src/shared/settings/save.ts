import { toast } from '@ui-sdk/react/toast'
import { isSavedButNotApplied } from '../api/index.ts'
import { getSettings, updateSettings, type ServerSettings, type SettingsChange } from './api.ts'
import { t } from '../i18n/index.ts'

export const notAppliedMessage = () =>
  t({ defaultMessage: "Saved. The mail server couldn't switch over yet and keeps trying in the background; this usually sorts itself out within a minute." })

export type SaveResult = { settings: ServerSettings; applied: boolean }

// A 502 means the change is stored but not yet in effect; read the stored state back instead of failing.
export async function saveSettings(change: SettingsChange): Promise<SaveResult> {
  try {
    return { settings: await updateSettings(change), applied: true }
  } catch (error) {
    if (!isSavedButNotApplied(error)) throw error
    return { settings: await getSettings(), applied: false }
  }
}

export function announceSaved(result: SaveResult, message: string) {
  if (result.applied) toast.success(message)
  else toast.warning(notAppliedMessage())
}
