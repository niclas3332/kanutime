import { useMemo, type ReactNode } from 'react'
import { useSearchParams } from 'react-router'

import { useInsights } from '@/api/queries'
import type { InsightsResponse, SummaryItem } from '@/api/types'
import { addDays, currentInterval, toApiParams } from '@/lib/interval'
import { formatDate, formatDateShort, formatDurationCompact, formatPercent, formatWeekdayName } from '@/lib/format'
import { Card } from '@/components/ui/Card'
import { Delta } from '@/components/ui/Delta'
import { EmptyState, ErrorState, LoadingRows, Skeleton } from '@/components/ui/State'
import { RangePicker } from '@/components/ui/RangePicker'
import { useLanguage, useT, type MessageKey, type Translate } from '@/i18n'
import { StatTile } from '@/components/ui/StatTile'
import { RankedBars } from '@/components/charts/RankedBars'
import { Heatmap } from '@/components/charts/Heatmap'
import { WeekdayBars } from '@/components/charts/WeekdayBars'
import { SplitBar, aiHumanParts } from '@/components/charts/SplitBar'
import { formatPeriod } from '@/components/dashboard/shared'

/** Url params of the comparison: `compare=1` opens it, cmp_from/cmp_to pick period B (to exclusive). */
const COMPARE = 'compare'
const CMP_FROM = 'cmp_from'
const CMP_TO = 'cmp_to'

export function InsightsPage() {
  const [search, setSearch] = useSearchParams()
  const params = useMemo(() => toApiParams(search), [search])
  const query = useInsights(params)
  const t = useT()
  const language = useLanguage()
  const comparing = search.get(COMPARE) === '1'

  function setCompare(open: boolean) {
    const next = new URLSearchParams(search)
    if (open) next.set(COMPARE, '1')
    else {
      next.delete(COMPARE)
      next.delete(CMP_FROM)
      next.delete(CMP_TO)
    }
    setSearch(next)
  }

  if (query.isError) {
    return (
      <ErrorState
        message={t('insights.loadError', { error: (query.error as Error).message })}
        onRetry={() => query.refetch()}
      />
    )
  }

  const data = query.data
  const daysWord = (n: number) => (n === 1 ? t('insights.day') : t('insights.days'))

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="text-3xl font-extrabold tracking-tight text-fg">{t('nav.insights')}</h1>
        <div className="ml-auto flex flex-wrap items-center gap-2">
          {!comparing && (
            <button
              type="button"
              onClick={() => setCompare(true)}
              className="h-[38px] rounded-[11px] border border-ink-700 px-3 text-sm text-fg-muted transition-colors hover:border-ink-600 hover:text-fg"
            >
              {t('insights.compare.open')}
            </button>
          )}
          <RangePicker periodStart={data?.from} />
        </div>
      </div>

      {query.isPending || !data ? (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
          {Array.from({ length: 5 }, (_, i) => (
            <Skeleton key={i} className="h-[4.75rem]" />
          ))}
        </div>
      ) : (
        <>
          {comparing && <ComparePanel a={data} onClose={() => setCompare(false)} />}

          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
            <StatTile
              label={t('insights.totalTime')}
              value={formatDurationCompact(data.total_seconds)}
              note={data.day_count === 1 ? t('insights.acrossOneDay') : t('insights.acrossDays', { n: data.day_count })}
              emphasis
            />
            <StatTile
              label={t('kpi.dailyAverage')}
              value={formatDurationCompact(data.daily_average)}
              note={t('insights.everyDayInRange')}
            />
            <StatTile
              label={t('insights.daysCoded')}
              value={`${data.active_days}`}
              note={
                data.day_count > 0
                  ? t('insights.ofRange', { share: Math.round((data.active_days / data.day_count) * 100) })
                  : undefined
              }
            />
            <StatTile
              label={t('insights.currentStreak')}
              value={`${data.streak.current}`}
              note={daysWord(data.streak.current)}
            />
            <StatTile
              label={t('insights.longestStreak')}
              value={`${data.streak.longest}`}
              note={
                data.streak.longest_start && data.streak.longest_end
                  ? `${formatDate(data.streak.longest_start, language)} – ${formatDate(data.streak.longest_end, language)}`
                  : daysWord(data.streak.longest)
              }
              small={Boolean(data.streak.longest_start)}
            />
          </div>

          {data.total_seconds === 0 ? (
            <Card>
              <EmptyState message={t('insights.empty')} />
            </Card>
          ) : (
            <>
              <Card
                title={t('insights.everyDay')}
                meta={
                  data.most_active_day
                    ? t('insights.busiest', {
                        date: formatDate(data.most_active_day.date, language),
                        time: formatDurationCompact(data.most_active_day.seconds),
                      })
                    : undefined
                }
              >
                <Heatmap days={data.daily} />
              </Card>

              <div className="grid items-start gap-4 lg:grid-cols-2">
                <Card title={t('insights.weekday')}>
                  <WeekdayBars weekdays={data.weekdays} />
                </Card>

                <Card title={t('insights.aiHuman')} meta={t('insights.aiHumanMeta')}>
                  {/*
                    The split is between the two categories the plugins report. Time
                    spent browsing or writing docs belongs to neither and is left out
                    rather than folded into one of them.
                  */}
                  <SplitBar parts={aiHumanParts(data.ai_seconds, data.human_seconds, formatDurationCompact)} />
                </Card>
              </div>

              <div className="grid items-start gap-4 lg:grid-cols-2 2xl:grid-cols-3">
                <Ranking title={t('breakdown.projects')} items={data.projects} />
                <Ranking title={t('breakdown.languages')} items={data.languages} colors={data.language_colors} />
                <Ranking title={t('breakdown.editors')} items={data.editors} colors={data.editor_colors} />
                <Ranking title={t('breakdown.os')} items={data.operating_systems} colors={data.os_colors} />
                <Ranking title={t('breakdown.machines')} items={data.machines} />
                <Ranking title={t('breakdown.categories')} items={data.categories} />
              </div>
            </>
          )}
        </>
      )}
    </div>
  )
}

