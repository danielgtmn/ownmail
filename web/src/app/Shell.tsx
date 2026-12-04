import { Drawer, DrawerBackdrop, DrawerContent, DrawerTitle, DrawerTrigger } from '@ui-sdk/react/drawer'
import { useEffect, useMemo, useRef, useState } from 'react'
import {
  familyRows,
  familyStatus,
  familySummary,
  overviewSummary,
  useFamilyEntries,
  useMailDomains,
} from '../modules/mail/index.ts'
import { modules } from '../modules/registry.ts'
import { checkRecoveryKeyOnce, resetRecoveryKeyCheck } from '../shared/backups/index.ts'
import { useCurrentPageTitle, useMediaQuery, usePageTitle } from '../shared/hooks/index.ts'
import { hrefFor, useRoute } from '../shared/routing/index.ts'
import { useSession } from '../shared/session/index.ts'
import { EmptyState, MenuIcon } from '../shared/ui/index.ts'
import { Brand } from './Brand.tsx'
import { ChangePasswordDialog } from './ChangePasswordDialog.tsx'
import { lazyPage } from './lazyPage.ts'
import { modulesFor, routeFor } from './modules.ts'
import { ModulePage, PageFrame } from './ModulePage.tsx'
import { ALL, currentRow, overviewRows, railEntries, selectTile } from './sidebar/selection.ts'
import { Sidebar, type ColumnRow, type SidebarProps } from './sidebar/Sidebar.tsx'
import { UpdateNotice } from './UpdateNotice.tsx'
import { t } from '../shared/i18n/index.ts'
import './sidebar/sidebar.css'

// The start page at #/: what needs attention, the server at a glance and the first steps.
const StartPage = lazyPage<object>(() => import('./start/StartPage.tsx').then((page) => page.StartPage))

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
  usePageTitle(t({ defaultMessage: 'Page not found' }))
  return (
    <EmptyState title={t({ defaultMessage: 'Page not found' })} description={t({ defaultMessage: "This page doesn't exist." })} action={<a href={hrefFor()}>{t({ defaultMessage: 'Go to the start page' })}</a>} />
  )
}

function overviewOf(shown: typeof modules): ColumnRow[] {
  return overviewRows(shown).map((row) => ({
    ...row,
    useCount: shown.find((module) => `overview:${module.id}` === row.key)?.useCount,
  }))
}

export function Shell() {
  const { admin } = useSession()
  // An administrator of some domains gets no pages about the server itself, neither in the sidebar nor by address.
  const wholeServer = admin.all_domains
  const shown = useMemo(() => modulesFor(modules, { all_domains: wholeServer }), [wholeServer])
  const overview = useMemo(() => overviewOf(shown), [shown])
  const route = useRoute()
  const { segments } = route
  const phone = useMediaQuery('(max-width: 760px)')
  const published = useCurrentPageTitle()
  const [menuOpen, setMenuOpen] = useState(false)
  const [changingPassword, setChangingPassword] = useState(false)
  const [lastTile, setLastTile] = useState(ALL)
  const mainRef = useRef<HTMLElement>(null)
  const firstRender = useRef(true)
  const match = routeFor(modules, segments, { all_domains: wholeServer })
  const routeKey = segments.join('/') + '?' + route.query.toString()
  const allHref = hrefFor()
  const pageTitle = published && published.area === (segments[0] ?? '') ? published.title : null

  const domains = useMailDomains()
  const families = useMemo(() => domains.data ?? [], [domains.data])
  const tile = selectTile(
    route,
    families.map((family) => family.domain),
    overview,
    lastTile,
  )
  if (tile !== lastTile) setLastTile(tile)
  const selected = tile === ALL ? undefined : families.find((family) => family.domain === tile)
  const entries = useFamilyEntries(tile === ALL ? null : tile)

  // Following a link in the drawer closes it, except a tile: that opens its column next to it.
  const [shownRoute, setShownRoute] = useState(routeKey)
  const [tileFollowed, setTileFollowed] = useState(false)
  if (shownRoute !== routeKey) {
    setShownRoute(routeKey)
    if (tileFollowed) setTileFollowed(false)
    else setMenuOpen(false)
  }

  // The shell lives as long as a sign-in: once in it, an admin is shown a
  // recovery key nobody confirmed yet as kept safe, on whatever page.
  useEffect(() => {
    if (!wholeServer) return
    void checkRecoveryKeyOnce()
    return resetRecoveryKeyCheck
  }, [wholeServer])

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

  const rows: ColumnRow[] = tile === ALL ? overview : selected ? familyRows(selected, entries.mailboxes, entries.aliases) : []
  const rowKey = currentRow(rows, route)

  const sidebar: SidebarProps = {
    tile,
    allHref,
    families: families.map((family) => ({ family, status: familyStatus(family) })),
    // A domain's tile is not a server page: only the open area's tile is current.
    railEntries: railEntries(shown, match?.module.id ?? null),
    column: {
      title: tile === ALL ? t({ defaultMessage: 'All domains' }) : tile,
      summary:
        tile === ALL
          ? domains.status === 'success'
            ? overviewSummary(families)
            : domains.status === 'error'
              ? t({ defaultMessage: "Couldn't load the domains" })
              : t({ defaultMessage: 'Loading…' })
          : selected
            ? familySummary(selected)
            : domains.status === 'pending'
              ? t({ defaultMessage: 'Loading…' })
              : t({ defaultMessage: 'Not on this server' }),
      rows,
      currentRow: rowKey,
    },
    onChangePassword: () => setChangingPassword(true),
    onTile: () => setTileFollowed(true),
  }

  const content =
    segments.length === 0 ? (
      <PageFrame key="start">
        <StartPage />
      </PageFrame>
    ) : match ? (
      <ModulePage key={match.module.id} module={match.module} segments={match.rest} />
    ) : (
      <NotFound />
    )

  return (
    <div className="shell" data-layout={phone ? 'phone' : 'wide'}>
      {phone ? (
        <header className="topbar">
          <Drawer side="left" open={menuOpen} onOpenChange={setMenuOpen}>
            <DrawerTrigger className="topbar-menu" aria-label={t({ defaultMessage: 'Open navigation' })}>
              <MenuIcon />
            </DrawerTrigger>
            <DrawerBackdrop className="nav-drawer-backdrop" />
            <DrawerContent className="nav-drawer">
              <DrawerTitle className="visually-hidden">{t({ defaultMessage: 'Navigation' })}</DrawerTitle>
              <Sidebar {...sidebar} inDrawer />
            </DrawerContent>
          </Drawer>
          <Brand href={allHref} />
          <span className="topbar-context">{pageTitle ?? sidebar.column.title}</span>
        </header>
      ) : (
        <div className="shell-side">
          <Sidebar {...sidebar} />
        </div>
      )}
      <main className="shell-main" ref={mainRef} tabIndex={-1} aria-label={pageTitle ?? undefined}>
        <div className="shell-content">
          {wholeServer ? <UpdateNotice onUpdatesPage={segments[0] === 'settings' && segments[1] === 'updates'} /> : null}
          {content}
        </div>
      </main>
      <ChangePasswordDialog open={changingPassword} onOpenChange={setChangingPassword} />
    </div>
  )
}
