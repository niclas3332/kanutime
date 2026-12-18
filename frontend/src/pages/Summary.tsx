import { useMemo } from 'react'
import { Link, useSearchParams } from 'react-router'

import {
  useAIOverview,
  useBlocks,
  useBootstrap,
  useGoals,
  useHourly,
  useInsights,
  useProjects,
  useSummary,
  useTimeline,
} from '@/api/queries'
import type { AIOverviewResponse, SummaryItem } from '@/api/types'
import { appUrl } from '@/api/client'
import { byKey } from '@/lib/change'
import { colorFor } from '@/lib/colors'
import { formatCost, formatCount, formatDurationCompact, formatTime, formatTokens, isZeroTime } from '@/lib/format'
import { activeFilters, currentInterval, toApiParams } from '@/lib/interval'
import { Card } from '@/components/ui/Card'
import { EmptyState, ErrorState, LoadingRows, Skeleton } from '@/components/ui/State'
import { FilterBar } from '@/components/ui/FilterBar'
import { RangePicker } from '@/components/ui/RangePicker'
import { useLanguage, useT, type MessageKey } from '@/i18n'
import { StatTile } from '@/components/ui/StatTile'
import { Delta } from '@/components/ui/Delta'
import { ProjectHeader } from '@/components/ui/ProjectHeader'
import { RankedBars } from '@/components/charts/RankedBars'
import { DayStrip } from '@/components/charts/DayStrip'
import { DailyBars } from '@/components/charts/DailyBars'
import { Sparkline } from '@/components/charts/Sparkline'
import { ActivityChart, ActivityShareLink } from '@/components/charts/ActivityChart'
import { fileName } from '@/lib/entities'
import { formatPeriod, ProjectLegend, projectColors } from '@/components/dashboard/shared'
import { StandOut } from '@/components/dashboard/StandOut'
import { TodayTimeline } from '@/components/dashboard/TodayTimeline'
import { AiBlock, type AIFigures } from '@/components/dashboard/AiBlock'
import { ProjectCards } from '@/components/dashboard/ProjectCards'
import { GitHubBlock } from '@/components/dashboard/GitHubBlock'

const RANGE_PARAMS = ['interval', 'from', 'to', 'start']

function sumSeconds(items: SummaryItem[] | undefined): number {
  return (items ?? []).reduce((sum, item) => sum + item.seconds, 0)
}

/**
 * The AI figures of one period. AI statistics are kept per project, not per
 * language or editor, so a project filter narrows them and other filters do not.
 */
