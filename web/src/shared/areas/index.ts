// The names of OwnMail's areas. The sidebar, page titles and links in text all use these, so an area is
// called the same everywhere (rules in web/AGENTS.md).
export const AREA = {
  domains: 'Domains',
  organisations: 'Organisations',
  status: 'Server status',
  activity: 'Activity',
  settings: 'Settings',
  backups: 'Backups',
  admins: 'Administrators',
  tokens: 'Access tokens',
} as const

// What the header buttons of the lists say. "Add …" creates something.
export const ADD = {
  domain: 'Add domain',
  mailbox: 'Add mailbox',
  forwarding: 'Add forwarding',
  organisation: 'Add organisation',
  admin: 'Add administrator',
  token: 'Add access token',
} as const
