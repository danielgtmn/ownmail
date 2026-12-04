import { Button } from '@ui-sdk/react/button'
import {
  createMenuController,
  Menu,
  MenuContent,
  MenuContextTrigger,
  MenuGroup,
  MenuGroupLabel,
  MenuItem,
  MenuItemIcon,
  MenuItemIndicator,
  MenuRadioGroup,
  MenuRadioItem,
  MenuSeparator,
  MenuTrigger,
} from '@ui-sdk/react/menu'
import {
  NavigationMenu,
  NavigationMenuItem,
  NavigationMenuLink,
  NavigationMenuLinkIcon,
  NavigationMenuList,
} from '@ui-sdk/react/navigation-menu'
import { useShortcut, useShortcutHint } from '@ui-sdk/react/shortcuts'
import { createTooltipController, Tooltip, TooltipContent, TooltipTrigger } from '@ui-sdk/react/tooltip'
import {
  Fragment,
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ReactElement,
  type ReactNode,
  type RefObject,
} from 'react'
import { STATUS_TEXT, type Family, type FamilyStatus } from '../../modules/mail/index.ts'
import type { NavRow } from '../../modules/types.ts'
import { ADD } from '../../shared/areas/index.ts'
import { hrefFor, hrefWithQuery } from '../../shared/routing/index.ts'
import { saveLanguage, useSession } from '../../shared/session/index.ts'
import {
  CopyIcon,
  copyText,
  KeyIcon,
  MailIcon,
  ShieldIcon,
  OverviewIcon,
  PanelCollapseIcon,
  PanelExpandIcon,
  PlusIcon,
  RecordsIcon,
  SignOutIcon,
} from '../../shared/ui/index.ts'
import { BrandMark } from '../Brand.tsx'
import { updatePrefs, useRailPrefs, withExpanded } from './railPrefs.ts'
import { accountInitials, ALL, familyHref, hueOf, initialsOf, type RailEntry } from './selection.ts'
import { isLocale, LOCALE_LABELS, LOCALES, t, useKeepLanguage, useLanguage } from '../../shared/i18n/index.ts'

type Tip = { title: string; detail?: string; shortcut?: string }

// A row of the column, with the number of an overview row loaded by the area itself.
export type ColumnRow = NavRow & { useCount?: () => number | null }

export type SidebarProps = {
  tile: string
  families: { family: Family; status: FamilyStatus }[]
  railEntries: RailEntry[]
  column: { title: string; summary: string; rows: ColumnRow[]; currentRow: string | null }
  allHref: string
  onChangePassword: () => void
  // A tile was followed: in the drawer, its column opens instead of the drawer closing.
  onTile?: () => void
  // The phone drawer always shows names next to the tiles.
  inDrawer?: boolean
}

const EXPAND_SHORTCUT = '['

// The shared tooltip keeps the payload it opened with, so the names toggle passes this marker and the
// content shows the toggle's current text: it changes on a click or the shortcut while the tooltip is open.
const NAMES_TOGGLE: Tip = { title: t({ defaultMessage: 'Show or hide names' }) }

function capitalize(text: string) {
  return text.charAt(0).toUpperCase() + text.slice(1)
}

function TipTrigger({
  tips,
  tip,
  render,
  children,
}: {
  tips: ReturnType<typeof createTooltipController<Tip>>
  tip: Tip
  render: ReactElement
  children: ReactNode
}) {
  return (
    <TooltipTrigger controller={tips} payload={tip} render={render}>
      {children}
    </TooltipTrigger>
  )
}

// Whether the domain list has more above or below what is shown, for the faded edges.
// `content` changes when the list's first child is replaced, so the observer follows it.
function useScrollEdges(ref: RefObject<HTMLDivElement | null>, content: unknown) {
  const [edges, setEdges] = useState({ above: false, below: false })
  const measure = useCallback(() => {
    const el = ref.current
    if (!el) return
    const above = el.scrollTop > 1
    const below = el.scrollTop + el.clientHeight < el.scrollHeight - 1
    setEdges((current) => (current.above === above && current.below === below ? current : { above, below }))
  }, [ref])
  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(el)
    if (el.firstElementChild) observer.observe(el.firstElementChild)
    return () => observer.disconnect()
  }, [ref, measure, content])
  return { edges, measure }
}

