import { t } from '../shared/i18n/index.ts'

// OwnMail's mark: a rounded square with a round cut-out holding two bars (server slots). The same
// shapes as docs/images/ownmail-icon-*.svg and public/favicon.svg, drawn in the text colour so it
// follows the theme.
export function BrandMark() {
  return (
    <svg className="brand-mark" viewBox="0 0 32 32" aria-hidden="true" fill="currentColor">
      <path
        fillRule="evenodd"
        d="M11 2h10a9 9 0 0 1 9 9v10a9 9 0 0 1-9 9H11a9 9 0 0 1-9-9V11a9 9 0 0 1 9-9Z M16 6.5a9.5 9.5 0 1 0 0 19 9.5 9.5 0 1 0 0-19Z"
      />
      <rect x="11" y="11.5" width="10" height="3" rx="1.5" />
      <rect x="11" y="17.5" width="10" height="3" rx="1.5" />
    </svg>
  )
}

// The product's name with its mark, on the sign-in screens and in the sidebar.
export function Brand({ href }: { href?: string }) {
  const content = (
    <>
      <BrandMark />
      <span className="brand-name">{t({ defaultMessage: 'OwnMail' })}</span>
    </>
  )
  return href ? (
    <a className="brand" href={href}>
      {content}
    </a>
  ) : (
    <span className="brand">{content}</span>
  )
}
