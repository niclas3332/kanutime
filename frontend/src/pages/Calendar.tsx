import { useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import clsx from 'clsx'

import { useBlocks, useBootstrap, useCalendar, useGitHub, useGitHubStats, useSessions } from '@/api/queries'
import type { CalendarDay, CalendarResponse, GoalState } from '@/api/types'
import { colorFor } from '@/lib/colors'
import { formatDurationCompact, isZeroTime } from '@/lib/format'
import { addDays, localToday } from '@/lib/interval'
import { useLanguage, useT, type Language, type MessageKey } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { Icon } from '@/components/ui/Icon'
import { EmptyState, ErrorState, LoadingRows, Skeleton } from '@/components/ui/State'
import { LEVELS, levelsFor } from '@/components/charts/Heatmap'
import { RankedBars } from '@/components/charts/RankedBars'
import { TodayTimeline } from '@/components/dashboard/TodayTimeline'
import { CommitRows } from '@/components/github/Rows'
import { projectColors } from '@/components/dashboard/shared'
import { goalDescription } from '@/pages/Goals'
import { CompactSessionList } from '@/pages/Sessions'

type Mark = Exclude<GoalState, 'off'>

/** Same single-hue scale as the activity heatmap: amber mixed into the raised surface. */
const shade = (level: number) =>
  `color-mix(in oklab, var(--color-accent) ${(level * 100) / LEVELS}%, var(--color-ink-800))`

/*
 * Days travel as plain YYYY-MM-DD strings in the user's time zone, months as YYYY-MM.
 * Arithmetic runs in UTC so a daylight saving switch cannot shift a day.
 */
function monthFrom(value: string | null, today: string): string {
  return value && /^\d{4}-(0[1-9]|1[0-2])$/.test(value) ? value : today.slice(0, 7)
}

function addMonths(month: string, n: number): string {
  const [year, index] = month.split('-').map(Number)
  return new Date(Date.UTC(year, index - 1 + n, 1)).toISOString().slice(0, 7)
}

function utcDate(day: string): Date {
  return new Date(`${day}T00:00:00Z`)
}

function formatDay(day: string, language: Language, options: Intl.DateTimeFormatOptions): string {
  return utcDate(day).toLocaleDateString(language, { ...options, timeZone: 'UTC' })
}

/** One marker for all daily goals of a day: a single miss outweighs the rest. */
function markOf(day: CalendarDay | undefined): Mark | null {
  if (!day || day.goals.length === 0) return null
  if (day.goals.some((goal) => goal.state === 'missed')) return 'missed'
  if (day.goals.every((goal) => goal.state === 'reached')) return 'reached'
  return 'open'
}

const MARK_CLASSES: Record<Mark, string> = {
  reached: 'text-up',
  missed: 'text-down',
  open: 'text-fg-subtle',
}

/** Reached, missed and open differ in shape, not only in colour. */
function GoalMark({ mark, className = 'h-3.5 w-3.5' }: { mark: Mark; className?: string }) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={3}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={clsx('shrink-0', MARK_CLASSES[mark], className)}
      aria-hidden="true"
    >
      {mark === 'reached' && <path d="M4 12.5l5 5L20 6.5" />}
      {mark === 'missed' && <path d="M6 6l12 12M18 6L6 18" />}
      {mark === 'open' && <circle cx="12" cy="12" r="7" strokeWidth={2.5} />}
    </svg>
  )
}

