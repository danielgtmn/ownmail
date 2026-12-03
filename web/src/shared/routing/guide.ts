// The guides (the project's wiki), for what can't be done here.
const GUIDE = 'https://github.com/ownlabs-dev/ownmail/wiki'

export function guideHref(page: string, section?: string): string {
  return `${GUIDE}/${page}${section ? `#${section}` : ''}`
}
