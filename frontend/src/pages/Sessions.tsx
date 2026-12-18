import { useMemo, useState } from 'react'
import { useSearchParams } from 'react-router'
import clsx from 'clsx'

import { useBootstrap, useSessions, useSummary } from '@/api/queries'
import type { SessionDay, WorkSession } from '@/api/types'
import { AI_COLOR, HUMAN_COLOR } from '@/lib/colors'
import { formatCount, formatDurationCompact } from '@/lib/format'
import { addDays, currentInterval, toApiParams } from '@/lib/interval'
import { useLanguage, useT, type MessageKey, type Translate } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { Button } from '@/components/ui/Form'
import { FilterBar } from '@/components/ui/FilterBar'
import { RangePicker } from '@/components/ui/RangePicker'
import { StatTile } from '@/components/ui/StatTile'
import { EmptyState, ErrorState, LoadingRows, Skeleton } from '@/components/ui/State'
import { colorOf, formatPeriod, projectColors } from '@/components/dashboard/shared'

const PAGE_SIZE = 25
/** Above this many days the per-day charts show one column per week. */
const MAX_DAY_COLUMNS = 92
/** Projects named in a row before the rest folds into "+n". */
const ROW_PROJECTS = 3
const HEAT_LEVELS = 4

export function SessionsPage() {
  const t = useT()
  const language = useLanguage()
  const [search, setSearch] = useSearchParams()
  const params = useMemo(() => toApiParams(search), [search])
  const paramsKey = JSON.stringify(params)

  // The page goes back to the first one whenever range or filters change.
  const [paging, setPaging] = useState({ key: paramsKey, page: 1 })
  const page = paging.key === paramsKey ? paging.page : 1

  const sessionsQuery = useSessions(params, page, PAGE_SIZE)
  const summaryQuery = useSummary(params)
  const { data: bootstrap } = useBootstrap()
  const data = sessionsQuery.data
  const colors = useMemo(() => projectColors(summaryQuery.data?.summary.projects), [summaryQuery.data])
  const weekStart = bootstrap?.user.start_of_week ?? 1

  const interval = currentInterval(search)
  const rangeName = interval ? t(`range.${interval}` as MessageKey) : t('dashboard.customRange')

  function openRange(from: string, to: string) {
    const next = new URLSearchParams(search)
    next.set('from', from)
    next.set('to', to)
    next.delete('interval')
    setSearch(next)
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end gap-3">
        <div className="min-w-0">
          <h1 className="text-3xl font-extrabold tracking-tight text-fg">{t('nav.sessions')}</h1>
          {data && (
            <p className="tabular mt-1 text-sm text-fg-subtle">
              {rangeName} ·{' '}
              {formatPeriod(
                // "All time" starts in 1970; the first day with work says more.
                interval === 'any' && data.days.length > 0 ? `${data.days[0].date}T00:00:00` : data.from,
                data.to,
                language,
              )}
            </p>
          )}
        </div>
        <div className="ml-auto">
          <RangePicker periodStart={data?.from} />
        </div>
      </div>

      <FilterBar filters={summaryQuery.data?.available_filters} />

      {data && (
        <p className="max-w-3xl text-sm text-fg-muted">
          {t('sessions.intro', { timeout: formatDurationCompact(data.timeout_seconds) })}
        </p>
      )}

      {sessionsQuery.isError ? (
        <Card>
          <ErrorState
            message={t('sessions.loadError', { error: (sessionsQuery.error as Error).message })}
            onRetry={() => sessionsQuery.refetch()}
          />
        </Card>
      ) : !data ? (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-5">
          {Array.from({ length: 5 }, (_, i) => (
            <Skeleton key={i} className="h-[6.5rem]" />
          ))}
        </div>
      ) : data.total_sessions === 0 ? (
        <Card>
          <EmptyState message={t('sessions.empty')} />
        </Card>
      ) : (
        <>
          <Kpis
            totalSessions={data.total_sessions}
            totalSeconds={data.total_seconds}
            totalSwitches={data.total_switches}
            totalPrompts={data.total_prompts}
            longest={data.longest[0]}
            days={data.days}
          />

          {data.prompts_outside > 0 && (
            <p className="rounded-lg border border-ink-700 bg-ink-850 px-4 py-3 text-xs text-fg-muted">
              {t('sessions.promptsOutside', {
                n: formatCount(data.prompts_outside),
                timeout: formatDurationCompact(data.timeout_seconds),
              })}
            </p>
          )}

          {/* A single day is one column; the tiles above already say it. */}
          {new Date(data.to).getTime() - new Date(data.from).getTime() > 36 * 3600 * 1000 && (
            <div className="grid items-start gap-4 xl:grid-cols-2">
              <DayColumns
                kind="sessions"
                from={data.from}
                to={data.to}
                days={data.days}
                weekStart={weekStart}
                allTime={interval === 'any'}
                onOpen={openRange}
              />
              <DayColumns
                kind="switches"
                from={data.from}
                to={data.to}
                days={data.days}
                weekStart={weekStart}
                allTime={interval === 'any'}
                onOpen={openRange}
                windowSeconds={data.switch_window_seconds}
              />
            </div>
          )}

          <div className="grid items-start gap-4 xl:grid-cols-[3fr_2fr]">
            <Card title={t('sessions.heatmap')} meta={t('sessions.heatmapMeta')}>
              <HourHeatmap heatmap={data.heatmap} weekStart={weekStart} />
            </Card>
            <Card title={t('sessions.longest')} meta={t('sessions.longestMeta')}>
              <ol className="divide-y divide-ink-700">
                {data.longest.map((session) => (
                  <li key={session.start} className="py-2.5 first:pt-0 last:pb-0">
                    <LongestRow session={session} colors={colors} />
                  </li>
                ))}
              </ol>
            </Card>
          </div>

          <Card
            title={t('sessions.list')}
            meta={t('sessions.listMeta')}
            actions={
              <Pager
                page={page}
                total={data.total_sessions}
                hasMore={data.has_more}
                busy={sessionsQuery.isFetching}
                onPage={(next) => setPaging({ key: paramsKey, page: next })}
              />
            }
          >
            {sessionsQuery.isPlaceholderData ? (
              <LoadingRows rows={8} />
            ) : (
              <SessionList sessions={data.items} colors={colors} />
            )}
          </Card>
        </>
      )}
    </div>
  )
}