function TileLabel({ children }: { children: ReactNode }) {
  return (
    <span className="tile-label" aria-hidden="true">
      {children}
    </span>
  )
}

function FamilyFace({ domain, status }: { domain: string; status: FamilyStatus }) {
  return (
    <span className="tile-face" data-hue={hueOf(domain)}>
      <span aria-hidden="true">{initialsOf(domain)}</span>
      <span className="tile-dot" data-status={status} aria-hidden="true" />
    </span>
  )
}

function TileMenu({ family }: { family: Family }) {
  return (
    <>
      <MenuGroup>
        <MenuGroupLabel>{family.domain}</MenuGroupLabel>
        <MenuItem render={<a href={hrefWithQuery(['domains', family.domain], { new: 'mailbox' })} />}>
          <MenuItemIcon>
            <PlusIcon />
          </MenuItemIcon>
          {ADD.mailbox}
        </MenuItem>
        <MenuItem render={<a href={hrefFor('domains', family.domain, 'forwarding', 'new')} />}>
          <MenuItemIcon>
            <PlusIcon />
          </MenuItemIcon>
          {ADD.forwarding}
        </MenuItem>
        <MenuItem render={<a href={hrefFor('domains', family.domain, 'dns')} />}>
          <MenuItemIcon>
            <RecordsIcon />
          </MenuItemIcon>
          {t({ defaultMessage: 'Show the records' })}
        </MenuItem>
      </MenuGroup>
      <MenuSeparator />
      <MenuItem onSelect={() => void copyText(family.domain)}>
        <MenuItemIcon>
          <CopyIcon />
        </MenuItemIcon>
        {t({ defaultMessage: 'Copy domain' })}
      </MenuItem>
    </>
  )
}

