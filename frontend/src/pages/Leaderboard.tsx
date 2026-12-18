import { Link, useSearchParams } from 'react-router'
import clsx from 'clsx'

import { useBootstrap, useLeaderboard } from '@/api/queries'
import { formatDurationCompact } from '@/lib/format'
import { useT, type MessageKey } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { EmptyState, ErrorState, LoadingRows } from '@/components/ui/State'

/** Medal tints for the first three places, matching the legacy page. */
const RANK_TINT = ['text-[#e0b64a]', 'text-[#b8c1cc]', 'text-[#c07d50]']

/**
 * The server names the leaderboard's interval in English (models/interval.go). The
 * known names are translated here; anything else is shown as sent.
 */
const INTERVAL_KEYS: Record<string, MessageKey> = {
  Today: 'range.today',
  Yesterday: 'range.yesterday',
  'This Week': 'range.week',
  'This Month': 'range.month',
  'This Year': 'range.year',
  'Last 7 Days': 'range.last_7_days',
  'Last 30 Days': 'range.last_30_days',
  'Last 6 Months': 'range.last_6_months',
  'Last 12 Months': 'range.last_12_months',
  'All Time': 'range.any',
  'Last 24 Hours': 'leaderboard.interval.last24Hours',
  'Last Week': 'leaderboard.interval.lastWeek',
  'Last Month': 'leaderboard.interval.lastMonth',
  'Last 14 Days': 'leaderboard.interval.last14Days',
  'Last 7 Days from Yesterday': 'leaderboard.interval.last7DaysFromYesterday',
}

export function LeaderboardPage() {
  const [search, setSearch] = useSearchParams()
  const t = useT()
  const by = search.get('by') ?? ''
  const key = search.get('key') ?? ''

  const query = useLeaderboard(by, key)
  // Guests cannot open the settings, so the empty state offers them no link there.
  const guest = useBootstrap().data === null

  function setParam(name: string, value: string) {
    const next = new URLSearchParams(search)
    if (value) next.set(name, value)
    else next.delete(name)
    if (name === 'by') next.delete('key')
    setSearch(next)
  }

  const intervalLabel = query.data?.interval_label
  const intervalKey = intervalLabel ? INTERVAL_KEYS[intervalLabel] : undefined
  const max = query.data?.items.reduce((widest, item) => Math.max(widest, item.seconds), 0) ?? 0

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end gap-3">
        <div className="min-w-0">
          <h1 className="text-3xl font-extrabold tracking-tight text-fg">{t('nav.leaderboard')}</h1>
          {intervalLabel && (
            <p className="mt-1 text-sm text-fg-subtle">
              {t('leaderboard.interval', { interval: intervalKey ? t(intervalKey) : intervalLabel })}
            </p>
          )}
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <div className="flex rounded-control border border-ink-700 bg-ink-850 p-1" role="group" aria-label={t('leaderboard.ranking')}>
          {[
            { value: '', label: t('leaderboard.total') },
            { value: 'language', label: t('leaderboard.byLanguage') },
          ].map((tab) => (
            <button
              key={tab.value}
              type="button"
              aria-pressed={by === tab.value}
              onClick={() => setParam('by', tab.value)}
              className={clsx(
                'rounded-[0.4rem] px-3 py-1 text-sm transition-colors',
                by === tab.value ? 'bg-ink-750 font-semibold text-fg' : 'text-fg-muted hover:text-fg',
              )}
            >
              {tab.label}
            </button>
          ))}
        </div>

        {by === 'language' &&
          query.data?.top_keys.map((topKey) => (
            <button
              key={topKey}
              type="button"
              aria-pressed={topKey.toLowerCase() === query.data!.key.toLowerCase()}
              onClick={() => setParam('key', topKey)}
              className={clsx(
                'rounded-full border px-2.5 py-1 text-xs transition-colors',
                topKey.toLowerCase() === query.data!.key.toLowerCase()
                  ? 'border-accent/50 bg-accent-soft text-fg'
                  : 'border-ink-700 text-fg-muted hover:border-ink-600 hover:text-fg',
              )}
            >
              {topKey}
            </button>
          ))}
      </div>

      <Card>
        {query.isPending ? (
          <LoadingRows rows={8} />
        ) : query.isError ? (
          <ErrorState
            message={t('leaderboard.loadError', { error: (query.error as Error).message })}
            onRetry={() => query.refetch()}
          />
        ) : query.data!.items.length === 0 ? (
          <EmptyState
            message={t('leaderboard.empty')}
            action={
              guest ? undefined : (
                <Link
                  to="/settings?tab=permissions"
                  className="rounded-control border border-ink-700 px-3 py-1.5 text-sm text-fg transition-colors hover:border-ink-600"
                >
                  {t('leaderboard.openPermissions')}
                </Link>
              )
            }
          />
        ) : (
          <ol className="space-y-1">
            {query.data!.items.map((item) => (
              <li
                key={`${item.user_id}-${item.key ?? ''}`}
                className={clsx(
                  'rounded-control px-2 py-2',
                  item.is_me ? 'bg-accent-soft' : 'hover:bg-ink-800',
                )}
              >
                <div className="flex items-center gap-3">
                  <span
                    className={clsx(
                      'tabular w-8 shrink-0 text-right text-sm font-bold',
                      RANK_TINT[item.rank - 1] ?? 'text-fg-subtle',
                    )}
                  >
                    {item.rank}
                  </span>
                  <span className="min-w-0 truncate text-sm text-fg">
                    {item.user_id}
                    {item.is_me && <span className="ml-2 text-xs font-semibold text-accent">{t('leaderboard.you')}</span>}
                  </span>
                  {item.languages && item.languages.length > 0 && (
                    <span className="hidden min-w-0 truncate text-xs text-fg-subtle sm:block">
                      {item.languages.slice(0, 3).join(' · ')}
                    </span>
                  )}
                  <span className="tabular ml-auto shrink-0 text-sm font-semibold text-fg">
                    {formatDurationCompact(item.seconds)}
                  </span>
                </div>
                <div className="mt-1.5 ml-11 h-[3px] overflow-hidden rounded-full bg-ink-800" aria-hidden="true">
                  <div
                    className="h-full rounded-full bg-accent"
                    style={{ width: `${max > 0 ? Math.max((item.seconds / max) * 100, 1.5) : 0}%` }}
                  />
                </div>
              </li>
            ))}
          </ol>
        )}
      </Card>
    </div>
  )
}