function Kpis({
  totalSessions,
  totalSeconds,
  totalSwitches,
  totalPrompts,
  longest,
  days,
}: {
  totalSessions: number
  totalSeconds: number
  totalSwitches: number
  totalPrompts: number
  longest: WorkSession | undefined
  days: SessionDay[]
}) {
  const t = useT()
  const language = useLanguage()
  const activeDays = days.filter((day) => day.sessions > 0).length || 1
  const oneDecimal = (value: number) => value.toLocaleString(language, { maximumFractionDigits: 1 })

  return (
    <div className="grid grid-cols-2 gap-3 lg:grid-cols-3 xl:grid-cols-5">
      {/* The headline figure takes the full width while the tiles run two per row. */}
      <div className="col-span-2 grid lg:col-span-1">
        <StatTile
          label={t('sessions.kpi.count')}
          value={formatCount(totalSessions)}
          emphasis
          note={t('sessions.kpi.perActiveDay', { n: oneDecimal(totalSessions / activeDays) })}
        />
      </div>
      <StatTile
        label={t('sessions.kpi.average')}
        value={formatDurationCompact(totalSeconds / totalSessions)}
        note={t('sessions.kpi.averageNote', { time: formatDurationCompact(totalSeconds) })}
      />
      <StatTile
        label={t('sessions.kpi.longest')}
        value={longest ? formatDurationCompact(longest.seconds) : '—'}
        note={longest ? sessionDay(longest.start, language) : undefined}
      />
      <StatTile
        label={t('sessions.kpi.switches')}
        value={formatCount(totalSwitches)}
        note={t('sessions.kpi.perActiveDay', { n: oneDecimal(totalSwitches / activeDays) })}
      />
      <StatTile
        label={t('sessions.kpi.prompts')}
        value={formatCount(totalPrompts)}
        note={t('sessions.kpi.promptsNote', { n: oneDecimal(totalPrompts / totalSessions) })}
      />
    </div>
  )
}

