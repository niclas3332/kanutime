import { useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router'

import { useGitHub, useGitHubStats } from '@/api/queries'
import type { GitHubState, GitHubStats } from '@/api/types'
import { toApiParams } from '@/lib/interval'
import { useLanguage, useT } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { Button } from '@/components/ui/Form'
import { RangePicker } from '@/components/ui/RangePicker'
import { EmptyState, ErrorState, LoadingRows, Skeleton } from '@/components/ui/State'
import { CommitChart } from '@/components/github/CommitChart'
import { GitHubTiles } from '@/components/github/GitHubTiles'
import { CommitRows, ProjectTimeRows, PullRequestRows } from '@/components/github/Rows'

const GITHUB_SETTINGS_LINK = '/settings?tab=github'
const COMMITS_SHOWN = 15

function SettingsLink() {
  const t = useT()
  return (
    <Link
      to={GITHUB_SETTINGS_LINK}
      className="rounded-control bg-accent px-3 py-1.5 text-sm font-medium text-on-accent transition hover:brightness-110"
    >
      {t('github.toSettings')}
    </Link>
  )
}

/** "Connected as … · last sync …", or what is wrong with the connection. */
function ConnectionLine({ state }: { state: GitHubState }) {
  const t = useT()
  const language = useLanguage()
  const broken = state.status === 'token_invalid' || state.status === 'token_unreadable'
  return (
    <p className="mt-1 text-sm text-fg-subtle">
      {t('github.connectedAs', { login: state.login })} ·{' '}
      {state.last_sync_at
        ? t('github.lastSync', {
            time: new Date(state.last_sync_at).toLocaleString(language, {
              day: 'numeric',
              month: 'short',
              hour: '2-digit',
              minute: '2-digit',
            }),
          })
        : t('github.neverSynced')}
      {broken && (
        <>
          {' · '}
          <Link to={GITHUB_SETTINGS_LINK} className="text-danger hover:text-fg">
            {t('github.page.reconnect')}
          </Link>
        </>
      )}
    </p>
  )
}

export function GitHubPage() {
  const t = useT()
  const [search] = useSearchParams()
  const params = useMemo(() => toApiParams(search), [search])
  const stateQuery = useGitHub()
  const state = stateQuery.data
  const ready = !!state?.enabled && state.connected && state.repos.length > 0
  const statsQuery = useGitHubStats(params, ready)

  let body
  if (stateQuery.isPending) {
    body = <LoadingRows rows={6} />
  } else if (stateQuery.isError || !state) {
    body = <ErrorState message={t('github.loadError')} onRetry={() => stateQuery.refetch()} />
  } else if (!state.enabled) {
    body = (
      <Card>
        <EmptyState message={t('github.page.disabled')} action={<SettingsLink />} />
      </Card>
    )
  } else if (!state.connected) {
    body = (
      <Card>
        <EmptyState message={t('github.page.notConnected')} action={<SettingsLink />} />
      </Card>
    )
  } else if (state.repos.length === 0) {
    body = (
      <Card>
        <EmptyState message={t('github.page.noRepos')} action={<SettingsLink />} />
      </Card>
    )
  } else if (statsQuery.isError) {
    body = <ErrorState message={t('github.loadError')} onRetry={() => statsQuery.refetch()} />
  } else {
    body = <StatsView stats={statsQuery.data} neverSynced={!state.last_sync_at} />
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end gap-3">
        <div className="min-w-0">
          <h1 className="text-3xl font-extrabold tracking-tight text-fg">{t('github.title')}</h1>
          {state?.enabled && state.connected && <ConnectionLine state={state} />}
        </div>
        {ready && (
          <div className="ml-auto">
            <RangePicker periodStart={statsQuery.data?.from} />
          </div>
        )}
      </div>
      {body}
    </div>
  )
}

function StatsView({ stats, neverSynced }: { stats: GitHubStats | undefined; neverSynced: boolean }) {
  const t = useT()
  const [allCommits, setAllCommits] = useState(false)

  if (!stats) {
    return (
      <div className="space-y-4">
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-5">
          {Array.from({ length: 5 }, (_, i) => (
            <Skeleton key={i} className="h-[6.5rem]" />
          ))}
        </div>
        <Skeleton className="h-64" />
      </div>
    )
  }

  const commits = allCommits ? stats.commits : stats.commits.slice(0, COMMITS_SHOWN)

  return (
    <div className="space-y-4">
      {neverSynced && (
        <p className="rounded-lg border border-ink-700 bg-ink-850 px-4 py-3 text-xs text-fg-muted">{t('github.page.syncing')}</p>
      )}

      <GitHubTiles stats={stats} />

      <Card title={t('github.chart.title')} meta={t('github.chart.meta')}>
        <CommitChart days={stats.daily} />
      </Card>

      <div className="grid items-start gap-4 xl:grid-cols-2">
        <Card
          title={t('github.commits.title')}
          meta={t('github.commits.meta')}
          actions={
            stats.commits.length > COMMITS_SHOWN ? (
              <Button className="px-2 py-1 text-xs whitespace-nowrap" onClick={() => setAllCommits(!allCommits)}>
                {allCommits ? t('github.commits.showLess') : t('github.commits.showAll', { n: stats.commits.length })}
              </Button>
            ) : undefined
          }
        >
          {commits.length > 0 ? <CommitRows commits={commits} /> : <EmptyState message={t('github.commits.empty')} />}
        </Card>

        <Card
          title={t('github.pulls.title')}
          meta={stats.totals.pull_requests_open > 0 ? t('github.kpi.openNow', { n: stats.totals.pull_requests_open }) : undefined}
        >
          {stats.pull_requests.length > 0 ? (
            <PullRequestRows pulls={stats.pull_requests} />
          ) : (
            <EmptyState message={t('github.pulls.empty')} />
          )}
        </Card>
      </div>

      <div className="grid items-start gap-4 xl:grid-cols-2">
        <Card title={t('github.uncommitted.title')} meta={t('github.uncommitted.meta')}>
          {stats.uncommitted.length > 0 ? (
            <>
              <ProjectTimeRows items={stats.uncommitted} showLastCommit />
              <p className="mt-3 text-xs text-fg-subtle">{t('github.uncommitted.note')}</p>
            </>
          ) : (
            <EmptyState message={t('github.uncommitted.empty')} />
          )}
        </Card>
        <Card title={t('github.unlinked.title')} meta={t('github.unlinked.meta')}>
          {stats.unlinked.length > 0 ? (
            <ProjectTimeRows items={stats.unlinked} />
          ) : (
            <EmptyState message={t('github.unlinked.empty')} />
          )}
        </Card>
      </div>
    </div>
  )
}
