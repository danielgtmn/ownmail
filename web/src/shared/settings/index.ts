import './settings.css'

export { getSettings, updateSettings, type DetectedAddress, type ServerSettings, type SettingsChange } from './api.ts'
export {
  isIPv6,
  LOCKED_NOTE,
  normalizeAddress,
  normalizeDomain,
  validateAddress,
  validateDomain,
  validateEmail,
} from './rules.ts'
export { settingsKey, settingsQuery } from './queries.ts'
export { announceSaved, saveSettings, type SaveResult } from './save.ts'
export {
  getMailHealth,
  getMailReadiness,
  getMailService,
  healthLine,
  mailHealthKey,
  mailReadinessKey,
  mailServiceKey,
  validateMailHost,
  type HealthCheck,
  type HealthLine,
  type HealthState,
  type MailHealth,
} from './mailHealth.ts'
export { MailHealthList } from './MailHealthList.tsx'