function Rail({ tile, families, railEntries, allHref, onChangePassword, onTile, inDrawer = false }: SidebarProps) {
  const [tips] = useState(() => createTooltipController<Tip>())
  const [tileMenu] = useState(() => createMenuController<Family>())
  const { admin, signOut } = useSession()
  const { locale, setLocale } = useLanguage()
  // The language chosen in the account menu is also the one of the mails about problems.
  useKeepLanguage(inDrawer ? undefined : admin.language, saveLanguage)
  const prefs = useRailPrefs()
  const railId = useId()
  const expanded = inDrawer || prefs.expanded
  const toggle = useCallback(() => updatePrefs((current) => withExpanded(current, !current.expanded)), [])
  useShortcut(inDrawer ? null : EXPAND_SHORTCUT, toggle, { description: t({ defaultMessage: 'Show or hide names in the sidebar' }) })
  const hint = useShortcutHint(EXPAND_SHORTCUT)
  const namesTip: Tip = { title: expanded ? t({ defaultMessage: 'Hide names' }) : t({ defaultMessage: 'Show names' }), shortcut: hint.text }
  const scrollRef = useRef<HTMLDivElement>(null)
  const { edges, measure } = useScrollEdges(scrollRef, families.length > 0)
  // Keep the selected domain in view, e.g. after opening its page by its address.
  useEffect(() => {
    scrollRef.current?.querySelector('[data-current]')?.scrollIntoView({ block: 'nearest' })
  }, [tile, families.length])
  const selected = families.find(({ family }) => family.domain === tile)?.family
  // Domains are added by administrators of the whole server; the others add addresses to their domains.
  const addsDomains = admin.all_domains

  return (
    <div className="rail" id={railId} data-expanded={expanded ? '' : undefined}>
      {/* The phone shows the brand in its top bar, above the drawer. */}
      {inDrawer ? null : (
        <a className="rail-brand" href={allHref} aria-label={t({ defaultMessage: 'OwnMail, start page' })}>
          <span className="rail-brand-face">
            <BrandMark />
          </span>
          <span className="brand-name rail-brand-name" aria-hidden="true">
            {t({ defaultMessage: 'OwnMail' })}
          </span>
        </a>
      )}
      <div className="rail-top">
        <NavigationMenu aria-label={t({ defaultMessage: 'Overview' })} orientation="vertical" className="rail-nav">
          <NavigationMenuList>
            <NavigationMenuItem>
              <TipTrigger
                tips={tips}
                tip={{ title: t({ defaultMessage: 'All domains' }), detail: addsDomains ? t({ defaultMessage: 'Overview of the mail server' }) : t({ defaultMessage: 'Overview of your domains' }) }}
                render={
                  <NavigationMenuLink
                    href={allHref}
                    current={tile === ALL}
                    aria-label={t({ defaultMessage: 'All domains' })}
                    className="tile"
                    data-kind="all"
                    onClick={tile === ALL ? undefined : onTile}
                  />
                }
              >
                <span className="tile-face">
                  <OverviewIcon />
                </span>
                <TileLabel>{t({ defaultMessage: 'All domains' })}</TileLabel>
              </TipTrigger>
            </NavigationMenuItem>
          </NavigationMenuList>
        </NavigationMenu>

        {addsDomains || selected ? (
          <Menu>
            <TipTrigger
              tips={tips}
              tip={{
                title: t({ defaultMessage: 'Add' }),
                detail: !addsDomains && selected ? t({ defaultMessage: 'An address on {domain}' }, { domain: selected.domain }) : selected ? t({ defaultMessage: 'A domain, or an address on {domain}' }, { domain: selected.domain }) : t({ defaultMessage: 'A domain' }),
              }}
              render={
                <MenuTrigger
                  className="tile"
                  data-kind="add"
                  aria-label={addsDomains ? t({ defaultMessage: 'Add a domain, mailbox or forwarding' }) : t({ defaultMessage: 'Add a mailbox or forwarding' })}
                />
              }
            >
              <span className="tile-face">
                <PlusIcon />
              </span>
              <TileLabel>{t({ defaultMessage: 'Add' })}</TileLabel>
            </TipTrigger>
            <MenuContent side="right" align="start">
              {addsDomains ? <MenuItem render={<a href={hrefWithQuery(['domains'], { new: '1' })} />}>{ADD.domain}</MenuItem> : null}
              {selected ? (
                <>
                  {addsDomains ? <MenuSeparator /> : null}
                  <MenuGroup>
                    <MenuGroupLabel>{t({ defaultMessage: 'On {domain}', description: 'Menu group: things to add on a domain' }, { domain: selected.domain })}</MenuGroupLabel>
                    <MenuItem render={<a href={hrefWithQuery(['domains', selected.domain], { new: 'mailbox' })} />}>
                      {ADD.mailbox}
                    </MenuItem>
                    <MenuItem render={<a href={hrefFor('domains', selected.domain, 'forwarding', 'new')} />}>
                      {ADD.forwarding}
                    </MenuItem>
                  </MenuGroup>
                </>
              ) : null}
            </MenuContent>
          </Menu>
        ) : null}
      </div>

      <div
        ref={scrollRef}
        className="rail-scroll"
        data-more-above={edges.above ? '' : undefined}
        data-more-below={edges.below ? '' : undefined}
        onScroll={measure}
      >
        {families.length > 0 ? (
          <NavigationMenu aria-label={t({ defaultMessage: 'Domains' })} orientation="vertical" className="rail-nav">
            <NavigationMenuList>
              {families.map(({ family, status }) => (
                <NavigationMenuItem key={family.domain}>
                  <TipTrigger
                    tips={tips}
                    tip={{ title: family.domain, detail: capitalize(STATUS_TEXT[status]) }}
                    render={
                      <MenuContextTrigger
                        controller={tileMenu}
                        payload={family}
                        render={
                          <NavigationMenuLink
                            href={familyHref(family.domain)}
                            current={tile === family.domain}
                            aria-label={t({ defaultMessage: "{domain}, {status}" }, { domain: family.domain, status: STATUS_TEXT[status] })}
                            className="tile"
                            data-kind="family"
                            onClick={tile === family.domain ? undefined : onTile}
                            onKeyDown={(event) => {
                              // Browsers on macOS send no context menu event for these keys.
                              if (event.key === 'ContextMenu' || (event.shiftKey && event.key === 'F10')) {
                                event.preventDefault()
                                void tileMenu.open({ payload: family, anchor: event.currentTarget, focus: 'first' })
                              }
                            }}
                          />
                        }
                      />
                    }
                  >
                    <FamilyFace domain={family.domain} status={status} />
                    <TileLabel>{family.domain}</TileLabel>
                  </TipTrigger>
                </NavigationMenuItem>
              ))}
            </NavigationMenuList>
          </NavigationMenu>
        ) : null}
      </div>

      <Menu controller={tileMenu} onOpenChange={(open) => open && tips.close()}>
        <MenuContent<Family> side="right" align="start" className="tile-menu">
          {(state) => (state.payload ? <TileMenu family={state.payload} /> : null)}
        </MenuContent>
      </Menu>

      <div className="rail-bottom">
        <NavigationMenu aria-label={t({ defaultMessage: 'Server' })} orientation="vertical" className="rail-nav">
          <NavigationMenuList>
            {railEntries.map((entry) => (
              <NavigationMenuItem key={entry.key}>
                <TipTrigger
                  tips={tips}
                  tip={{ title: entry.label }}
                  render={
                    <NavigationMenuLink
                      href={entry.href}
                      current={entry.current}
                      aria-label={entry.label}
                      className="tile"
                      data-kind="entry"
                    />
                  }
                >
                  <span className="tile-face">
                    <entry.icon />
                  </span>
                  <TileLabel>{entry.label}</TileLabel>
                </TipTrigger>
              </NavigationMenuItem>
            ))}
          </NavigationMenuList>
        </NavigationMenu>

        <Menu>
          <TipTrigger
            tips={tips}
            tip={{ title: admin.email, detail: t({ defaultMessage: 'Account' }) }}
            render={<MenuTrigger className="tile" data-kind="account" aria-label={t({ defaultMessage: "Account of {email}" }, { email: admin.email })} />}
          >
            <span className="tile-face">
              <span aria-hidden="true">{accountInitials(admin.email)}</span>
            </span>
            <TileLabel>{admin.email}</TileLabel>
          </TipTrigger>
          <MenuContent side="right" align="end">
            <MenuGroup>
              <MenuGroupLabel>{admin.email}</MenuGroupLabel>
              <MenuItem onSelect={onChangePassword}>
                <MenuItemIcon>
                  <KeyIcon />
                </MenuItemIcon>
                {t({ defaultMessage: 'Change password' })}
              </MenuItem>
              <MenuItem render={<a href={hrefFor('admins', 'two-factor')} />}>
                <MenuItemIcon>
                  <ShieldIcon />
                </MenuItemIcon>
                {t({ defaultMessage: 'Two-factor sign-in' })}
              </MenuItem>
              <MenuItem render={<a href={hrefFor('admins', 'notices')} />}>
                <MenuItemIcon>
                  <MailIcon />
                </MenuItemIcon>
                {t({ defaultMessage: 'Mails about problems' })}
              </MenuItem>
            </MenuGroup>
            <MenuSeparator />
            <MenuRadioGroup name="language" value={locale} onValueChange={(value) => isLocale(value) && setLocale(value)}>
              <MenuGroupLabel>{t({ defaultMessage: 'Language' })}</MenuGroupLabel>
              {LOCALES.map((l) => (
                <MenuRadioItem key={l} value={l} lang={l}>
                  <MenuItemIndicator />
                  {LOCALE_LABELS[l]}
                </MenuRadioItem>
              ))}
            </MenuRadioGroup>
            <MenuSeparator />
            <MenuItem onSelect={signOut}>
              <MenuItemIcon>
                <SignOutIcon />
              </MenuItemIcon>
              {t({ defaultMessage: 'Sign out' })}
            </MenuItem>
          </MenuContent>
        </Menu>

        {inDrawer ? null : (
          <TipTrigger
            tips={tips}
            tip={NAMES_TOGGLE}
            render={
              <Button
                className="tile"
                data-kind="toggle"
                aria-expanded={expanded}
                aria-controls={railId}
                aria-keyshortcuts={hint.ariaKeyshortcuts}
                onClick={toggle}
              />
            }
          >
            <span className="tile-face">{expanded ? <PanelCollapseIcon /> : <PanelExpandIcon />}</span>
            <span className="tile-label">{expanded ? t({ defaultMessage: 'Hide names' }) : t({ defaultMessage: 'Show names' })}</span>
          </TipTrigger>
        )}
      </div>

      <Tooltip controller={tips}>
        <TooltipContent<Tip> side="right" sideOffset={10} className="rail-tip">
          {(state) => {
            const tip = state.payload === NAMES_TOGGLE ? namesTip : state.payload
            return tip ? (
              <>
                <span className="rail-tip-title">
                  {tip.title}
                  {tip.shortcut ? (
                    <kbd className="rail-tip-key" aria-hidden="true">
                      {tip.shortcut}
                    </kbd>
                  ) : null}
                </span>
                {tip.detail ? <span className="rail-tip-detail">{tip.detail}</span> : null}
              </>
            ) : null
          }}
        </TooltipContent>
      </Tooltip>
    </div>
  )
}

