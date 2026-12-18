import { useMemo, useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'

import {
  useAIOverview,
  useBootstrap,
  useGitHub,
  useGitHubStats,
  useProjects,
  useSeries,
  useSessions,
  useSummary,
} from '@/api/queries'
import type { AIOverviewResponse, SummaryItem, TimelineItem } from '@/api/types'
import { byKey } from '@/lib/change'
import { fileName } from '@/lib/entities'
import { formatCount, formatDate, formatDurationCompact, formatPercent } from '@/lib/format'
import { currentInterval, rangeQuery, toApiParams } from '@/lib/interval'
import { useLanguage, useT, type MessageKey } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { Delta } from '@/components/ui/Delta'
import { ProjectHeader } from '@/components/ui/ProjectHeader'
import { RangePicker } from '@/components/ui/RangePicker'
import { EmptyState, ErrorState, LoadingRows, Skeleton } from '@/components/ui/State'
import { StatTile } from '@/components/ui/StatTile'
import { ActivityChart, ActivityShareLink } from '@/components/charts/ActivityChart'
import { DailyBars } from '@/components/charts/DailyBars'
import { RankedBars } from '@/components/charts/RankedBars'
import { Sparkline } from '@/components/charts/Sparkline'
import { AiBlock, type AIFigures } from '@/components/dashboard/AiBlock'
import { colorOf, formatPeriod, projectColors } from '@/components/dashboard/shared'
import { CommitRows } from '@/components/github/Rows'
import { CompactSessionList } from '@/pages/Sessions'

/** The url params that are filters rather than the range; the page sets the project itself. */
const RANGE_ONLY = ['interval', 'from', 'to']

function sumSeconds(items: SummaryItem[] | undefined): number {
  return (items ?? []).reduce((sum, item) => sum + item.seconds, 0)
}

/** AI statistics are kept per project, so the project's entry is all there is. */
function projectAi(ai: AIOverviewResponse | undefined, project: string, codedSeconds: number): AIFigures | undefined {
  if (!ai) return undefined
  const entry = ai.by_project.find((item) => item.project === project)
  return {
    lines: entry?.lines ?? { ai_added: 0, ai_removed: 0, human_added: 0, human_removed: 0 },
    tokens: entry?.tokens ?? { input: 0, cached_input: 0, output: 0, total: 0 },
    cost: entry?.cost ?? { input: 0, cached_input: 0, output: 0, total: 0, priced: false },
    prompts: entry?.prompt_count ?? 0,
    sessions: entry?.session_count ?? 0,
    agents: [],
    codedSeconds,
  }
}

function aiShare(figures: AIFigures | undefined): number | undefined {
  if (!figures) return undefined
  const changed = figures.lines.ai_added + figures.lines.human_added
  return changed > 0 ? figures.lines.ai_added / changed : undefined
}

/**
 * One project over the selected range: how much, how it developed, where the time
 * went (branches, files, languages) and how AI was involved. The dashboard with a
 * project filter stays available for the other filters.
 */
export function ProjectDetailPage() {
  const t = useT()
  const language = useLanguage()
  const { project = '' } = useParams()
  const [search] = useSearchParams()

  const rangeParams = useMemo(
    () => Object.fromEntries(Object.entries(toApiParams(search)).filter(([key]) => RANGE_ONLY.includes(key))),
    [search],
  )
  const params = useMemo(() => ({ ...rangeParams, project }), [rangeParams, project])

  const summaryQuery = useSummary(params)
  // Unfiltered: the share of all coding and the project's colour, which is its rank
  // in the range as on the dashboard.
  const allQuery = useSummary(rangeParams)
  const previousRange = summaryQuery.data?.previous ?? null
  const hasPrevious = previousRange !== null
  const previousParams = useMemo(
    (): Record<string, string> => (previousRange ? { from: previousRange.from, to: previousRange.to, project } : {}),
    [previousRange, project],
  )
  const previousQuery = useSummary(previousParams, hasPrevious)
  const previousAllParams = useMemo(
    (): Record<string, string> => (previousRange ? { from: previousRange.from, to: previousRange.to } : {}),
    [previousRange],
  )
  const aiQuery = useAIOverview(rangeParams)
  const previousAiQuery = useAIOverview(previousAllParams, hasPrevious)
  const seriesQuery = useSeries(params)
  // The search matches substrings; the exact name is picked from the result.
  const statsQuery = useProjects(1, 100, project)
  const { data: bootstrap } = useBootstrap()

  const summary = summaryQuery.data?.summary
  const previousSummary = hasPrevious ? previousQuery.data?.summary : undefined
  const total = sumSeconds(summary?.projects)
  const previousTotal = previousSummary ? sumSeconds(previousSummary.projects) : undefined
  const allTotal = sumSeconds(allQuery.data?.summary.projects)
  const stats = statsQuery.data?.items.find((item) => item.project === project)

  const color = colorOf(projectColors(allQuery.data?.summary.projects), project)
  const ai = projectAi(aiQuery.data, project, total)
  const previousAi = hasPrevious ? projectAi(previousAiQuery.data, project, previousTotal ?? 0) : undefined
  const hasAi = ai !== undefined && (ai.tokens.total > 0 || ai.lines.ai_added > 0 || ai.prompts > 0)
  const share = aiShare(ai)

  const series = seriesQuery.data
  // The bucket series in the shape of the stacked day chart, with this project only.
  const { values, timeline } = useMemo(() => {
    const values = series?.projects.find((item) => item.project === project)?.seconds ?? []
    const timeline: TimelineItem[] = (series?.buckets ?? []).map((date, index) => ({
      date,
      projects: values[index] ? [{ name: project, seconds: values[index] }] : [],
    }))
    return { values, timeline }
  }, [series, project])
  const timelineColors = useMemo(() => new Map([[project, color]]), [project, color])
  const bucket = series?.bucket ?? 'day'

  const interval = currentInterval(search)
  const rangeName = interval ? t(`range.${interval}` as MessageKey) : t('dashboard.customRange')
  const listUrl = `/projects${Object.keys(rangeQuery(search)).length ? `?${new URLSearchParams(rangeQuery(search))}` : ''}`

  if (summaryQuery.isError) {
    return (
      <ErrorState
        message={t('projects.detailLoadError', { error: (summaryQuery.error as Error).message })}
        onRetry={() => summaryQuery.refetch()}
      />
    )
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <Link to={listUrl} className="text-sm text-fg-muted transition-colors hover:text-fg">
          ← {t('projects.all')}
        </Link>
        <div className="ml-auto">
          <RangePicker periodStart={summary?.from} />
        </div>
      </div>

      <div className="flex items-start gap-3">
        <i aria-hidden="true" className="mt-2.5 h-3 w-3 shrink-0 rounded-full" style={{ backgroundColor: color }} />
        <div className="min-w-0 flex-1">
          {bootstrap ? (
            <ProjectHeader project={project} userId={bootstrap.user.id} seconds={total} link="dashboard" />
          ) : (
            <h2 className="truncate text-xl font-semibold text-fg">{project}</h2>
          )}
          {summary && (
            <p className="tabular mt-1 text-sm text-fg-subtle">
              {/* The series keeps the picked range; a filtered summary shrinks to its first and last heartbeat. */}
              {rangeName} · {formatPeriod(series?.from ?? summary.from, series?.to ?? summary.to, language)}
              {previousRange && (
                <> · {t('dashboard.comparedWith', { period: formatPeriod(previousRange.from, previousRange.to, language) })}</>
              )}
            </p>
          )}
        </div>
      </div>

      {summaryQuery.isPending || !summary ? (
        <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
          {Array.from({ length: 4 }, (_, i) => (
            <Skeleton key={i} className="h-[7.5rem]" />
          ))}
        </div>
      ) : (
        <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
          <StatTile
            label={t('kpi.coded')}
            value={formatDurationCompact(total)}
            emphasis
            delta={<Delta current={total} previous={previousTotal} />}
            note={t('kpi.heartbeats', { n: formatCount(summary.num_heartbeats) })}
            footer={
              values.length > 1 && total > 0 ? (
                <Sparkline values={values} label={t(`projects.trend.${bucket}` as MessageKey, { project })} />
              ) : undefined
            }
          />
          <StatTile
            label={t('projects.shareOfAll')}
            value={allTotal > 0 ? formatPercent(total / allTotal) : '—'}
            note={allQuery.data ? t('projects.shareOfAllNote', { total: formatDurationCompact(allTotal) }) : undefined}
          />
          <StatTile
            label={t('ai.share')}
            value={share !== undefined ? formatPercent(share) : '—'}
            delta={share !== undefined ? <Delta current={share} previous={aiShare(previousAi)} good="neutral" /> : undefined}
            note={t('ai.shareHint')}
          />
          <StatTile
            label={t('projects.lastSeen')}
            value={stats ? formatDate(stats.last, language) : '—'}
            small
            note={
              stats
                ? `${t('projects.firstSeen')} ${formatDate(stats.first, language)} · ${t('projects.allTimeNote', { time: formatDurationCompact(stats.seconds) })}`
                : undefined
            }
          />
        </div>
      )}

      {summary && total === 0 && (
        <Card>
          <EmptyState message={t('projects.noTime')} />
        </Card>
      )}

      {summary && total > 0 && (
        <>
          <Card title={t('projects.timeline')} meta={t(`projects.timelineMeta.${bucket}` as MessageKey)}>
            {seriesQuery.isPending ? (
              <LoadingRows rows={4} />
            ) : seriesQuery.isError ? (
              <ErrorState message={(seriesQuery.error as Error).message} onRetry={() => seriesQuery.refetch()} />
            ) : (
              <DailyBars items={timeline} colors={timelineColors} />
            )}
          </Card>

          {hasAi && ai && (
            <Card title={t('ai.title')}>
              <AiBlock current={ai} previous={previousAi} pricesConfigured={aiQuery.data?.prices_configured ?? true} />
            </Card>
          )}

          <div className="grid items-start gap-4 lg:grid-cols-2 2xl:grid-cols-3">
            <Card title={t('breakdown.branches')} meta={summary.branches.length > 0 ? t('breakdown.used', { n: summary.branches.length }) : undefined}>
              <RankedBars items={summary.branches} previous={previousSummary ? byKey(previousSummary.branches) : undefined} />
            </Card>
            <Card title={t('breakdown.files')} meta={t('projects.filesMeta')}>
              {/* Entity keys are absolute paths: the row shows the file name, the path is its tooltip. */}
              <RankedBars
                items={summary.entities}
                formatLabel={fileName}
                previous={previousSummary ? byKey(previousSummary.entities) : undefined}
              />
            </Card>
            <Card title={t('breakdown.languages')} meta={summary.languages.length > 0 ? t('breakdown.used', { n: summary.languages.length }) : undefined}>
              <RankedBars
                items={summary.languages}
                identityColors={summaryQuery.data?.language_colors}
                previous={previousSummary ? byKey(previousSummary.languages) : undefined}
              />
            </Card>
          </div>

          <ProjectSessions
            params={params}
            project={project}
            color={color}
            sessionsUrl={`/sessions?${new URLSearchParams({ ...rangeQuery(search), project })}`}
          />

          <ProjectCommits
            params={params}
            githubUrl={`/github?${new URLSearchParams({ ...rangeQuery(search), project })}`}
          />
        </>
      )}

      {bootstrap && (
        <Card
          title={t('dashboard.activity')}
          meta={t('dashboard.past12Months')}
          actions={<ActivityShareLink userId={bootstrap.user.id} project={project} />}
        >
          <ActivityChart userId={bootstrap.user.id} project={project} />
        </Card>
      )}
    </div>
  )
}

/** The newest sessions listed on the project page; the rest is one click away. */
const PROJECT_SESSIONS_SHOWN = 5

/**
 * The project's working sessions in the range: how many, how long in total, the
 * longest, and the newest few. The sessions api filters by the names the dashboard
 * shows, so a project renamed by an alias finds its sessions too.
 */
function ProjectSessions({
  params,
  project,
  color,
  sessionsUrl,
}: {
  params: Record<string, string>
  project: string
  color: string
  sessionsUrl: string
}) {
  const t = useT()
  const language = useLanguage()
  const query = useSessions(params, 1, PROJECT_SESSIONS_SHOWN)
  const data = query.data
  const colors = useMemo(() => new Map([[project, color]]), [project, color])
  const longest = data?.longest[0]

  return (
    <Card
      title={t('nav.sessions')}
      meta={t('projects.sessionsMeta')}
      actions={
        <Link to={sessionsUrl} className="text-xs whitespace-nowrap text-accent transition-colors hover:text-fg">
          {t('projects.sessionsOpen')}
        </Link>
      }
    >
      {query.isPending ? (
        <LoadingRows rows={3} />
      ) : query.isError ? (
        <ErrorState message={t('projects.sessionsError')} onRetry={() => query.refetch()} />
      ) : !data || data.total_sessions === 0 ? (
        <EmptyState message={t('sessions.empty')} />
      ) : (
        <div className="grid items-start gap-x-6 gap-y-4 lg:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
          <dl className="grid grid-cols-2 gap-x-4 gap-y-3">
            <SessionFigure label={t('sessions.kpi.count')} value={formatCount(data.total_sessions)} />
            <SessionFigure
              label={t('projects.sessionsTotal')}
              value={formatDurationCompact(data.total_seconds)}
            />
            <SessionFigure
              label={t('sessions.kpi.longest')}
              value={longest ? formatDurationCompact(longest.seconds) : '—'}
              note={longest ? formatDate(longest.start, language) : undefined}
            />
            <SessionFigure
              label={t('sessions.kpi.average')}
              value={formatDurationCompact(data.total_seconds / data.total_sessions)}
            />
          </dl>
          <div className="min-w-0">
            <h3 className="eyebrow mb-2">{t('projects.sessionsLatest')}</h3>
            <CompactSessionList sessions={data.items} colors={colors} withDay detail="branch" />
          </div>
        </div>
      )}
    </Card>
  )
}

/** Commits listed before the list folds. */
const PROJECT_COMMITS_SHOWN = 5

/**
 * The project's commits in the range with the coding time each one took, and the time
 * coded after the last one. Only there when GitHub is connected and a repo is linked
 * to this project; the stats api narrows everything to the repos of the project.
 */
function ProjectCommits({ params, githubUrl }: { params: Record<string, string>; githubUrl: string }) {
  const t = useT()
  const [expanded, setExpanded] = useState(false)
  const stateQuery = useGitHub()
  const state = stateQuery.data
  const ready = !!state?.enabled && state.connected && state.repos.length > 0
  const query = useGitHubStats(params, ready)
  const stats = query.data
  if (!ready || (stats && stats.repo_count === 0)) return null

  const totals = stats?.totals
  const commits = stats?.commits ?? []
  const folds = commits.length > PROJECT_COMMITS_SHOWN
  const shown = expanded || !folds ? commits : commits.slice(0, PROJECT_COMMITS_SHOWN)
  const linesKnown = !!totals && totals.commits_with_lines > 0

  return (
    <Card
      title={t('github.kpi.commits')}
      meta={t('projects.commitsMeta')}
      actions={
        <Link to={githubUrl} className="text-xs whitespace-nowrap text-accent transition-colors hover:text-fg">
          {t('projects.commitsOpen')}
        </Link>
      }
    >
      {query.isPending ? (
        <LoadingRows rows={3} />
      ) : query.isError || !stats || !totals ? (
        <ErrorState message={t('projects.commitsError')} onRetry={() => query.refetch()} />
      ) : (
        <div className="grid items-start gap-x-6 gap-y-4 lg:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
          <dl className="grid grid-cols-2 gap-x-4 gap-y-3">
            <SessionFigure label={t('github.kpi.commits')} value={formatCount(totals.commits)} />
            <SessionFigure
              label={t('github.kpi.lines')}
              value={linesKnown ? `+${formatCount(totals.additions)} −${formatCount(totals.deletions)}` : '—'}
              note={
                totals.commits > 0 && !linesKnown
                  ? t('github.kpi.linesNone')
                  : linesKnown && totals.commits_with_lines < totals.commits
                    ? t('github.kpi.linesPartial', { n: totals.commits_with_lines, total: totals.commits })
                    : undefined
              }
            />
            <SessionFigure
              label={t('github.kpi.timePerCommit')}
              value={totals.seconds_per_commit !== null ? formatDurationCompact(totals.seconds_per_commit) : '—'}
            />
            <SessionFigure label={t('github.kpi.uncommitted')} value={formatDurationCompact(totals.uncommitted_seconds)} />
          </dl>
          <div className="min-w-0">
            <h3 className="eyebrow mb-2">{t('github.commits.title')}</h3>
            {commits.length === 0 ? (
              <EmptyState message={t('github.commits.empty')} />
            ) : (
              <>
                <CommitRows commits={shown} showRepo={stats.repo_count > 1} />
                {folds && (
                  <button
                    type="button"
                    onClick={() => setExpanded((value) => !value)}
                    aria-expanded={expanded}
                    className="mt-2 text-xs text-fg-muted transition-colors hover:text-fg"
                  >
                    {expanded ? t('github.commits.showLess') : t('github.commits.showAll', { n: commits.length })}
                  </button>
                )}
              </>
            )}
          </div>
        </div>
      )}
    </Card>
  )
}

function SessionFigure({ label, value, note }: { label: string; value: string; note?: string }) {
  return (
    <div className="min-w-0">
      <dt className="eyebrow">{label}</dt>
      <dd className="tabular truncate text-xl font-extrabold text-fg">{value}</dd>
      {note && <dd className="truncate text-xs text-fg-subtle">{note}</dd>}
    </div>
  )
}
