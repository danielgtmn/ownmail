import {
  NavigationMenu,
  NavigationMenuItem,
  NavigationMenuLink,
  NavigationMenuList,
} from '@ui-sdk/react/navigation-menu'

export type PageTab = { id: string; label: string; href: string; count?: number }

// The sub-pages of a page, kept in the address (#/domains/example.com/dns), shown as tabs under its header.
export function PageTabs({ label, tabs, current }: { label: string; tabs: PageTab[]; current: string }) {
  return (
    <NavigationMenu aria-label={label} className="page-tabs">
      <NavigationMenuList>
        {tabs.map((tab) => (
          <NavigationMenuItem key={tab.id}>
            <NavigationMenuLink href={tab.href} current={tab.id === current}>
              {tab.label}
              {tab.count !== undefined ? <span className="page-tab-count">{tab.count}</span> : null}
            </NavigationMenuLink>
          </NavigationMenuItem>
        ))}
      </NavigationMenuList>
    </NavigationMenu>
  )
}