export function CalendarPage() {
  const t = useT()
  const language = useLanguage()
  const navigate = useNavigate()
  const [search, setSearch] = useSearchParams()
  const { data: bootstrap } = useBootstrap()
  const panelRef = useRef<HTMLDivElement>(null)

  const today = localToday()
  const currentMonth = today.slice(0, 7)
  const month = monthFrom(search.get('month'), today)
  const from = `${month}-01`
  const to = `${addMonths(month, 1)}-01`
  const calendarQuery = useCalendar(from, to)
  const data = calendarQuery.data

  const requestedDay = search.get('day')
  const selected =
    requestedDay && requestedDay.startsWith(month) && /^\d{4}-\d{2}-\d{2}$/.test(requestedDay)
      ? requestedDay
      : month === currentMonth
        ? today
        : null

  const startOfWeek = bootstrap?.user.start_of_week ?? 1
  const monthName = formatDay(from, language, { month: 'long', year: 'numeric' })

  // Days keyed by their date in the user's time zone. A placeholder response of the
  // month before matches no cell, so switching months never shows stale numbers.
  const byDay = useMemo(() => {
    const map = new Map<string, CalendarDay>()
    for (const day of data?.days ?? []) {
      if (day.date.startsWith(month)) map.set(day.date.slice(0, 10), day)
    }
    return map
  }, [data, month])
  const level = useMemo(() => levelsFor([...byDay.values()].map((day) => day.seconds)), [byDay])

  const cells = useMemo(() => {
    const count = Math.round((utcDate(to).getTime() - utcDate(from).getTime()) / 86_400_000)
    const leading = (utcDate(from).getUTCDay() - startOfWeek + 7) % 7
    const days = Array.from({ length: count }, (_, i) => addDays(from, i))
    return [...Array<null>(leading).fill(null), ...days]
  }, [from, to, startOfWeek])

  const weekdays = Array.from({ length: 7 }, (_, i) => (startOfWeek + i) % 7).map((weekday) => ({
    // 4 January 1970 was a Sunday.
    short: new Date(Date.UTC(1970, 0, 4 + weekday)).toLocaleDateString(language, { weekday: 'short', timeZone: 'UTC' }),
    narrow: new Date(Date.UTC(1970, 0, 4 + weekday)).toLocaleDateString(language, { weekday: 'narrow', timeZone: 'UTC' }),
  }))

  const totals = useMemo(() => {
    const days = [...byDay.values()]
    const marks = days.map(markOf)
    return {
      active: days.filter((day) => day.seconds > 0).length,
      reached: marks.filter((mark) => mark === 'reached').length,
      decided: marks.filter((mark) => mark === 'reached' || mark === 'missed').length,
    }
  }, [byDay])

  const firstMonth = data && !isZeroTime(data.first_data) ? data.first_data.slice(0, 7) : currentMonth
  const canGoBack = month > firstMonth
  const canGoForward = month < currentMonth

  function showMonth(next: string) {
    const params = new URLSearchParams(search)
    params.set('month', next)
    params.delete('day')
    setSearch(params)
  }

  function selectDay(day: string) {
    const params = new URLSearchParams(search)
    params.set('month', month)
    params.set('day', day)
    setSearch(params, { replace: true })
    // Below xl the day sits under the grid; bring it into view on a phone.
    if (window.matchMedia('(max-width: 79.99rem)').matches) {
      requestAnimationFrame(() => panelRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' }))
    }
  }

  // Arrow keys move between days like in a date picker: one day sideways, one week up or down.
  function onGridKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    const steps: Record<string, number> = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7 }
    const step = steps[event.key]
    const current = (event.target as HTMLElement).dataset.day
    if (!step || !current) return
    const target = event.currentTarget.querySelector<HTMLButtonElement>(`[data-day="${addDays(current, step)}"]`)
    if (target && !target.disabled) {
      event.preventDefault()
      target.focus()
    }
  }

  const arrowClasses =
    'flex h-8 w-8 items-center justify-center rounded-control text-fg-muted transition-colors hover:bg-ink-800 hover:text-fg disabled:pointer-events-none disabled:opacity-30'

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end gap-3">
        <div className="min-w-0">
          <h1 className="text-3xl font-extrabold tracking-tight text-fg">{t('nav.calendar')}</h1>
          {data && !calendarQuery.isPlaceholderData && (
            <p className="tabular mt-1 text-sm text-fg-subtle">
              {data.total_seconds > 0
                ? t('calendar.summary', {
                    time: formatDurationCompact(data.total_seconds),
                    active: totals.active,
                    days: byDay.size,
                  })
                : t('calendar.empty', { month: monthName })}
              {totals.decided > 0 && <> · {t('calendar.goalSummary', { reached: totals.reached, days: totals.decided })}</>}
            </p>
          )}
        </div>
        <div className="ml-auto flex items-center gap-2">
          {month !== currentMonth && (
            <button
              type="button"
              onClick={() => showMonth(currentMonth)}
              className="rounded-control border border-ink-700 px-2.5 py-1.5 text-xs text-fg-muted transition-colors hover:border-ink-600 hover:text-fg"
            >
              {t('calendar.thisMonth')}
            </button>
          )}
          <div className="flex items-center gap-1 rounded-[11px] bg-ink-800 p-[3px]">
            <button
              type="button"
              className={arrowClasses}
              disabled={!canGoBack}
              onClick={() => showMonth(addMonths(month, -1))}
              aria-label={t('calendar.previous')}
              title={t('calendar.previous')}
            >
              <Icon name="chevronLeft" />
            </button>
            <span className="flex h-8 min-w-36 items-center justify-center rounded-control bg-ink-950 px-3 text-sm font-semibold text-fg" aria-live="polite">
              {monthName}
            </span>
            <button
              type="button"
              className={arrowClasses}
              disabled={!canGoForward}
              onClick={() => showMonth(addMonths(month, 1))}
              aria-label={t('calendar.next')}
              title={t('calendar.next')}
            >
              <Icon name="chevronRight" />
            </button>
          </div>
        </div>
      </div>

      {calendarQuery.isError ? (
        <ErrorState
          message={t('calendar.loadError', { error: (calendarQuery.error as Error).message })}
          onRetry={() => calendarQuery.refetch()}
        />
      ) : (
        <div className="grid grid-cols-1 items-start gap-4 xl:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
          <Card bodyClassName="p-2 sm:p-4">
            <div className="grid grid-cols-7 gap-1 pb-1.5 sm:gap-1.5" aria-hidden="true">
              {weekdays.map((weekday, index) => (
                <span key={index} className="px-1 text-[11px] text-fg-subtle">
                  <span className="sm:hidden">{weekday.narrow}</span>
                  <span className="hidden sm:inline">{weekday.short}</span>
                </span>
              ))}
            </div>
            <div
              role="group"
              aria-label={t('calendar.gridLabel', { month: monthName })}
              aria-busy={calendarQuery.isFetching}
              className={clsx('grid grid-cols-7 gap-1 sm:gap-1.5', calendarQuery.isPlaceholderData && 'opacity-60')}
              onKeyDown={onGridKeyDown}
            >
              {cells.map((day, index) => {
                if (!day) return <span key={`blank-${index}`} aria-hidden="true" />
                const entry = byDay.get(day)
                const future = day > today
                const isToday = day === today
                const mark = markOf(entry)
                const seconds = entry?.seconds ?? 0
                const label = [
                  formatDay(day, language, { weekday: 'long', day: 'numeric', month: 'long' }),
                  future ? null : seconds > 0 ? formatDurationCompact(seconds) : t('calendar.nothing'),
                  mark ? t(`calendar.mark.${mark}` as MessageKey) : null,
                ]
                  .filter(Boolean)
                  .join(' · ')
                return (
                  <button
                    key={day}
                    type="button"
                    data-day={day}
                    disabled={future}
                    onClick={() => selectDay(day)}
                    aria-pressed={day === selected}
                    aria-current={isToday ? 'date' : undefined}
                    aria-label={label}
                    title={label}
                    className={clsx(
                      'flex min-h-14 min-w-0 flex-col gap-1 rounded-control border p-1 text-left transition-colors sm:min-h-[5.5rem] sm:gap-1.5 sm:p-2',
                      day === selected
                        ? 'border-fg-muted bg-ink-800'
                        : isToday
                          ? 'border-accent/70 hover:bg-ink-800'
                          : 'border-ink-700 hover:border-ink-600 hover:bg-ink-800',
                      future && 'opacity-40',
                    )}
                  >
                    <span className="flex items-center justify-between gap-1">
                      <span
                        className={clsx(
                          'tabular text-xs leading-5',
                          isToday ? 'rounded-full bg-accent px-1.5 font-bold text-on-accent' : 'text-fg-muted',
                        )}
                      >
                        {Number(day.slice(8))}
                      </span>
                      {mark && <GoalMark mark={mark} />}
                    </span>
                    <span
                      aria-hidden="true"
                      className="h-3 w-full rounded-[4px] sm:h-6"
                      style={{ backgroundColor: entry ? shade(level(seconds)) : 'var(--color-ink-800)' }}
                    />
                    <span className="tabular hidden h-4 truncate text-[11px] text-fg-muted sm:block">
                      {seconds > 0 ? formatDurationCompact(seconds) : ''}
                    </span>
                  </button>
                )
              })}
            </div>

            <div className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-2 text-[11px] text-fg-subtle">
              <span className="flex items-center gap-1.5">
                <span>{t('calendar.less')}</span>
                {Array.from({ length: LEVELS + 1 }, (_, index) => (
                  <i key={index} aria-hidden="true" className="h-3 w-3 rounded-[3px]" style={{ backgroundColor: shade(index) }} />
                ))}
                <span>{t('calendar.more')}</span>
              </span>
              <span>{t('calendar.scaleNote')}</span>
              {data && data.goals.length > 0 && (
                <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
                  {(['reached', 'missed', 'open'] as const).map((mark) => (
                    <span key={mark} className="flex items-center gap-1">
                      <GoalMark mark={mark} className="h-3 w-3" />
                      {t(`calendar.mark.${mark}` as MessageKey)}
                    </span>
                  ))}
                </span>
              )}
            </div>
          </Card>

          <div ref={panelRef} className="scroll-mt-4">
            {selected ? (
              <DayPanel
                key={selected}
                day={selected}
                entry={byDay.get(selected)}
                goals={data?.goals ?? []}
                loading={!data || calendarQuery.isPlaceholderData}
                future={selected > today}
                onOpenProject={(project) =>
                  navigate(`/summary?${new URLSearchParams({ from: selected, to: addDays(selected, 1), project })}`)
                }
              />
            ) : (
              <Card>
                <EmptyState message={t('calendar.pickDay')} />
              </Card>
            )}
          </div>
        </div>
      )}
    </div>
  )
}

