import { Drawer, DrawerBackdrop, DrawerContent, DrawerTitle, DrawerTrigger } from '@ui-sdk/react/drawer'
import { useEffect, useRef, useState } from 'react'
import { modules } from '../modules/registry.ts'
import { checkRecoveryKeyOnce, resetRecoveryKeyCheck } from '../shared/backups/index.ts'
import { useCurrentPageTitle, useMediaQuery, usePageTitle } from '../shared/hooks/index.ts'
import { hrefFor, replaceHash, useRoute } from '../shared/routing/index.ts'
import { EmptyState, MenuIcon } from '../shared/ui/index.ts'
import { Brand } from './Brand.tsx'
import { ChangePasswordDialog } from './ChangePasswordDialog.tsx'
import { moduleFor } from './modules.ts'
import { ModulePage } from './ModulePage.tsx'
import { Sidebar, type SidebarProps } from './sidebar/Sidebar.tsx'
import './sidebar/sidebar.css'

// After a page is opened, focus goes to its heading, so a screen reader starts there. A page whose
// code or data still loads has none yet (or still shows the previous page's for a moment): the main
// area holds focus until the heading appears, and focus follows when the heading is replaced, until
// the person moves it themselves.
function focusHeading(main: HTMLElement): () => void {
  const place = () => {
    const active = document.activeElement
    if (active !== main && active !== document.body && active !== null) return
    const heading = main.querySelector<HTMLElement>('h1')
    if (heading && !heading.hasAttribute('tabindex')) heading.tabIndex = -1
    if (heading) heading.focus({ preventScroll: true })
    else main.focus({ preventScroll: true })
  }
  main.focus({ preventScroll: true })
  place()
  const observer = new MutationObserver(place)
  observer.observe(main, { childList: true, subtree: true })
  const timer = window.setTimeout(() => observer.disconnect(), 5000)
  return () => {
    observer.disconnect()
    window.clearTimeout(timer)
  }
}

function NotFound() {
  usePageTitle('Page not found')
  return (
    <EmptyState title="Page not found" description="This page doesn't exist." action={<a href={hrefFor()}>Go to the start page</a>} />
  )
}

// The start page is the list of domains.
const START = modules[0].basePath.replace(/^\//, '')

export function Shell() {
  const route = useRoute()
  const { segments } = route
  const phone = useMediaQuery('(max-width: 760px)')
  const published = useCurrentPageTitle()
  const [menuOpen, setMenuOpen] = useState(false)
  const [changingPassword, setChangingPassword] = useState(false)
  const mainRef = useRef<HTMLElement>(null)
  const firstRender = useRef(true)
  const atStart = segments.length === 0
  const shown = atStart ? [START] : segments
  const match = moduleFor(modules, shown)
  const routeKey = segments.join('/') + '?' + route.query.toString()
  const pageTitle = published && published.area === (shown[0] ?? '') ? published.title : null

  // #/ shows the domains under their own address, so the sidebar marks them.
  useEffect(() => {
    if (atStart) replaceHash(hrefFor(START) + (route.query.size > 0 ? '?' + route.query.toString() : ''))
  }, [atStart, route.query])

  // The shell lives as long as a sign-in: once in it, an admin is shown a
  // recovery key nobody confirmed yet as kept safe, on whatever page.
  useEffect(() => {
    void checkRecoveryKeyOnce()
    return resetRecoveryKeyCheck
  }, [])

  // Following a link in the drawer closes it.
  const [shownRoute, setShownRoute] = useState(routeKey)
  if (shownRoute !== routeKey) {
    setShownRoute(routeKey)
    setMenuOpen(false)
  }

  useEffect(() => {
    if (firstRender.current) {
      firstRender.current = false
      return
    }
    // A change of the address within a page (a tab, a query used up) leaves
    // focus where it is: the control that changed it is still there.
    const main = mainRef.current
    if (!main) return
    const active = document.activeElement
    if (active && active !== main && main.contains(active)) return
    return focusHeading(main)
  }, [routeKey])

  const sidebar: SidebarProps = {
    modules,
    segments: shown,
    currentModule: match?.module.id ?? null,
    onChangePassword: () => setChangingPassword(true),
  }

  const content = match ? <ModulePage key={match.module.id} module={match.module} segments={match.rest} /> : <NotFound />

  return (
    <div className="shell" data-layout={phone ? 'phone' : 'wide'}>
      {phone ? (
        <header className="topbar">
          <Drawer side="left" open={menuOpen} onOpenChange={setMenuOpen}>
            <DrawerTrigger className="topbar-menu" aria-label="Open navigation">
              <MenuIcon />
            </DrawerTrigger>
            <DrawerBackdrop className="nav-drawer-backdrop" />
            <DrawerContent className="nav-drawer">
              <DrawerTitle className="visually-hidden">Navigation</DrawerTitle>
              <Sidebar {...sidebar} />
            </DrawerContent>
          </Drawer>
          <Brand href={hrefFor()} />
          <span className="topbar-context">{pageTitle ?? match?.module.label ?? ''}</span>
        </header>
      ) : (
        <div className="shell-side">
          <Sidebar {...sidebar} />
        </div>
      )}
      <main className="shell-main" ref={mainRef} tabIndex={-1} aria-label={pageTitle ?? undefined}>
        <div className="shell-content">{content}</div>
      </main>
      <ChangePasswordDialog open={changingPassword} onOpenChange={setChangingPassword} />
    </div>
  )
}
