import { useSearchParams } from 'react-router'
import clsx from 'clsx'

import { useSettings } from '@/api/settings'
import { serverConfig } from '@/lib/bootstrap'
import { useT, type MessageKey } from '@/i18n'
import { ErrorState, LoadingRows } from '@/components/ui/State'
import { Card } from '@/components/ui/Card'
import { AccountTab } from '@/features/settings/AccountTab'
import { DataTab } from '@/features/settings/DataTab'
import { PermissionsTab } from '@/features/settings/PermissionsTab'
import { IntegrationsTab } from '@/features/settings/IntegrationsTab'
import { ApiKeysTab } from '@/features/settings/ApiKeysTab'
import { SubscriptionTab } from '@/features/settings/SubscriptionTab'
import { DangerZoneTab } from '@/features/settings/DangerZoneTab'
import { AdminTab } from '@/features/settings/AdminTab'
import { GitHubTab } from '@/features/settings/GitHubTab'

type TabId = 'account' | 'data' | 'permissions' | 'integrations' | 'github' | 'api-keys' | 'subscription' | 'admin' | 'danger'

const TABS: { id: TabId; label: string }[] = [
  { id: 'account', label: 'Account' },
  { id: 'data', label: 'Data' },
  { id: 'permissions', label: 'Permissions' },
  { id: 'integrations', label: 'Integrations' },
  { id: 'github', label: 'GitHub' },
  { id: 'api-keys', label: 'API keys' },
  { id: 'subscription', label: 'Subscription' },
  { id: 'admin', label: 'Admin' },
  { id: 'danger', label: 'Danger zone' },
]

/**
 * Translated tab names. A tab without an entry shows its `label` as written, so a new
 * tab works before it has its own message key.
 */
const TAB_KEYS: Partial<Record<TabId, MessageKey>> = {
  account: 'settings.tab.account',
  data: 'settings.tab.data',
  permissions: 'settings.tab.permissions',
  integrations: 'settings.tab.integrations',
  'api-keys': 'settings.tab.apiKeys',
  subscription: 'settings.tab.subscription',
  admin: 'settings.tab.admin',
  danger: 'settings.tab.danger',
}

/**
 * Fragments the server-rendered settings page used for its tabs.
 *
 * Links built against it still exist - the Stripe return url, the leaderboard's opt-in
 * hint, the old menu. A fragment never reaches the server, so the redirect that sends
 * /settings here cannot translate it; this is where those links keep working. Two of
 * them were spelled differently from the tab ids, which is why this is a map and not a
 * pass-through.
 */
const LEGACY_HASH_TABS: Record<string, TabId> = {
  account: 'account',
  data: 'data',
  permissions: 'permissions',
  integrations: 'integrations',
  api_keys: 'api-keys',
  subscription: 'subscription',
  danger_zone: 'danger',
}

function tabFromLegacyHash(): TabId | null {
  if (typeof window === 'undefined') return null
  return LEGACY_HASH_TABS[window.location.hash.replace('#', '')] ?? null
}

export function SettingsPage() {
  const [search, setSearch] = useSearchParams()
  const settingsQuery = useSettings()
  const t = useT()

  const data = settingsQuery.data
  const isAdmin = data?.user.is_admin ?? false

  const tabs = TABS.filter((tab) => {
    if (tab.id === 'subscription') return serverConfig.features.subscriptionsEnabled
    if (tab.id === 'admin') return isAdmin
    return true
  })

  const requested = (search.get('tab') ?? tabFromLegacyHash()) as TabId | null
  const active: TabId = tabs.some((tab) => tab.id === requested) ? requested! : 'account'

  function selectTab(id: TabId) {
    const next = new URLSearchParams(search)
    next.set('tab', id)
    setSearch(next, { replace: true })
  }

  if (settingsQuery.isError) {
    return (
      <ErrorState
        message={t('settings.loadError', { error: (settingsQuery.error as Error).message })}
        onRetry={() => settingsQuery.refetch()}
      />
    )
  }

  return (
    <div className="max-w-5xl space-y-4">
      <h1 className="text-3xl font-extrabold tracking-tight text-fg">{t('nav.settings')}</h1>

      {/*
        Tabs scroll horizontally rather than wrapping: a wrapped tab bar changes height
        as the window narrows and pushes the content around while reading.
      */}
      <nav className="-mx-1 overflow-x-auto px-1 pb-1" aria-label={t('nav.settings')}>
        <ul className="flex w-max min-w-full gap-1 rounded-control border border-ink-700 bg-ink-850 p-1">
          {tabs.map((tab) => {
            const key = TAB_KEYS[tab.id]
            return (
              <li key={tab.id}>
                <button
                  type="button"
                  onClick={() => selectTab(tab.id)}
                  aria-current={active === tab.id ? 'page' : undefined}
                  className={clsx(
                    'block rounded-[0.4rem] px-3 py-1.5 text-sm whitespace-nowrap transition-colors',
                    active === tab.id ? 'bg-ink-750 font-semibold' : 'hover:bg-ink-800',
                    tab.id === 'danger'
                      ? 'text-danger'
                      : active === tab.id
                        ? 'text-fg'
                        : 'text-fg-muted hover:text-fg',
                  )}
                >
                  {key ? t(key) : tab.label}
                </button>
              </li>
            )
          })}
        </ul>
      </nav>

      {settingsQuery.isPending || !data ? (
        <Card>
          <LoadingRows rows={8} />
        </Card>
      ) : (
        <div className="space-y-4">
          {active === 'account' && <AccountTab settings={data} />}
          {active === 'data' && <DataTab settings={data} />}
          {active === 'permissions' && <PermissionsTab settings={data} />}
          {active === 'integrations' && <IntegrationsTab settings={data} />}
          {active === 'github' && <GitHubTab />}
          {active === 'api-keys' && <ApiKeysTab settings={data} />}
          {active === 'subscription' && <SubscriptionTab settings={data} />}
          {active === 'admin' && <AdminTab />}
          {active === 'danger' && <DangerZoneTab settings={data} />}
        </div>
      )}
    </div>
  )
}
