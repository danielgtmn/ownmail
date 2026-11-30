import { hrefFor, hrefWithQuery } from '../../shared/routing/index.ts'
import type { BackupTarget } from './api.ts'
import type { Mode } from './rules.ts'

// The addresses of the backups' pages. Setting a place up or changing it happens on a page of its
// own, not in a dialog: the form is long and changes with the choices, and Back and links work.

export const BACKUPS_HREF = hrefFor('backups')

// The page that adds a place: #/backups/new?for=backup or ?for=restore.
export function newPlaceHref(mode: Mode): string {
  return hrefWithQuery(['backups', 'new'], { for: mode })
}

// The page of a place (#/backups/<id>), optionally at one of its sections.
export function placeHref(target: Pick<BackupTarget, 'id'>, section?: 'parts' | 'schedule'): string {
  return section ? hrefWithQuery(['backups', target.id], { section }) : hrefFor('backups', target.id)
}