function Ranking({ title, items, colors }: { title: string; items: SummaryItem[]; colors?: Record<string, string> }) {
  const t = useT()
  return (
    <Card title={title} meta={items.length > 0 ? t('insights.top', { n: items.length }) : undefined}>
      <RankedBars items={items} identityColors={colors} initialLimit={10} />
    </Card>
  )
}

/** "+1h 5m" / "−20m": the plain difference next to the relative change. */
function signedDuration(diff: number): string {
  if (Math.abs(diff) < 60) return '±0m'
  return `${diff > 0 ? '+' : '−'}${formatDurationCompact(Math.abs(diff))}`
}

function signedPoints(diff: number, t: Translate): string {
  const points = Math.round(diff * 100)
  return t('insights.compare.points', { n: points === 0 ? '±0' : `${points > 0 ? '+' : '−'}${Math.abs(points)}` })
}

function aiTimeShare(data: InsightsResponse): number | undefined {
  const total = data.ai_seconds + data.human_seconds
  return total > 0 ? data.ai_seconds / total : undefined
}

/**
 * Period A is the range picked above; period B is the period before it, or any range
 * the user picks. Every figure is shown for both, side by side, with the change of A
 * against B.
 */
function ComparePanel({ a, onClose }: { a: InsightsResponse; onClose: () => void }) {
  const t = useT()
  const language = useLanguage()
  const [search, setSearch] = useSearchParams()

  const customFrom = search.get(CMP_FROM)
  const customTo = search.get(CMP_TO)
  const custom = Boolean(customFrom && customTo)
  const previousFrom = a.previous?.from
  const previousTo = a.previous?.to
  const bParams = useMemo((): Record<string, string> => {
    if (customFrom && customTo) return { from: customFrom, to: customTo }
    if (previousFrom && previousTo) return { from: previousFrom, to: previousTo }
    return {}
  }, [customFrom, customTo, previousFrom, previousTo])
  const hasB = Boolean(bParams.from)
  const bQuery = useInsights(bParams, hasB)
  const b = hasB ? bQuery.data : undefined
  // Picked days are plain dates in local time; read them as local midnight.
  const bLabel = custom
    ? formatPeriod(`${customFrom}T00:00:00`, `${customTo}T00:00:00`, language)
    : previousFrom && previousTo
      ? formatPeriod(previousFrom, previousTo, language)
      : '—'

  const interval = currentInterval(search)
  const aName = interval ? t(`range.${interval}` as MessageKey) : t('dashboard.customRange')

  function pickB(from: string, lastDay: string) {
    const next = new URLSearchParams(search)
    next.set(CMP_FROM, from)
    // The field asks for the last day; the api wants the day after it.
    next.set(CMP_TO, addDays(lastDay, 1))
    setSearch(next)
  }

  function usePrevious() {
    const next = new URLSearchParams(search)
    next.delete(CMP_FROM)
    next.delete(CMP_TO)
    setSearch(next)
  }

  return (
    <Card
      title={t('insights.compare.title')}
      actions={
        <button type="button" onClick={onClose} className="text-xs text-fg-subtle transition-colors hover:text-fg">
          {t('insights.compare.close')}
        </button>
      }
    >
      <div className="grid gap-4 md:grid-cols-2">
        <div className="min-w-0 rounded-control border border-ink-700 bg-ink-900 px-3 py-2">
          <div className="eyebrow">{t('insights.compare.a')}</div>
          <div className="tabular truncate text-sm font-bold text-fg">{formatPeriod(a.from, a.to, language)}</div>
          <div className="truncate text-xs text-fg-subtle">
            {aName} · {t('insights.compare.aHint')}
          </div>
        </div>
        <div className="min-w-0 rounded-control border border-ink-700 bg-ink-900 px-3 py-2">
          <div className="eyebrow">{t('insights.compare.b')}</div>
          <div className="tabular truncate text-sm font-bold text-fg">{bLabel}</div>
          <div className="truncate text-xs text-fg-subtle">
            {custom ? t('insights.compare.bCustom') : hasB ? t('insights.compare.bPrevious') : ''}
          </div>
          <form
            key={`${customFrom}-${customTo}`}
            className="mt-2 flex flex-wrap items-end gap-2"
            onSubmit={(event) => {
              event.preventDefault()
              const form = new FormData(event.currentTarget)
              const from = String(form.get('from') ?? '')
              const last = String(form.get('to') ?? '')
              if (from && last && last >= from) pickB(from, last)
            }}
          >
            <label className="min-w-0 flex-1 basis-32 text-xs text-fg-muted">
              {t('range.start')}
              <input
                name="from"
                type="date"
                required
                defaultValue={customFrom ?? ''}
                className="mt-0.5 block w-full rounded-control border border-ink-700 bg-ink-800 px-2 py-1 text-sm text-fg"
              />
            </label>
            <label className="min-w-0 flex-1 basis-32 text-xs text-fg-muted">
              {t('range.end')}
              <input
                name="to"
                type="date"
                required
                defaultValue={customTo ? addDays(customTo, -1) : ''}
                className="mt-0.5 block w-full rounded-control border border-ink-700 bg-ink-800 px-2 py-1 text-sm text-fg"
              />
            </label>
            <button
              type="submit"
              className="rounded-control bg-accent px-3 py-1.5 text-xs font-semibold text-on-accent transition hover:brightness-110"
            >
              {t('insights.compare.apply')}
            </button>
            {custom && a.previous && (
              <button
                type="button"
                onClick={usePrevious}
                className="rounded-control border border-ink-700 px-3 py-1.5 text-xs text-fg-muted transition-colors hover:text-fg"
              >
                {t('insights.compare.usePrevious')}
              </button>
            )}
          </form>
        </div>
      </div>

      <div className="mt-4">
        {!hasB ? (
          <EmptyState message={t('insights.compare.noPrevious')} />
        ) : bQuery.isError ? (
          <ErrorState
            message={t('insights.compare.error', { error: (bQuery.error as Error).message })}
            onRetry={() => bQuery.refetch()}
          />
        ) : !b ? (
          <LoadingRows rows={6} />
        ) : (
          <CompareTables a={a} b={b} />
        )}
      </div>
    </Card>
  )
}