type Column = {
  /** First day, YYYY-MM-DD. */
  from: string
  /** Day after the last one, exclusive like the url's `to`. */
  to: string
  sessions: number
  seconds: number
  switches: number
}

/** Dates are plain days; Date.UTC keeps a daylight saving switch out of the arithmetic. */
function weekday(day: string): number {
  const [year, month, date] = day.split('-').map(Number)
  return new Date(Date.UTC(year, month - 1, date)).getUTCDay()
}

/**
 * Every day of the range as a column, days without work included, so gaps show. The
 * range is cut to the days that can have data: "all time" starts at the first day with
 * work. Long ranges fold into weeks starting on the user's first weekday.
 */
function buildColumns(rangeFrom: string, rangeTo: string, days: SessionDay[], weekStart: number, allTime: boolean) {
  if (days.length === 0) return { columns: [] as Column[], weekly: false }

  const byDate = new Map(days.map((day) => [day.date, day]))
  const first = allTime ? days[0].date : rangeFrom.slice(0, 10)
  // `to` is exclusive at midnight; "now" (a running range) still includes today.
  const toDay = rangeTo.slice(0, 10)
  const lastExclusive = rangeTo.slice(11, 19) === '00:00:00' ? toDay : addDays(toDay, 1)

  let count = 0
  for (let day = first; day < lastExclusive && count <= MAX_DAY_COLUMNS; day = addDays(day, 1)) count++
  const weekly = count > MAX_DAY_COLUMNS

  const columns: Column[] = []
  let day = weekly ? addDays(first, -((weekday(first) - weekStart + 7) % 7)) : first
  while (day < lastExclusive) {
    const next = addDays(day, weekly ? 7 : 1)
    const column: Column = { from: day, to: next, sessions: 0, seconds: 0, switches: 0 }
    for (let d = day; d < next; d = addDays(d, 1)) {
      const entry = byDate.get(d)
      if (!entry) continue
      column.sessions += entry.sessions
      column.seconds += entry.seconds
      column.switches += entry.switches
    }
    columns.push(column)
    day = next
  }
  return { columns, weekly }
}

function dayLabel(day: string, language: string): string {
  const [year, month, date] = day.split('-').map(Number)
  return new Date(year, month - 1, date).toLocaleDateString(language, { weekday: 'short', day: 'numeric', month: 'short' })
}

/**
 * Sessions or context switches per day as columns. A single series, so one colour and
 * no legend; the hovered column is described in the line above the plot.
 */
