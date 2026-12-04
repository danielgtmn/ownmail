// The user documentation (docs/ in the repository, shown by GitHub), for what can't be done here.
// The project has no wiki; every link to a guide goes through here.
const GUIDE = 'https://github.com/ownlabs-dev/ownmail/blob/main/docs'

/** A page of docs/ by its file name without ".md" ("Backups"), optionally at a section's anchor. */
export function guideHref(page: string, section?: string): string {
  return `${GUIDE}/${page}.md${section ? `#${section}` : ''}`
}