function CompareTables({ a, b }: { a: InsightsResponse; b: InsightsResponse }) {
  const t = useT()
  const language = useLanguage()
  const aShare = aiTimeShare(a)
  const bShare = aiTimeShare(b)
  const busiest = (data: InsightsResponse) =>
    data.most_active_day && data.most_active_day.seconds > 0
      ? `${formatDateShort(data.most_active_day.date, language)} · ${formatDurationCompact(data.most_active_day.seconds)}`
      : '—'

  // Monday first, as in the weekday chart.
  const weekdays = [1, 2, 3, 4, 5, 6, 0]
  const weekdayAverage = (data: InsightsResponse, weekday: number) =>
    data.weekdays.find((day) => day.weekday === weekday)?.average_seconds ?? 0

  return (
    <div className="space-y-5">
      <CompareTable>
        <DurationRow label={t('insights.totalTime')} a={a.total_seconds} b={b.total_seconds} />
        <DurationRow label={t('kpi.dailyAverage')} a={a.daily_average} b={b.daily_average} />
        <CountRow label={t('insights.daysCoded')} a={a.active_days} b={b.active_days} />
        <CountRow label={t('insights.compare.dayCount')} a={a.day_count} b={b.day_count} plain />
        <CountRow label={t('insights.longestStreak')} a={a.streak.longest} b={b.streak.longest} />
        <Row
          label={t('insights.compare.aiShare')}
          a={aShare !== undefined ? formatPercent(aShare) : '—'}
          b={bShare !== undefined ? formatPercent(bShare) : '—'}
          // A share changes in percentage points; a percentage of a percentage misleads.
          change={
            aShare !== undefined && bShare !== undefined ? (
              <span className="text-fg-subtle">{signedPoints(aShare - bShare, t)}</span>
            ) : null
          }
        />
        <Row label={t('kpi.mostActiveDay')} a={busiest(a)} b={busiest(b)} change={null} />
      </CompareTable>

      <div>
        <h3 className="mb-1 text-sm font-bold text-fg">{t('insights.compare.weekdays')}</h3>
        <CompareTable head={t('insights.compare.weekday')}>
          {weekdays.map((weekday) => (
            <DurationRow
              key={weekday}
              label={formatWeekdayName(weekday, language, 'long')}
              a={weekdayAverage(a, weekday)}
              b={weekdayAverage(b, weekday)}
            />
          ))}
        </CompareTable>
      </div>

      <div className="grid gap-5 lg:grid-cols-2">
        <RankingCompare title={t('breakdown.projects')} a={a.projects} b={b.projects} />
        <RankingCompare title={t('breakdown.languages')} a={a.languages} b={b.languages} />
      </div>
    </div>
  )
}