// The number after an overview row, loaded by its area.
function RowCount({ useCount }: { useCount: () => number | null }) {
  const count = useCount()
  return count === null ? null : <span className="nav-row-count">{count}</span>
}

function Row({ row, current }: { row: ColumnRow; current: boolean }) {
  return (
    <NavigationMenuItem>
      <NavigationMenuLink href={row.href} current={current} className="nav-row">
        <NavigationMenuLinkIcon>
          <row.icon />
        </NavigationMenuLinkIcon>
        <span className="nav-row-text">
          <span className="nav-row-label">{row.label}</span>
          {row.hint ? (
            <span className="nav-row-hint">
              <span className="visually-hidden">, </span>
              {row.hint}
            </span>
          ) : null}
        </span>
        {row.useCount ? <RowCount useCount={row.useCount} /> : null}
        {row.detail ? <span className="nav-row-count">{row.detail}</span> : null}
        {row.status ? (
          <>
            <span className="nav-row-dot" data-status={row.status} aria-hidden="true" />
            <span className="visually-hidden">, {row.statusText}</span>
          </>
        ) : null}
      </NavigationMenuLink>
    </NavigationMenuItem>
  )
}

function Column({ column }: SidebarProps) {
  const { admin } = useSession()
  // Rows without a section first, then each section under its heading, in the order they come.
  const sections: { name: string | null; rows: ColumnRow[] }[] = []
  for (const row of column.rows) {
    const name = row.section ?? null
    const last = sections[sections.length - 1]
    if (last && last.name === name) last.rows.push(row)
    else sections.push({ name, rows: [row] })
  }
  return (
    <div className="column">
      <header className="column-head">
        <h2 className="column-title">{column.title}</h2>
        <span className="column-summary">{column.summary}</span>
      </header>
      <div className="column-scroll">
        {sections.map((section, index) => {
          const label = section.name ? t({ defaultMessage: '{section} of {title}', description: 'Name of a list in the sidebar, like Mailboxes of example.org' }, { section: section.name, title: column.title }) : t({ defaultMessage: 'Pages of {title}' }, { title: column.title })
          return (
            <Fragment key={section.name ?? `pages-${index}`}>
              {section.name ? (
                <span className="column-section" aria-hidden="true">
                  {section.name}
                </span>
              ) : null}
              <NavigationMenu aria-label={label} orientation="vertical" className="column-nav">
                <NavigationMenuList>
                  {section.rows.map((row) => (
                    <Row key={row.key} row={row} current={column.currentRow === row.key} />
                  ))}
                </NavigationMenuList>
              </NavigationMenu>
            </Fragment>
          )
        })}
      </div>
      <footer className="column-status">
        <span className="column-status-dot" aria-hidden="true" />
        <span>{t({ defaultMessage: 'Signed in as {email}' }, { email: admin.email })}</span>
      </footer>
    </div>
  )
}

export function Sidebar(props: SidebarProps) {
  return (
    <div className="sidebar" data-in-drawer={props.inDrawer ? '' : undefined}>
      <Rail {...props} />
      <Column {...props} />
    </div>
  )
}