function DayColumns({
  kind,
  from,
  to,
  days,
  weekStart,
  allTime,
  onOpen,
  windowSeconds,
}: {
  kind: 'sessions' | 'switches'
  from: string
  to: string
  days: SessionDay[]
  weekStart: number
  /** "All time" starts at the first day with work instead of the range start. */
  allTime: boolean
  onOpen: (from: string, to: string) => void
  windowSeconds?: number
}) {
  const t = useT()
  const language = useLanguage()
  const [hovered, setHovered] = useState<Column | null>(null)
  const { columns, weekly } = useMemo(
    () => buildColumns(from, to, days, weekStart, allTime),
    [from, to, days, weekStart, allTime],
  )

  const value = (column: Column) => (kind === 'sessions' ? column.sessions : column.switches)
  const max = Math.max(...columns.map(value), 1)
  const color = kind === 'sessions' ? 'var(--color-accent)' : 'var(--color-violet)'

  const title: MessageKey =
    kind === 'sessions'
      ? weekly
        ? 'sessions.perWeek'
        : 'sessions.perDay'
      : weekly
        ? 'sessions.switchesPerWeek'
        : 'sessions.switchesPerDay'
  const meta =
    kind === 'switches'
      ? t('sessions.switchesMeta', { window: formatDurationCompact(windowSeconds ?? 3600) })
      : weekly
        ? t('sessions.weekBuckets')
        : undefined

  const describe = (column: Column) => {
    const when = weekly ? t('sessions.weekOf', { date: dayLabel(column.from, language) }) : dayLabel(column.from, language)
    return kind === 'sessions'
      ? t('sessions.dayTooltip', { date: when, n: column.sessions, time: formatDurationCompact(column.seconds) })
      : t('sessions.switchTooltip', { date: when, n: column.switches })
  }

  return (
    <Card title={t(title)} meta={meta}>
      <div className="tabular mb-2 h-5 truncate text-xs" aria-live="polite" role="status">
        {hovered ? <span className="text-fg">{describe(hovered)}</span> : <span className="text-fg-subtle">{t('sessions.chartHint')}</span>}
      </div>
      <div className="flex gap-2">
        <div className="tabular flex h-32 shrink-0 flex-col justify-between text-right text-[10px] leading-none text-fg-subtle">
          <span>{max}</span>
          <span>0</span>
        </div>
        <div
          className="flex h-32 min-w-0 flex-1 items-end gap-px border-b border-ink-700"
          onMouseLeave={() => setHovered(null)}
        >
          {columns.map((column) => {
            const v = value(column)
            return (
              <button
                key={column.from}
                type="button"
                className="group flex h-full min-w-0 flex-1 items-end focus-visible:outline-offset-0"
                onMouseEnter={() => setHovered(column)}
                onFocus={() => setHovered(column)}
                onClick={() => onOpen(column.from, column.to)}
                aria-label={describe(column)}
                title={describe(column)}
              >
                <span
                  className="block w-full rounded-t-[2px] transition-opacity group-hover:opacity-80"
                  style={{ height: v > 0 ? `${Math.max((v / max) * 100, 2)}%` : 0, backgroundColor: color }}
                />
              </button>
            )
          })}
        </div>
      </div>
      {columns.length > 0 && (
        <div className="tabular mt-1.5 ml-6 flex justify-between gap-2 text-[10px] text-fg-subtle">
          <span className="truncate">{dayLabel(columns[0].from, language)}</span>
          <span className="truncate">{dayLabel(addDays(columns[columns.length - 1].to, -1), language)}</span>
        </div>
      )}
    </Card>
  )
}

/** Shading cut at quartiles of the hours that were worked, like the activity grid. */
function heatLevels(values: number[]): (value: number) => number {
  const active = values.filter((value) => value > 0).sort((a, b) => a - b)
  if (active.length === 0) return () => 0
  const quantile = (q: number) => active[Math.min(active.length - 1, Math.floor(q * active.length))]
  const cuts = Array.from({ length: HEAT_LEVELS - 1 }, (_, i) => quantile((i + 1) / HEAT_LEVELS))
  return (value: number) => (value <= 0 ? 0 : 1 + cuts.filter((cut) => value > cut).length)
}

function heatColor(level: number): string {
  return `color-mix(in oklab, var(--color-accent) ${level * 25}%, var(--color-ink-800))`
}

function weekdayName(index: number, language: string): string {
  // 4 Jan 1970 was a Sunday.
  return new Date(1970, 0, 4 + index).toLocaleDateString(language, { weekday: 'short' })
}