/** The top entries of both periods, side by side. */
function RankingCompare({ title, a, b }: { title: string; a: SummaryItem[]; b: SummaryItem[] }) {
  const aMap = new Map(a.map((item) => [item.key, item.seconds]))
  const bMap = new Map(b.map((item) => [item.key, item.seconds]))
  const keys = [...new Set([...aMap.keys(), ...bMap.keys()])]
    .sort((x, y) => Math.max(aMap.get(y) ?? 0, bMap.get(y) ?? 0) - Math.max(aMap.get(x) ?? 0, bMap.get(x) ?? 0))
    .slice(0, 10)
  return (
    <div className="min-w-0">
      <h3 className="mb-1 text-sm font-bold text-fg">{title}</h3>
      <CompareTable head={title}>
        {keys.map((key) => (
          <DurationRow key={key} label={key} a={aMap.get(key) ?? 0} b={bMap.get(key) ?? 0} />
        ))}
      </CompareTable>
    </div>
  )
}

/** `head` names the first column; by default "Figure". */
function CompareTable({ head, children }: { head?: string; children: ReactNode }) {
  const t = useT()
  return (
    <table className="tabular w-full table-fixed text-xs sm:text-sm">
      <thead>
        <tr className="border-b border-ink-700 text-left text-xs text-fg-muted">
          <th scope="col" className="w-[34%] py-1.5 pr-2 font-semibold sm:w-[38%]">
            {head ?? t('insights.compare.figure')}
          </th>
          <th scope="col" className="py-1.5 pr-2 text-right font-semibold">
            A
          </th>
          <th scope="col" className="py-1.5 pr-2 text-right font-semibold">
            B
          </th>
          <th scope="col" className="py-1.5 text-right font-semibold">
            {t('insights.compare.change')}
          </th>
        </tr>
      </thead>
      <tbody>{children}</tbody>
    </table>
  )
}

function Row({ label, a, b, change }: { label: string; a: string; b: string; change: ReactNode }) {
  return (
    <tr className="border-b border-ink-800 last:border-0">
      {/* Names may be cut (the tooltip has them); figures wrap instead, a cut number is a wrong number. */}
      <th scope="row" className="truncate py-1.5 pr-2 text-left font-normal text-fg-muted" title={label}>
        {label}
      </th>
      <td className="py-1.5 pr-2 text-right break-words text-fg">{a}</td>
      <td className="py-1.5 pr-2 text-right break-words text-fg-muted">{b}</td>
      <td className="py-1.5 text-right text-xs">{change}</td>
    </tr>
  )
}

function DurationRow({ label, a, b }: { label: string; a: number; b: number }) {
  return (
    <Row
      label={label}
      a={formatDurationCompact(a)}
      b={formatDurationCompact(b)}
      change={
        <span className="flex flex-col items-end leading-tight sm:flex-row sm:justify-end sm:gap-1.5">
          <Delta current={a} previous={b} />
          <span className="text-fg-subtle">{signedDuration(a - b)}</span>
        </span>
      }
    />
  )
}

function CountRow({ label, a, b, plain = false }: { label: string; a: number; b: number; plain?: boolean }) {
  const diff = a - b
  return (
    <Row
      label={label}
      a={String(a)}
      b={String(b)}
      change={
        plain ? (
          <span className="text-fg-subtle">{diff === 0 ? '±0' : `${diff > 0 ? '+' : '−'}${Math.abs(diff)}`}</span>
        ) : (
          <span className="flex flex-col items-end leading-tight sm:flex-row sm:justify-end sm:gap-1.5">
            <Delta current={a} previous={b} />
            <span className="text-fg-subtle">{diff === 0 ? '±0' : `${diff > 0 ? '+' : '−'}${Math.abs(diff)}`}</span>
          </span>
        )
      }
    />
  )
}
