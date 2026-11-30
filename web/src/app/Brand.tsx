// The product's name with its mark, on the sign-in screens and in the sidebar.
export function Brand({ href }: { href?: string }) {
  const content = (
    <>
      <svg className="brand-mark" viewBox="0 0 24 24" aria-hidden="true">
        <rect x="2.5" y="5" width="19" height="14" rx="3" fill="none" stroke="currentColor" strokeWidth="1.8" />
        <path d="m3.5 7 8.5 6 8.5-6" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinejoin="round" />
      </svg>
      OwnMail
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