function HourHeatmap({ heatmap, weekStart }: { heatmap: number[][]; weekStart: number }) {
  const t = useT()
  const language = useLanguage()
  const [hovered, setHovered] = useState<{ weekday: number; hour: number; seconds: number } | null>(null)

  const level = useMemo(() => heatLevels(heatmap.flat()), [heatmap])
  const rows = Array.from({ length: 7 }, (_, i) => (weekStart + i) % 7)
  const hourLabel = (hour: number) => `${String(hour).padStart(2, '0')}:00`
  const describe = (weekday: number, hour: number, seconds: number) =>
    t('sessions.heatmapCell', {
      weekday: weekdayName(weekday, language),
      from: hourLabel(hour),
      to: hourLabel((hour + 1) % 24),
      time: formatDurationCompact(seconds),
    })

  return (
    <div>
      <div className="tabular mb-2 h-5 truncate text-xs" aria-live="polite" role="status">
        {hovered ? (
          <span className="text-fg">{describe(hovered.weekday, hovered.hour, hovered.seconds)}</span>
        ) : (
          <span className="text-fg-subtle">{t('sessions.heatmapHint')}</span>
        )}
      </div>

      <div className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-2 gap-y-[3px]" onMouseLeave={() => setHovered(null)}>
        {rows.map((weekday) => (
          <div key={weekday} className="contents">
            <span className="self-center text-[10px] leading-none text-fg-subtle">{weekdayName(weekday, language)}</span>
            <div className="grid gap-[2px]" style={{ gridTemplateColumns: 'repeat(24, minmax(0, 1fr))' }}>
              {Array.from({ length: 24 }, (_, hour) => {
                const seconds = heatmap[weekday]?.[hour] ?? 0
                return (
                  <span
                    key={hour}
                    className="h-4 rounded-[2px] sm:h-5"
                    style={{ backgroundColor: heatColor(level(seconds)) }}
                    title={describe(weekday, hour, seconds)}
                    onMouseEnter={() => setHovered({ weekday, hour, seconds })}
                  />
                )
              })}
            </div>
          </div>
        ))}
        <span />
        <div className="tabular grid text-[10px] text-fg-subtle" style={{ gridTemplateColumns: 'repeat(4, minmax(0, 1fr))' }}>
          {[0, 6, 12, 18].map((hour) => (
            <span key={hour}>{hourLabel(hour)}</span>
          ))}
        </div>
      </div>

      <div className="mt-3 flex flex-wrap items-center gap-1.5 text-[10px] text-fg-subtle">
        <span>{t('sessions.legendLess')}</span>
        {Array.from({ length: HEAT_LEVELS + 1 }, (_, index) => (
          <span key={index} className="h-3 w-3 rounded-[2px]" style={{ backgroundColor: heatColor(index) }} />
        ))}
        <span>{t('sessions.legendMore')}</span>
        <span className="ml-2">{t('sessions.quartiles')}</span>
      </div>
    </div>
  )
}

function sessionDay(start: string, language: string): string {
  return new Date(start).toLocaleDateString(language, { weekday: 'short', day: 'numeric', month: 'short' })
}

function sessionTimes(session: WorkSession, language: string): string {
  const time = (value: string) => new Date(value).toLocaleTimeString(language, { hour: '2-digit', minute: '2-digit' })
  return `${time(session.start)}–${time(session.end)}`
}

function LongestRow({ session, colors }: { session: WorkSession; colors: Map<string, string> }) {
  const language = useLanguage()
  return (
    <div className="flex min-w-0 items-start gap-3">
      <div className="min-w-0 flex-1">
        <div className="tabular truncate text-sm text-fg">
          {sessionDay(session.start, language)} · <span className="text-fg-muted">{sessionTimes(session, language)}</span>
        </div>
        <ProjectNames projects={session.projects} colors={colors} />
      </div>
      <span className="tabular shrink-0 text-sm font-bold text-fg">{formatDurationCompact(session.seconds)}</span>
    </div>
  )
}

