import { Link } from 'react-router'

import { useGitHub, useGitHubStats } from '@/api/queries'
import { useT } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { EmptyState, Skeleton } from '@/components/ui/State'
import { GitHubTiles } from '@/components/github/GitHubTiles'
import { CommitRows, ProjectTimeRows } from '@/components/github/Rows'

const RECENT_COMMITS = 5
const UNCOMMITTED_SHOWN = 4

/**
 * The dashboard's GitHub block. It only appears once GitHub is connected and at
 * least one repo is picked; until then the dashboard does not mention GitHub at all.
 * params are the dashboard's own range and filter parameters.
 */
export function GitHubBlock({ params }: { params: Record<string, string> }) {
  const t = useT()
  const stateQuery = useGitHub()
  const state = stateQuery.data
  const ready = !!state?.enabled && state.connected && state.repos.length > 0
  const statsQuery = useGitHubStats(params, ready)
  if (!state || !ready) return null

  const stats = statsQuery.data
  const query = new URLSearchParams(
    Object.entries(params).filter(([key]) => ['interval', 'from', 'to', 'start', 'project'].includes(key)),
  ).toString()

  return (
    <section aria-label={t('github.title')}>
      <div className="mb-2 flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <h2 className="text-sm font-bold text-fg">{t('github.title')}</h2>
        <span className="eyebrow">{t('github.connectedAs', { login: state.login })}</span>
        <Link to={`/github${query ? `?${query}` : ''}`} className="ml-auto text-xs text-accent hover:text-fg">
          {t('github.dashboard.open')}
        </Link>
      </div>

      {statsQuery.isError ? (
        <p className="text-sm text-danger">{t('github.loadError')}</p>
      ) : !stats ? (
        <Skeleton className="h-[6.5rem]" />
      ) : (
        <div className="space-y-4">
          <GitHubTiles stats={stats} />
          <div className="grid items-start gap-4 xl:grid-cols-2">
            <Card title={t('github.commits.recent')} meta={t('github.commits.meta')}>
              {stats.commits.length > 0 ? (
                <CommitRows commits={stats.commits.slice(0, RECENT_COMMITS)} />
              ) : (
                <EmptyState message={t('github.commits.empty')} />
              )}
            </Card>
            <Card title={t('github.uncommitted.title')} meta={t('github.uncommitted.meta')}>
              {stats.uncommitted.length > 0 ? (
                <ProjectTimeRows items={stats.uncommitted.slice(0, UNCOMMITTED_SHOWN)} showLastCommit />
              ) : (
                <EmptyState message={t('github.uncommitted.empty')} />
              )}
            </Card>
          </div>
        </div>
      )}
    </section>
  )
}
