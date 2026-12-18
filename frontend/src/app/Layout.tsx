import { useState } from 'react'
import { NavLink, Outlet } from 'react-router'
import clsx from 'clsx'

import { useBootstrap } from '@/api/queries'
import { appUrl } from '@/api/client'
import { serverConfig } from '@/lib/bootstrap'
import { ApiKeyButton } from '@/components/ui/ApiKeyButton'
import { CanoeLogo, Icon, type IconName } from '@/components/ui/Icon'
import { CommandPalette, SEARCH_SHORTCUT } from '@/components/ui/CommandPalette'
import { useT, type MessageKey } from '@/i18n'

type NavItem = {
  label: MessageKey
  icon: IconName
  /** A client-side route. */
  to?: string
  /** A server-rendered page: a real navigation. */
  href?: string
  enabled?: boolean
}

type NavGroup = { label: MessageKey; items: NavItem[] }

const RESOURCES = [
  { href: serverConfig.branding.footerUrl || 'https://github.com/niclas3332/kanutime', label: 'GitHub' },
  { href: 'https://wakatime.com', label: 'WakaTime' },
]

const GROUPS: NavGroup[] = [
  {
    label: 'nav.group.general',
    items: [
      { to: '/summary', label: 'nav.dashboard', icon: 'dashboard' },
      { to: '/projects', label: 'nav.projects', icon: 'projects' },
      { to: '/insights', label: 'nav.insights', icon: 'insights' },
      { to: '/goals', label: 'nav.goals', icon: 'goals' },
      { to: '/sessions', label: 'nav.sessions', icon: 'sessions' },
      { to: '/calendar', label: 'nav.calendar', icon: 'calendar' },
      { to: '/github', label: 'nav.github', icon: 'github' },
      {
        to: '/leaderboard',
        label: 'nav.leaderboard',
        icon: 'leaderboard',
        enabled: serverConfig.features.leaderboardEnabled,
      },
    ],
  },
  {
    label: 'nav.group.ai',
    items: [
      { to: '/ai', label: 'nav.ai', icon: 'ai' },
      { to: '/wrapped', label: 'nav.wrapped', icon: 'wrapped' },
    ],
  },
  {
    label: 'nav.group.account',
    items: [
      { to: '/settings', label: 'nav.settings', icon: 'settings' },
      { to: '/shareables', label: 'nav.shareables', icon: 'share' },
      // Setup and the api docs are still server-rendered, so those are real navigations.
      { href: appUrl('/setup'), label: 'nav.setup', icon: 'setup' },
      { href: appUrl('/swagger-ui/'), label: 'nav.apiDocs', icon: 'docs' },
    ],
  },
]

const itemClasses = 'flex items-center gap-2.5 rounded-control px-2 py-[7px] text-[13px] transition-colors'
const idleClasses = 'text-[#cfcbe0] hover:bg-ink-800 hover:text-fg'
// A filled background marks the current page - no accent bar, no inset shadow.
const activeClasses = 'bg-ink-750 font-bold text-white'
const headerButtonClasses =
  'rounded-control border border-ink-700 px-2.5 py-1.5 text-xs text-fg-muted transition-colors hover:border-ink-600 hover:text-fg'

