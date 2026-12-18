import { useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router'

import { useAIOverview, useBlocks, useProjects, useSeries, useSummary } from '@/api/queries'
import type { AIProjectStat, ProjectItem } from '@/api/types'
import { byKey } from '@/lib/change'
import { OTHER_COLOR } from '@/lib/colors'
import { formatCount, formatDate, formatDurationCompact, formatTime } from '@/lib/format'
import { intervalLabel, currentInterval, projectPageUrl, toApiParams } from '@/lib/interval'
import { useLanguage, useT, type MessageKey } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { Delta } from '@/components/ui/Delta'
import { RangePicker } from '@/components/ui/RangePicker'
import { EmptyState, ErrorState, LoadingRows } from '@/components/ui/State'
import { Ring } from '@/components/charts/Ring'
import { Sparkline } from '@/components/charts/Sparkline'
import { colorOf, formatPeriod, projectColors } from '@/components/dashboard/shared'

const PAGE_SIZE = 24

/** The url params that are not part of the range. */
const LIST_PARAMS = ['q', 'page']

export function ProjectsPage() {
  const t = useT()
  const language = useLanguage()
  const [search, setSearch] = useSearchParams()
  const query = search.get('q') ?? ''
  const page = Number(search.get('page') ?? '1') || 1
  const [draft, setDraft] = useState(query)

  // The list itself is all-time and sorted by last activity; the range picker only
  // decides which period the time, change, trend and AI share describe.
  const rangeParams = useMemo(() => {
    const params = toApiParams(search)
    for (const key of LIST_PARAMS) delete params[key]
    return params
  }, [search])

  const projectsQuery = useProjects(page, PAGE_SIZE, query)
  const summaryQuery = useSummary(rangeParams)
  const previousRange = summaryQuery.data?.previous ?? null
  const previousParams = useMemo(
    (): Record<string, string> => (previousRange ? { from: previousRange.from, to: previousRange.to } : {}),
    [previousRange],
  )
  const previousQuery = useSummary(previousParams, previousRange !== null)
  const seriesQuery = useSeries(rangeParams)
  const aiQuery = useAIOverview(rangeParams)
  // The project stats end at the start of today, so today's activity comes from here.
  const todayQuery = useBlocks(useMemo(() => ({ interval: 'today' }), []))

  const summary = summaryQuery.data?.summary
  const current = useMemo(() => byKey(summary?.projects), [summary])
  const previous = useMemo(
    () => (previousRange && previousQuery.data ? byKey(previousQuery.data.summary.projects) : undefined),
    [previousRange, previousQuery.data],
  )
  const colors = useMemo(() => projectColors(summary?.projects), [summary])
  const series = useMemo(
    () => new Map((seriesQuery.data?.projects ?? []).map((item) => [item.project, item.seconds])),
    [seriesQuery.data],
  )
  const ai = useMemo(() => new Map((aiQuery.data?.by_project ?? []).map((item) => [item.project, item])), [aiQuery.data])
  const lastToday = useMemo(() => {
    const map = new Map<string, string>()
    for (const block of todayQuery.data?.blocks ?? []) {
      const known = map.get(block.project)
      if (!known || block.end > known) map.set(block.project, block.end)
    }
    return map
  }, [todayQuery.data])

  const interval = currentInterval(search)
  const rangeName =
    !interval && summary ? formatPeriod(summary.from, summary.to, language) : intervalLabel(t, interval)
  const bucket = seriesQuery.data?.bucket ?? 'day'

  function submitSearch(value: string) {
    const next = new URLSearchParams(search)
    if (value) next.set('q', value)
    else next.delete('q')
    next.delete('page')
    setSearch(next)
  }

  function goToPage(next: number) {
    const params = new URLSearchParams(search)
    params.set('page', String(next))
    setSearch(params)
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="text-3xl font-extrabold tracking-tight text-fg">{t('nav.projects')}</h1>
        <div className="ml-auto">
          <RangePicker periodStart={summary?.from} />
        </div>
      </div>

      <form
        className="flex items-center gap-2"
        onSubmit={(event) => {
          event.preventDefault()
          submitSearch(draft.trim())
        }}
      >
        <input
          type="search"
          value={draft}
          onChange={(event) => setDraft(event.target.value)}
          placeholder={t('projects.search')}
          aria-label={t('projects.search')}
          className="w-full min-w-0 rounded-control border border-ink-700 bg-ink-850 px-3 py-1.5 text-sm text-fg placeholder:text-fg-subtle sm:w-72"
        />
        <button
          type="submit"
          className="shrink-0 rounded-control border border-ink-700 px-3 py-1.5 text-sm text-fg-muted transition-colors hover:border-ink-600 hover:text-fg"
        >
          {t('projects.searchButton')}
        </button>
      </form>

      <Card
        title={t('projects.all')}
        meta={query ? t('projects.matching', { query }) : t('projects.listMeta', { range: rangeName })}
      >
        {projectsQuery.isPending ? (
          <LoadingRows rows={8} />
        ) : projectsQuery.isError ? (
          <ErrorState
            message={t('projects.loadError', { error: (projectsQuery.error as Error).message })}
            onRetry={() => projectsQuery.refetch()}
          />
        ) : projectsQuery.data!.items.length === 0 ? (
          <EmptyState message={query ? t('projects.noMatch', { query }) : t('projects.none')} />
        ) : (
          <ul className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            {projectsQuery.data!.items.map((project) => (
              <li key={project.project} className="min-w-0">
                <ProjectRow
                  project={project}
                  href={projectPageUrl(project.project, search)}
                  seconds={summary ? (current.get(project.project) ?? 0) : undefined}
                  previous={previous ? (previous.get(project.project) ?? 0) : undefined}
                  trend={series.get(project.project)}
                  trendLabel={t(`projects.trend.${bucket}` as MessageKey, { project: project.project })}
                  ai={ai.get(project.project)}
                  color={colorOf(colors, project.project)}
                  lastToday={lastToday.get(project.project)}
                  language={language}
                />
              </li>
            ))}
          </ul>
        )}
      </Card>

      <div className="flex items-center justify-between">
        <button
          type="button"
          onClick={() => goToPage(page - 1)}
          disabled={page <= 1}
          className="rounded-control border border-ink-700 px-3 py-1.5 text-sm text-fg-muted transition-colors hover:text-fg disabled:opacity-40"
        >
          {t('projects.previousPage')}
        </button>
        <span className="tabular text-xs text-fg-subtle">{t('projects.page', { n: page })}</span>
        <button
          type="button"
          onClick={() => goToPage(page + 1)}
          disabled={!projectsQuery.data?.has_more}
          className="rounded-control border border-ink-700 px-3 py-1.5 text-sm text-fg-muted transition-colors hover:text-fg disabled:opacity-40"
        >
          {t('projects.nextPage')}
        </button>
      </div>
    </div>
  )
}

type ProjectRowProps = {
  project: ProjectItem
  href: string
  /** Time in the selected period; undefined while it loads. */
  seconds: number | undefined
  /** Time in the period before; undefined without one. */
  previous: number | undefined
  trend: number[] | undefined
  trendLabel: string
  ai: AIProjectStat | undefined
  color: string
  /** End of the last work block today, when there was one. */
  lastToday: string | undefined
  language: string
}

function ProjectRow({ project, href, seconds, previous, trend, trendLabel, ai, color, lastToday, language }: ProjectRowProps) {
  const t = useT()
  const changed = ai ? ai.lines.ai_added + ai.lines.human_added : 0
  const share = ai && changed > 0 ? ai.lines.ai_added / changed : null
  const active = seconds !== undefined && seconds > 0
  // A grey "other" project would draw its trend below the 3:1 contrast of a mark.
  const lineColor = color === OTHER_COLOR ? 'var(--color-fg-subtle)' : color

  return (
    <Link
      to={href}
      className="flex h-full min-w-0 flex-col rounded-panel border border-ink-700 bg-ink-850 p-4 transition hover:border-ink-600 focus-visible:border-ink-600"
      style={active ? { boxShadow: `0 18px 40px -28px ${color}, inset 0 1px 0 0 ${color}33` } : undefined}
    >
      <div className="flex w-full items-start gap-3">
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            <i aria-hidden="true" className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ backgroundColor: color }} />
            <span className="truncate font-bold text-fg" title={project.project}>
              {project.project}
            </span>
          </div>
          {seconds === undefined ? (
            <div className="mt-1 h-8 w-20 animate-pulse rounded bg-ink-800" aria-hidden="true" />
          ) : active ? (
            <div className="mt-1 flex items-baseline gap-2">
              <span className="tabular text-2xl font-extrabold text-fg">{formatDurationCompact(seconds)}</span>
              <Delta current={seconds} previous={previous} className="text-xs" />
            </div>
          ) : (
            <div className="mt-1 flex items-baseline gap-2">
              <span className="tabular text-2xl font-extrabold text-fg-subtle">—</span>
              <span className="truncate text-xs text-fg-subtle">{t('projects.noTimeInRange')}</span>
            </div>
          )}
        </div>
        {share !== null && (
          <div className="flex shrink-0 flex-col items-center gap-0.5">
            <Ring
              share={share}
              size={44}
              stroke={5}
              color={lineColor}
              label={t('ai.shareLabel', { share: Math.round(share * 100) })}
              center=""
            />
            <span className="tabular text-[11px] text-fg-muted">{t('projects.aiShare', { share: Math.round(share * 100) })}</span>
          </div>
        )}
      </div>

      {active && trend && trend.length > 1 && (
        <div className="mt-3 h-7">
          <Sparkline values={trend} label={trendLabel} color={lineColor} />
        </div>
      )}

      {/* Pushed to the bottom, so the footers of a row line up. */}
      <div className="mt-auto flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-0.5 pt-3 text-xs text-fg-subtle">
        <span className="truncate text-fg-muted">{project.top_language || t('projects.unknownLanguage')}</span>
        <span aria-hidden="true">·</span>
        <span className="tabular" title={t('kpi.heartbeats', { n: formatCount(project.count) })}>
          {t('projects.allTime', { time: formatDurationCompact(project.seconds) })}
        </span>
        <span className="tabular ml-auto">
          {t('projects.lastActive', {
            when: lastToday
              ? t('projects.todayAt', { time: formatTime(lastToday, language) })
              : formatDate(project.last, language),
          })}
        </span>
      </div>
    </Link>
  )
}
