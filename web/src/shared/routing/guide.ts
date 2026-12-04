// The user documentation in the project's wiki, for what can't be done here. The wiki is
// copied from docs/ in the repository (scripts/wiki.sh); every link to a guide goes through here.
const GUIDE = 'https://github.com/ownlabs-dev/ownmail/wiki'

/** A page of the documentation by its name in docs/ without ".md" ("Backups"), optionally at a section's anchor. */
export function guideHref(page: string, section?: string): string {
  return `${GUIDE}/${page}${section ? `#${section}` : ''}`
}