type DayPanelProps = {
  day: string
  entry: CalendarDay | undefined
  goals: CalendarResponse['goals']
  loading: boolean
  future: boolean
  onOpenProject: (project: string) => void
}

function DayPanel({ day, entry, goals, loading, future, onOpenProject }: DayPanelProps) {
  const t = useT()
  const language = useLanguage()
  const blocksQuery = useBlocks({ from: day, to: addDays(day, 1) }, !future)
  const blocks = blocksQuery.data?.blocks ?? []
  const projects = entry?.projects ?? []

  // The day's projects by rank first, so the timeline and the list agree; a block
  // of a project the summary does not list gets the next slot.
  const colors = useMemo(() => {
    const map = projectColors(projects)
    for (const block of blocks) {
      if (!map.has(block.project)) map.set(block.project, colorFor(block.project, map.size))
    }
    return map
  }, [projects, blocks])

  const seconds = entry?.seconds ?? 0
  const goalById = new Map(goals.map((goal) => [goal.id, goal]))

  return (
    <Card
      // Short forms: the card title does not wrap, and on a phone it shares the row with the link.
      title={formatDay(day, language, { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric' })}
      meta={
        seconds > 0 && blocksQuery.data
          ? t('today.meta', { time: formatDurationCompact(seconds), sessions: blocksQuery.data.sessions })
          : undefined
      }
      actions={
        !future && (
          <Link
            to={`/summary?${new URLSearchParams({ from: day, to: addDays(day, 1) })}`}
            className="text-xs whitespace-nowrap text-accent transition-colors hover:text-fg"
          >
            {t('calendar.openDashboard')}
          </Link>
        )
      }
    >
      {future ? (
        <EmptyState message={t('calendar.future')} />
      ) : loading ? (
        <LoadingRows rows={4} />
      ) : (
        <div className="space-y-5">
          {entry && entry.goals.length > 0 && (
            <section>
              <h3 className="eyebrow mb-2">{t('calendar.goals')}</h3>
              <ul className="space-y-1.5">
                {entry.goals.map((result) => {
                  const goal = goalById.get(result.id)
                  if (!goal) return null
                  return (
                    <li key={result.id} className="flex items-center gap-2 text-sm">
                      <GoalMark mark={result.state} />
                      <span className="min-w-0 flex-1 truncate text-fg">{goal.title || goalDescription(goal, t)}</span>
                      <span className="tabular shrink-0 text-xs text-fg-muted">
                        {t('calendar.goalProgress', {
                          time: formatDurationCompact(result.seconds),
                          target: formatDurationCompact(goal.target_seconds),
                        })}
                        <span className="ml-2 text-fg-subtle">{t(`goals.state.${result.state}` as MessageKey)}</span>
                      </span>
                    </li>
                  )
                })}
              </ul>
            </section>
          )}

          <section>
            <h3 className="eyebrow mb-2">{t('calendar.timeline')}</h3>
            {blocksQuery.isPending ? (
              <Skeleton className="h-20" />
            ) : blocksQuery.isError ? (
              <ErrorState message={t('calendar.timelineError')} onRetry={() => blocksQuery.refetch()} />
            ) : blocks.length === 0 ? (
              <EmptyState message={t('calendar.dayEmpty')} />
            ) : (
              <TodayTimeline from={blocksQuery.data.from} blocks={blocks} colors={colors} />
            )}
          </section>

          {projects.length > 0 && (
            <section>
              <h3 className="eyebrow mb-2">{t('calendar.projects')}</h3>
              <RankedBars items={projects} formatValue={formatDurationCompact} onSelect={onOpenProject} />
            </section>
          )}

          {seconds > 0 && <DaySessions day={day} colors={colors} />}

          <DayCommits day={day} />
        </div>
      )}
    </Card>
  )
}

/** Commits shown before the list folds. */
const DAY_COMMITS_SHOWN = 8

/**
 * The day's commits on the default branches with the coding time each one took. Only
 * there when GitHub is connected and a repo is picked; a day without commits says so,
 * because commits can land on a day without coding time and the reverse.
 */
function DayCommits({ day }: { day: string }) {
  const t = useT()
  const [expanded, setExpanded] = useState(false)
  const range = useMemo(() => ({ from: day, to: addDays(day, 1) }), [day])
  const stateQuery = useGitHub()
  const state = stateQuery.data
  const ready = !!state?.enabled && state.connected && state.repos.length > 0
  const query = useGitHubStats(range, ready)
  if (!ready) return null

  const commits = query.data?.commits ?? []
  const folds = commits.length > DAY_COMMITS_SHOWN
  const shown = expanded || !folds ? commits : commits.slice(0, DAY_COMMITS_SHOWN)

  return (
    <section>
      <div className="mb-2 flex items-baseline gap-3">
        <h3 className="eyebrow">{t('calendar.commits')}</h3>
        <Link
          to={`/github?${new URLSearchParams(range)}`}
          className="ml-auto text-xs whitespace-nowrap text-accent transition-colors hover:text-fg"
        >
          {t('calendar.commitsOpen')}
        </Link>
      </div>
      {query.isPending ? (
        <LoadingRows rows={2} />
      ) : query.isError ? (
        <ErrorState message={t('calendar.commitsError')} onRetry={() => query.refetch()} />
      ) : commits.length === 0 ? (
        <EmptyState message={t('calendar.commitsEmpty')} />
      ) : (
        <>
          <CommitRows commits={shown} showRepo={(state?.repos.length ?? 0) > 1} />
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
    </section>
  )
}

/** Sessions shown before the list folds; a busy day has two dozen. */
const DAY_SESSIONS_SHOWN = 8
/** The api's largest page; one day never comes near it. */
const DAY_SESSIONS_PAGE = 200

/**
 * The day's sessions in time order, like the timeline above them. A busy day folds to
 * its longest sessions (still in time order), so the main work is never hidden behind
 * a run of short ones.
 */
function DaySessions({ day, colors }: { day: string; colors: Map<string, string> }) {
  const t = useT()
  const [expanded, setExpanded] = useState(false)
  const range = useMemo(() => ({ from: day, to: addDays(day, 1) }), [day])
  const query = useSessions(range, 1, DAY_SESSIONS_PAGE)
  // The api lists newest first.
  const sessions = useMemo(() => [...(query.data?.items ?? [])].reverse(), [query.data])
  const longest = useMemo(() => {
    const picked = new Set(
      [...sessions].sort((a, b) => b.seconds - a.seconds).slice(0, DAY_SESSIONS_SHOWN),
    )
    return sessions.filter((session) => picked.has(session))
  }, [sessions])
  const total = query.data?.total_sessions ?? 0
  const folds = sessions.length > DAY_SESSIONS_SHOWN
  const shown = expanded || !folds ? sessions : longest

  return (
    <section>
      <div className="mb-2 flex items-baseline gap-3">
        <h3 className="eyebrow">{t('calendar.sessions')}</h3>
        <Link
          to={`/sessions?${new URLSearchParams(range)}`}
          className="ml-auto text-xs whitespace-nowrap text-accent transition-colors hover:text-fg"
        >
          {t('calendar.sessionsOpen')}
        </Link>
      </div>
      {folds && !expanded && (
        <p className="-mt-1 mb-2 text-[11px] text-fg-subtle">
          {t('calendar.sessionsLongest', { shown: DAY_SESSIONS_SHOWN, n: total })}
        </p>
      )}
      {query.isPending ? (
        <LoadingRows rows={3} />
      ) : query.isError ? (
        <ErrorState message={t('calendar.sessionsError')} onRetry={() => query.refetch()} />
      ) : sessions.length === 0 ? (
        <EmptyState message={t('calendar.sessionsEmpty')} />
      ) : (
        <>
          <CompactSessionList sessions={shown} colors={colors} />
          {folds && (
            <button
              type="button"
              onClick={() => setExpanded((value) => !value)}
              aria-expanded={expanded}
              className="mt-2 text-xs text-fg-muted transition-colors hover:text-fg"
            >
              {expanded ? t('calendar.sessionsFewer') : t('calendar.sessionsAll', { n: total })}
            </button>
          )}
        </>
      )}
    </section>
  )
}