function aiFigures(ai: AIOverviewResponse | undefined, project: string, codedSeconds: number): AIFigures | undefined {
  if (!ai) return undefined
  if (project) {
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
  return {
    lines: ai.totals.lines,
    tokens: ai.totals.tokens,
    cost: ai.totals.cost,
    prompts: ai.totals.prompt_count,
    sessions: ai.totals.session_count,
    agents: ai.by_agent,
    codedSeconds,
  }
}

function greetingKey(): MessageKey {
  const hour = new Date().getHours()
  if (hour < 5) return 'dashboard.greeting.night'
  if (hour < 12) return 'dashboard.greeting.morning'
  if (hour < 18) return 'dashboard.greeting.afternoon'
  return 'dashboard.greeting.evening'
}

export function SummaryPage() {
  const [search, setSearch] = useSearchParams()
  const params = useMemo(() => toApiParams(search), [search])
  const filterParams = useMemo(
    () => Object.fromEntries(Object.entries(params).filter(([key]) => !RANGE_PARAMS.includes(key))),
    [params],
  )
  const t = useT()
  const language = useLanguage()

  const summaryQuery = useSummary(params)
  const previousRange = summaryQuery.data?.previous ?? null
  const previousParams = useMemo(
    () => (previousRange ? { ...filterParams, from: previousRange.from, to: previousRange.to } : {}),
    [filterParams, previousRange],
  )
  const hasPrevious = previousRange !== null
  const previousSummaryQuery = useSummary(previousParams, hasPrevious)
  const insightsQuery = useInsights(params)
  const previousInsightsQuery = useInsights(previousParams, hasPrevious)
  const aiQuery = useAIOverview(params)
  const previousAiQuery = useAIOverview(previousParams, hasPrevious)
  const todayParams = useMemo(() => ({ ...filterParams, interval: 'today' }), [filterParams])
  const todayQuery = useBlocks(todayParams)
  const todayPrevious = todayQuery.data?.previous ?? null
  const todayPreviousParams = useMemo(
    () => (todayPrevious ? { ...filterParams, from: todayPrevious.from, to: todayPrevious.to } : {}),
    [filterParams, todayPrevious],
  )
  const todayPreviousQuery = useBlocks(todayPreviousParams, todayPrevious !== null)
  const timelineQuery = useTimeline(params)
  const hourlyQuery = useHourly(params)
  const projectsQuery = useProjects(1, 100, '')
  const goalsQuery = useGoals()
  const { data: bootstrap } = useBootstrap()

  const projectFilter = search.get('project') ?? ''
  const otherFilters = activeFilters(search).filter((filter) => filter.key !== 'project')

  const summary = summaryQuery.data?.summary
  const previousSummary = hasPrevious ? previousSummaryQuery.data?.summary : undefined
  const insights = insightsQuery.data
  const previousInsights = hasPrevious ? previousInsightsQuery.data : undefined

  const total = sumSeconds(summary?.projects)
  const previousTotal = previousSummary ? sumSeconds(previousSummary.projects) : undefined

  // The "today" tile measures against the first daily goal without a scope that
  // applies today; scoped goals do not describe the whole day.
  const dailyGoal = goalsQuery.data?.find(
    (goal) => goal.period === 'day' && goal.direction === 'at_least' && !goal.scope_type && goal.progress.applies_now,
  )
  const todayBlocks = todayQuery.data?.blocks ?? []
  const todayTotal = todayQuery.data?.total_seconds ?? 0
  const todayFirst = todayBlocks.length ? todayBlocks[0].start : null
  const todayLast = todayBlocks.length ? todayBlocks.reduce((last, b) => (b.end > last ? b.end : last), todayBlocks[0].end) : null

  // Projects of the range first; today's projects that are not in it get the next slots.
  const colors = useMemo(() => {
    const map = projectColors(summary?.projects)
    for (const block of todayQuery.data?.blocks ?? []) {
      if (!map.has(block.project)) map.set(block.project, colorFor(block.project, map.size))
    }
    return map
  }, [summary, todayQuery.data])

  const ai = aiFigures(aiQuery.data, projectFilter, total)
  const previousAi = hasPrevious ? aiFigures(previousAiQuery.data, projectFilter, previousTotal ?? 0) : undefined
  const hasAi = ai !== undefined && (ai.tokens.total > 0 || ai.lines.ai_added > 0 || ai.prompts > 0)

  const languages = useMemo(
    () => new Map((projectsQuery.data?.items ?? []).map((item) => [item.project, item.top_language])),
    [projectsQuery.data],
  )

  function applyFilter(key: string, value: string) {
    const next = new URLSearchParams(search)
    next.set(key, value)
    setSearch(next)
  }

  if (summaryQuery.isError) {
    return (
      <ErrorState
        message={t('dashboard.loadError', { error: (summaryQuery.error as Error).message })}
        onRetry={() => summaryQuery.refetch()}
      />
    )
  }

  const days = insights?.day_count ?? 1
  const isSingleDay = days <= 1
  const noData = summary && total === 0
  // Only judge this once the answer has actually arrived - otherwise the onboarding
  // card flashes on every load, because "no first heartbeat yet" and "not loaded yet"
  // look identical.
  const neverAnyData = summaryQuery.isSuccess && isZeroTime(summaryQuery.data.user_first_data)

  const interval = currentInterval(search)
  const rangeName = interval ? t(`range.${interval}` as MessageKey) : t('dashboard.customRange')

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end gap-3">
        <div className="min-w-0">
          <h1 className="text-3xl font-extrabold tracking-tight text-fg">
            {bootstrap ? t(greetingKey(), { name: bootstrap.user.id }) : t('nav.dashboard')}
          </h1>
          {summary && (
            <p className="tabular mt-1 text-sm text-fg-subtle">
              {rangeName} · {formatPeriod(insights?.from ?? summary.from, insights?.to ?? summary.to, language)}
              {previousRange && (
                <> · {t('dashboard.comparedWith', { period: formatPeriod(previousRange.from, previousRange.to, language) })}</>
              )}
            </p>
          )}
        </div>
        <div className="ml-auto">
          <RangePicker periodStart={summary?.from} />
        </div>
      </div>

      <FilterBar filters={summaryQuery.data?.available_filters} />

      {/* Upstream shows this on the dashboard: WakaTime deprecated the API key connection. */}
      {bootstrap?.user.wakatime_api_key_deprecated && (
        <p role="status" className="rounded-lg border border-accent/60 bg-ink-850 px-4 py-3 text-sm text-fg">
          {t('wakatimeOAuth.deprecatedDashboard')}{' '}
          <Link to="/settings?tab=integrations" className="text-accent hover:text-fg">
            {t('wakatimeOAuth.deprecatedLink')}
          </Link>
        </p>
      )}

      {projectFilter && summary && bootstrap && (
        <ProjectHeader project={projectFilter} userId={bootstrap.user.id} seconds={total} link="page" />
      )}

      {summaryQuery.isPending || !summary ? (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-6">
          {Array.from({ length: 6 }, (_, i) => (
            <Skeleton key={i} className="h-[7.5rem]" />
          ))}
        </div>
      ) : (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-6">
          <StatTile
            label={t('kpi.coded')}
            value={formatDurationCompact(total)}
            emphasis
            delta={<Delta current={total} previous={previousTotal} />}
            note={t('kpi.heartbeats', { n: formatCount(summary.num_heartbeats) })}
            footer={
              insights && insights.daily.length > 1 ? (
                <Sparkline values={insights.daily.map((day) => day.seconds)} label={t('kpi.codedTrend')} />
              ) : undefined
            }
          />
          <StatTile
            label={t('kpi.today')}
            value={todayQuery.isPending ? '…' : formatDurationCompact(todayTotal)}
            delta={<Delta current={todayTotal} previous={todayPreviousQuery.data?.total_seconds} />}
            note={
              todayFirst && todayLast && todayTotal > 0
                ? t('kpi.todayNote', { first: formatTime(todayFirst), last: formatTime(todayLast) })
                : t('kpi.todayNone')
            }
            footer={
              dailyGoal ? (
                <div>
                  <div className="h-1.5 overflow-hidden rounded-full bg-ink-750">
                    <div
                      className="h-full rounded-full bg-accent"
                      style={{ width: `${Math.min(todayTotal / dailyGoal.target_seconds, 1) * 100}%` }}
                    />
                  </div>
                  <div className="tabular mt-1 text-[11px] text-fg-subtle">
                    {t('kpi.goal', {
                      target: formatDurationCompact(dailyGoal.target_seconds),
                      share: Math.round((todayTotal / dailyGoal.target_seconds) * 100),
                    })}
                  </div>
                </div>
              ) : undefined
            }
          />
          <StatTile
            label={t('kpi.dailyAverage')}
            value={insights ? formatDurationCompact(insights.daily_average) : '…'}
            delta={insights && <Delta current={insights.daily_average} previous={previousInsights?.daily_average} />}
            note={days === 1 ? t('kpi.overOneDay') : t('kpi.overDays', { n: days })}
          />
          <StatTile
            label={t('kpi.mostActiveDay')}
            value={
              insights?.most_active_day && insights.most_active_day.seconds > 0
                ? new Date(insights.most_active_day.date).toLocaleDateString(language, {
                    weekday: 'short',
                    day: 'numeric',
                    month: 'short',
                  })
                : '—'
            }
            small
            note={insights?.most_active_day ? formatDurationCompact(insights.most_active_day.seconds) : undefined}
          />
          <StatTile
            label={t('kpi.activeDays')}
            value={insights ? `${insights.active_days} / ${insights.day_count}` : '…'}
            delta={insights && <Delta current={insights.active_days} previous={previousInsights?.active_days} />}
            note={insights ? t('kpi.streak', { current: insights.streak.current, longest: insights.streak.longest }) : undefined}
          />
          <StatTile
            label={t('kpi.aiCost')}
            value={ai && ai.cost.total > 0 ? `≈ ${formatCost(ai.cost.total)}` : '—'}
            delta={ai && <Delta current={ai.cost.total} previous={previousAi?.cost.total} good="neutral" />}
            note={ai ? t('kpi.tokens', { n: formatTokens(ai.tokens.total) }) : undefined}
            footer={
              !projectFilter && aiQuery.data && aiQuery.data.by_day.length > 1 ? (
                <Sparkline
                  values={aiQuery.data.by_day.map((day) => day.cost.total)}
                  label={t('kpi.aiCostTrend')}
                  color="var(--color-violet)"
                />
              ) : undefined
            }
          />
        </div>
      )}

      {neverAnyData && (
        <Card title={t('dashboard.noDataTitle')}>
          <EmptyState
            message={t('dashboard.noDataMessage')}
            action={
              <a
                href={appUrl('/setup')}
                className="rounded-control bg-accent px-3 py-1.5 text-sm font-medium text-on-accent transition hover:brightness-110"
              >
                {t('nav.setup')}
              </a>
            }
          />
        </Card>
      )}

      {noData && !neverAnyData && (
        <Card>
          <EmptyState message={t('dashboard.emptyRange')} />
        </Card>
      )}

      {/* Only worth saying when a retention policy is actually in force. */}
      {summaryQuery.data && summaryQuery.data.data_retention_months > 0 && (
        <p className="rounded-lg border border-ink-700 bg-ink-850 px-4 py-3 text-xs text-fg-muted">
          {t('dashboard.retention', { months: summaryQuery.data.data_retention_months })}{' '}
          <a href={appUrl('/settings#subscription')} className="text-accent hover:text-fg">
            {t('dashboard.retentionLink')}
          </a>
        </p>
      )}

      {!noData && summary && (
        <>
          <div className="grid items-start gap-4 xl:grid-cols-[2fr_1fr]">
            <Card title={t('dashboard.perDay')} meta={t('dashboard.perDayMeta')}>
              {timelineQuery.isPending ? (
                <LoadingRows rows={4} />
              ) : timelineQuery.data?.available && timelineQuery.data.items.length > 0 ? (
                <>
                  <DailyBars items={timelineQuery.data.items} colors={colors} />
                  <ProjectLegend
                    colors={colors}
                    only={new Set(timelineQuery.data.items.flatMap((day) => day.projects.map((p) => p.name)))}
                  />
                </>
              ) : (
                <EmptyState
                  message={t('dashboard.perDayUnavailable', {
                    min: timelineQuery.data?.min_range_days ?? 3,
                    max: timelineQuery.data?.max_range_days ?? 31,
                  })}
                />
              )}
            </Card>
            <Card title={t('standout.title')} meta={t('standout.meta')}>
              <StandOut
                summary={summary}
                previous={previousSummary}
                insights={insights}
                timeline={timelineQuery.data?.items ?? []}
                ai={otherFilters.length === 0 && !projectFilter ? aiQuery.data : undefined}
              />
            </Card>
          </div>

          <Card
            title={t('today.title', {
              day: new Date().toLocaleDateString(language, { weekday: 'short', day: 'numeric', month: 'short' }),
            })}
            meta={
              todayTotal > 0
                ? t('today.meta', { time: formatDurationCompact(todayTotal), sessions: todayQuery.data?.sessions ?? 0 })
                : undefined
            }
          >
            {todayQuery.isPending ? (
              <LoadingRows rows={2} />
            ) : (
              <TodayTimeline from={todayQuery.data?.from ?? new Date().toISOString()} blocks={todayBlocks} colors={colors} />
            )}
          </Card>

          {/*
            The hourly breakdown always covers at most the last 24 hours of the range,
            per project - the detail view under the single-track "today" strip.
          */}
          <Card title={isSingleDay ? t('dashboard.whenYouCoded') : t('dashboard.last24h')} meta={t('dashboard.byProject')}>
            {hourlyQuery.isPending ? (
              <LoadingRows rows={4} />
            ) : hourlyQuery.isError ? (
              <ErrorState message={t('dashboard.hourlyError')} onRetry={() => hourlyQuery.refetch()} />
            ) : (
              <DayStrip
                from={hourlyQuery.data!.from}
                projects={hourlyQuery.data!.items}
                truncated={hourlyQuery.data!.truncated}
                colors={colors}
              />
            )}
          </Card>

          {hasAi && ai && (
            <Card
              title={t('ai.title')}
              meta={
                otherFilters.length > 0
                  ? t('ai.filterNote')
                  : insights && insights.ai_seconds + insights.human_seconds > 0
                    ? t('ai.timeShare', {
                        share: Math.round((insights.ai_seconds / (insights.ai_seconds + insights.human_seconds)) * 100),
                      })
                    : undefined
              }
            >
              <AiBlock current={ai} previous={previousAi} pricesConfigured={aiQuery.data?.prices_configured ?? true} />
            </Card>
          )}

          {!projectFilter && summary.projects.length > 0 && (
            <section aria-label={t('projects.cardsTitle')}>
              <h2 className="mb-2 text-sm font-bold text-fg">{t('projects.cardsTitle')}</h2>
              <ProjectCards
                projects={summary.projects}
                previous={previousSummary ? byKey(previousSummary.projects) : undefined}
                ai={otherFilters.length === 0 && aiQuery.data ? new Map(aiQuery.data.by_project.map((p) => [p.project, p])) : undefined}
                previousAi={
                  otherFilters.length === 0 && previousAiQuery.data && hasPrevious
                    ? new Map(previousAiQuery.data.by_project.map((p) => [p.project, p]))
                    : undefined
                }
                languages={languages}
                colors={colors}
                onSelect={(value) => applyFilter('project', value)}
              />
            </section>
          )}

          <div className="grid items-start gap-4 lg:grid-cols-2 2xl:grid-cols-3">
            <Breakdown
              title={t('breakdown.projects')}
              items={summary.projects}
              previous={previousSummary?.projects}
              onSelect={(value) => applyFilter('project', value)}
            />
            <Breakdown
              title={t('breakdown.languages')}
              items={summary.languages}
              previous={previousSummary?.languages}
              colors={summaryQuery.data?.language_colors}
              onSelect={(value) => applyFilter('language', value)}
            />
            <Breakdown
              title={t('breakdown.editors')}
              items={summary.editors}
              previous={previousSummary?.editors}
              colors={summaryQuery.data?.editor_colors}
              onSelect={(value) => applyFilter('editor', value)}
            />
            <Breakdown
              title={t('breakdown.os')}
              items={summary.operating_systems}
              previous={previousSummary?.operating_systems}
              colors={summaryQuery.data?.os_colors}
              onSelect={(value) => applyFilter('operating_system', value)}
            />
            <Breakdown
              title={t('breakdown.machines')}
              items={summary.machines}
              previous={previousSummary?.machines}
              onSelect={(value) => applyFilter('machine', value)}
            />
            <Breakdown
              title={t('breakdown.categories')}
              items={summary.categories}
              previous={previousSummary?.categories}
              onSelect={(value) => applyFilter('category', value)}
            />
            <Breakdown
              title={t('breakdown.labels')}
              items={summary.labels}
              previous={previousSummary?.labels}
              onSelect={(value) => applyFilter('label', value)}
            />
            {/* Branches and files are only computed when a project filter is active. */}
            {summary.branches.length > 0 && (
              <Breakdown
                title={t('breakdown.branches')}
                items={summary.branches}
                onSelect={(value) => applyFilter('branch', value)}
              />
            )}
            {summary.entities.length > 0 && (
              // Entity keys are absolute paths, so the row shows the file name and
              // keeps the path as a tooltip.
              <Breakdown title={t('breakdown.files')} items={summary.entities} formatLabel={fileName} />
            )}
          </div>

          <GitHubBlock params={params} />

          {/*
            The activity grid always covers the past twelve months, independent of
            the range picker, so it sits below the range-bound cards.
          */}
          {bootstrap && (
            <Card
              title={t('dashboard.activity')}
              meta={projectFilter ? `${projectFilter} · ${t('dashboard.past12Months')}` : t('dashboard.past12Months')}
              actions={<ActivityShareLink userId={bootstrap.user.id} project={projectFilter} />}
            >
              <ActivityChart userId={bootstrap.user.id} project={projectFilter} />
            </Card>
          )}
        </>
      )}
    </div>
  )
}

type BreakdownProps = {
  title: string
  items: SummaryItem[]
  /** Same list in the previous period; every row shows its change. */
  previous?: SummaryItem[]
  colors?: Record<string, string>
  onSelect?: (value: string) => void
  formatLabel?: (key: string) => string
}

function Breakdown({ title, items, previous, colors, onSelect, formatLabel }: BreakdownProps) {
  const t = useT()
  const before = useMemo(() => (previous ? byKey(previous) : undefined), [previous])
  return (
    <Card title={title} meta={items.length > 0 ? t('breakdown.used', { n: items.length }) : undefined}>
      <RankedBars
        items={items}
        identityColors={colors}
        onSelect={onSelect}
        formatLabel={formatLabel}
        previous={before}
        emptyMessage={t('breakdown.empty')}
      />
    </Card>
  )
}