function ProjectNames({ projects, colors }: { projects: WorkSession['projects']; colors: Map<string, string> }) {
  const t = useT()
  const shown = projects.slice(0, ROW_PROJECTS)
  const rest = projects.length - shown.length
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-fg-muted">
      {shown.map((project) => (
        <span
          key={project.name}
          className="flex min-w-0 items-center gap-1.5"
          title={`${project.name || t('sessions.unknown')} · ${formatDurationCompact(project.seconds)}`}
        >
          <i
            aria-hidden="true"
            className="inline-block h-2 w-2 shrink-0 rounded-[3px]"
            style={{ backgroundColor: colorOf(colors, project.name) }}
          />
          <span className="max-w-[12rem] truncate">{project.name || t('sessions.unknown')}</span>
        </span>
      ))}
      {rest > 0 && (
        <span
          className="text-fg-subtle"
          title={projects
            .slice(ROW_PROJECTS)
            .map((project) => `${project.name || t('sessions.unknown')} · ${formatDurationCompact(project.seconds)}`)
            .join('\n')}
        >
          +{rest}
        </span>
      )}
    </div>
  )
}

function AiShare({ session, t }: { session: WorkSession; t: Translate }) {
  const changed = session.ai_lines_added + session.human_lines_added
  if (changed === 0) {
    return (
      <span className="text-fg-subtle" title={t('sessions.noLines')}>
        —
      </span>
    )
  }
  const share = session.ai_lines_added / changed
  return (
    <span
      className="flex items-center gap-2"
      title={t('sessions.aiShareTitle', {
        ai: formatCount(session.ai_lines_added),
        human: formatCount(session.human_lines_added),
      })}
    >
      <span className="flex h-1.5 w-10 shrink-0 gap-px overflow-hidden rounded-full" aria-hidden="true">
        {share > 0 && <span className="h-full" style={{ width: `${share * 100}%`, backgroundColor: AI_COLOR }} />}
        {share < 1 && <span className="h-full flex-1" style={{ backgroundColor: HUMAN_COLOR }} />}
      </span>
      <span className="tabular text-fg-muted">{Math.round(share * 100)}%</span>
    </span>
  )
}

const DESKTOP_COLUMNS = 'lg:grid-cols-[13.5rem_4.5rem_minmax(0,1fr)_7rem_8rem_6rem_4.5rem]'

function SessionList({ sessions, colors }: { sessions: WorkSession[]; colors: Map<string, string> }) {
  const t = useT()
  const language = useLanguage()

  return (
    <div>
      <div className={clsx('eyebrow hidden gap-x-4 border-b border-ink-700 pb-2 lg:grid', DESKTOP_COLUMNS)}>
        <span>{t('sessions.col.when')}</span>
        <span className="text-right">{t('sessions.col.length')}</span>
        <span>{t('sessions.col.projects')}</span>
        <span>{t('sessions.col.language')}</span>
        <span>{t('sessions.col.branch')}</span>
        <span>{t('sessions.col.ai')}</span>
        <span className="text-right">{t('sessions.col.prompts')}</span>
      </div>
      <ul className="divide-y divide-ink-700">
        {sessions.map((session) => (
          <li key={session.start} className={clsx('grid gap-x-4 gap-y-1 py-2.5 text-sm lg:items-center', DESKTOP_COLUMNS)}>
            {/* Narrow screens: when and length on one line, the rest below. */}
            <div className="flex min-w-0 items-baseline gap-3 lg:contents">
              <div className="tabular min-w-0 flex-1 truncate text-fg">
                {sessionDay(session.start, language)}{' '}
                <span className="text-fg-muted">{sessionTimes(session, language)}</span>
              </div>
              <div className="tabular shrink-0 font-bold text-fg lg:text-right">{formatDurationCompact(session.seconds)}</div>
            </div>
            <div className="min-w-0">
              <ProjectNames projects={session.projects} colors={colors} />
            </div>
            <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-fg-muted lg:contents">
              <span className="truncate" title={session.language || undefined}>
                {session.language || <span className="text-fg-subtle">—</span>}
              </span>
              <span className="truncate" title={session.branch || undefined}>
                {session.branch || <span className="text-fg-subtle">—</span>}
              </span>
              <span className="flex items-center gap-1.5 text-xs">
                <span className="text-fg-subtle lg:hidden">{t('sessions.col.ai')}</span>
                <AiShare session={session} t={t} />
              </span>
              <span className="tabular lg:text-right">
                <span className="lg:hidden">{t('sessions.promptsShort', { n: session.prompts })}</span>
                <span className="hidden lg:inline">{session.prompts}</span>
              </span>
            </div>
          </li>
        ))}
      </ul>
    </div>
  )
}