export function Layout() {
  const t = useT()
  const { data } = useBootstrap()
  const user = data?.user
  // A guest only ever sees the public leaderboard (the server sends guests on every
  // other app path to the login page), so the private pages and the search are hidden.
  const guest = data === null
  const groups = guest
    ? [{ ...GROUPS[0], items: GROUPS[0].items.filter((item) => item.to === '/leaderboard') }]
    : GROUPS
  const [menuOpen, setMenuOpen] = useState(false)
  const [searchOpen, setSearchOpen] = useState(false)

  return (
    // The sidebar column carries the background, not the sticky aside itself -
    // otherwise the tint stops one screen down on a long page.
    <div className="min-h-screen lg:grid lg:grid-cols-[13rem_1fr] lg:bg-ink-900">
      {/*
        The border lives on the main column, not on the sidebar: the sidebar is
        h-screen so its own border would stop halfway down a long page.
      */}
      <aside
        className={clsx(
          'border-ink-700 bg-ink-900 lg:sticky lg:top-0 lg:flex lg:h-screen lg:flex-col lg:overflow-y-auto',
          menuOpen ? 'border-b' : 'border-b-0',
        )}
      >
        <div className="flex items-center gap-2 px-4 py-4 lg:px-5 lg:pt-5 lg:pb-4">
          <Brand />
          <button
            type="button"
            className="ml-auto flex items-center gap-1.5 rounded-control border border-ink-700 px-2 py-1 text-xs text-fg-muted lg:hidden"
            onClick={() => setMenuOpen((value) => !value)}
            aria-expanded={menuOpen}
          >
            <Icon name="menu" className="h-3.5 w-3.5" />
            {t('nav.menu')}
          </button>
        </div>

        <nav className={clsx('flex-1 px-3 pb-4 lg:flex lg:flex-col', menuOpen ? 'block' : 'hidden')}>
          {groups.map((group, index) => {
            const items = group.items.filter((item) => item.enabled !== false)
            if (items.length === 0) return null
            return (
              <div key={group.label}>
                {/* The first group needs no heading: it is where the app starts. */}
                {index > 0 && <p className="px-2 pt-4 pb-1.5 text-[11px] text-fg-subtle">{t(group.label)}</p>}
                <ul className="space-y-px">
                  {items.map((item) => (
                    <li key={item.label}>
                      {item.to ? (
                        <NavLink
                          to={item.to}
                          onClick={() => setMenuOpen(false)}
                          className={({ isActive }) => clsx(itemClasses, isActive ? activeClasses : idleClasses)}
                        >
                          <Icon name={item.icon} />
                          {t(item.label)}
                        </NavLink>
                      ) : (
                        <a href={item.href} className={clsx(itemClasses, idleClasses)}>
                          <Icon name={item.icon} />
                          {t(item.label)}
                        </a>
                      )}
                    </li>
                  ))}
                </ul>
              </div>
            )
          })}

          <ul className="mt-6 flex gap-3 border-t border-ink-700 px-2 pt-3 lg:mt-auto">
            {RESOURCES.map((item) => (
              <li key={item.href}>
                <a
                  href={item.href}
                  target="_blank"
                  rel="noreferrer noopener"
                  className="text-xs text-fg-subtle transition-colors hover:text-fg-muted"
                >
                  {item.label}
                </a>
              </li>
            ))}
          </ul>
        </nav>
      </aside>

      <div className="min-w-0 bg-ink-950 lg:border-l lg:border-ink-700">
        <header className="flex items-center gap-3 border-b border-ink-700 px-4 py-3 lg:px-7">
          {!guest && (
            <button
              type="button"
              onClick={() => setSearchOpen(true)}
              aria-haspopup="dialog"
              aria-label={`${t('search.open')} (${SEARCH_SHORTCUT})`}
              className="flex min-w-0 items-center gap-2 rounded-control border border-ink-700 px-2.5 py-1.5 text-xs text-fg-muted transition-colors hover:border-ink-600 hover:text-fg sm:w-64"
            >
              <Icon name="search" className="h-3.5 w-3.5 shrink-0" />
              <span className="hidden sm:inline">{t('search.open')}</span>
              <kbd className="ml-auto hidden rounded border border-ink-700 px-1 text-[10px] text-fg-subtle sm:inline">
                {SEARCH_SHORTCUT}
              </kbd>
            </button>
          )}
          <div className="ml-auto flex items-center gap-2">
            {user && <ApiKeyButton apiKey={user.api_key} />}
            {user && (
              <span className="hidden text-xs text-fg-muted sm:block" title={user.email}>
                {user.id}
              </span>
            )}
            {guest ? (
              <>
                {serverConfig.features.allowSignup && (
                  <a href={appUrl('/signup')} className={headerButtonClasses}>
                    {t('header.signup')}
                  </a>
                )}
                <a href={appUrl('/login')} className={headerButtonClasses}>
                  {t('header.login')}
                </a>
              </>
            ) : (
              <form method="post" action={appUrl('/logout')}>
                <button type="submit" className={headerButtonClasses}>
                  {t('header.logout')}
                </button>
              </form>
            )}
          </div>
        </header>

        <main className="mx-auto max-w-[100rem] px-4 py-6 lg:px-7">
          <Outlet />
        </main>

        {/*
          The footer states what this instance is, not what it runs on: version and
          database are operator facts that belong in logs, not under every page.
        */}
        <footer className="mx-auto max-w-[100rem] px-4 pb-8 text-[11px] text-fg-subtle lg:px-7">
          {serverConfig.branding.footerUrl ? (
            <a
              href={serverConfig.branding.footerUrl}
              target="_blank"
              rel="noreferrer noopener"
              className="transition-colors hover:text-fg-muted"
            >
              {serverConfig.branding.footerText}
            </a>
          ) : (
            serverConfig.branding.footerText
          )}
        </footer>
      </div>

      {!guest && <CommandPalette groups={GROUPS} open={searchOpen} onOpenChange={setSearchOpen} />}
    </div>
  )
}

/**
 * Instance mark and name, both admin-configurable. Without a configured logo the
 * KanuTime canoe is drawn.
 *
 * A configured logo is an <img> rather than inlined markup: it is an admin-supplied
 * source (url or data uri), and an image element cannot execute what it loads.
 */
function Brand() {
  const { instanceName, logoUrl } = serverConfig.branding

  return (
    <span className="flex min-w-0 items-center gap-2.5">
      {logoUrl ? (
        <img src={logoUrl} alt="" className="h-6 w-6 shrink-0 object-contain" />
      ) : (
        <CanoeLogo className="h-6 w-6 shrink-0" />
      )}
      <span className="truncate text-[17px] font-extrabold tracking-tight text-fg">{instanceName}</span>
    </span>
  )
}