/**
 * A short session list for other pages (the calendar's day, the project page): when and
 * how long on the first line, then the projects (or branch and language), AI share and
 * prompts. Same figures as the list on this page.
 */
export function CompactSessionList({
  sessions,
  colors,
  withDay = false,
  detail = 'projects',
}: {
  sessions: WorkSession[]
  colors: Map<string, string>
  /** Show the date before the times; off when the list covers one day. */
  withDay?: boolean
  /** "branch" for a list of one project, where the project names would repeat. */
  detail?: 'projects' | 'branch'
}) {
  const t = useT()
  const language = useLanguage()

  return (
    <ul className="divide-y divide-ink-700">
      {sessions.map((session) => (
        <li key={session.start} className="py-2 first:pt-0 last:pb-0">
          <div className="flex min-w-0 items-baseline gap-3">
            <span className="tabular min-w-0 flex-1 truncate text-sm text-fg">
              {withDay ? (
                <>
                  {sessionDay(session.start, language)} <span className="text-fg-muted">{sessionTimes(session, language)}</span>
                </>
              ) : (
                sessionTimes(session, language)
              )}
            </span>
            <span className="tabular shrink-0 text-sm font-bold text-fg">{formatDurationCompact(session.seconds)}</span>
          </div>
          <div className="mt-1 flex min-w-0 flex-wrap items-center gap-x-4 gap-y-1 text-xs text-fg-muted">
            {detail === 'projects' ? (
              <ProjectNames projects={session.projects} colors={colors} />
            ) : (
              <>
                <span className="flex min-w-0 items-center gap-1.5">
                  <span className="text-fg-subtle">{t('sessions.col.branch')}</span>
                  <span className="max-w-[12rem] truncate" title={session.branch || undefined}>
                    {session.branch || <span className="text-fg-subtle">—</span>}
                  </span>
                </span>
                <span className="max-w-[10rem] truncate" title={session.language || undefined}>
                  {session.language || <span className="text-fg-subtle">—</span>}
                </span>
              </>
            )}
            <span className="flex items-center gap-1.5">
              <span className="text-fg-subtle">{t('sessions.col.ai')}</span>
              <AiShare session={session} t={t} />
            </span>
            {/* Label and number, like the AI share: no plural form to get wrong. */}
            <span className="flex items-center gap-1.5">
              <span className="text-fg-subtle">{t('sessions.col.prompts')}</span>
              <span className="tabular">{formatCount(session.prompts)}</span>
            </span>
          </div>
        </li>
      ))}
    </ul>
  )
}

function Pager({
  page,
  total,
  hasMore,
  busy,
  onPage,
}: {
  page: number
  total: number
  hasMore: boolean
  busy: boolean
  onPage: (page: number) => void
}) {
  const t = useT()
  const first = (page - 1) * PAGE_SIZE + 1
  const last = Math.min(page * PAGE_SIZE, total)
  if (total <= PAGE_SIZE) return null
  return (
    <div className="flex items-center gap-2">
      <span className="tabular hidden text-xs text-fg-subtle sm:inline">
        {t('sessions.pager', { from: first, to: last, total: formatCount(total) })}
      </span>
      <Button className="px-2 py-1 text-xs" disabled={page <= 1 || busy} onClick={() => onPage(page - 1)}>
        {t('sessions.previous')}
      </Button>
      <Button className="px-2 py-1 text-xs" disabled={!hasMore || busy} onClick={() => onPage(page + 1)}>
        {t('sessions.next')}
      </Button>
    </div>
  )
}
