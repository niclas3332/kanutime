import { useMemo, useState } from 'react'

import { formatDate, formatDurationCompact, formatWeekdayName } from '@/lib/format'
import type { DayTotal } from '@/api/types'
import { useLanguage, useT } from '@/i18n'

export const LEVELS = 4
/** Rows run Sunday to Saturday; only Monday, Wednesday and Friday are labelled. */
const LABELLED_WEEKDAYS = new Set([1, 3, 5])

/** Below this a cell is too small to hover or read, so the grid scrolls instead. */
const MIN_CELL_PX = 8
/** Above this a short range stops looking like a calendar and starts looking like tiles. */
const MAX_CELL_PX = 14
const CELL_GAP_PX = 3

/** Width a grid of n columns needs at the given cell size. n columns have n-1 gaps. */
const gridWidth = (columns: number, cell: number) =>
  columns * cell + Math.max(columns - 1, 0) * CELL_GAP_PX

/**
 * Shading levels cut at quartiles of the days that were actually worked.
 *
 * A linear scale against the busiest day is unreadable as soon as one outlier exists:
 * against a 16 hour day, a full workday sits at half brightness. Ranking a day among
 * the user's own days is what makes the grid say something. Same rule the server-side
 * activity chart uses, so the two look alike.
 */
export function levelsFor(values: number[]): (value: number) => number {
  const active = values.filter((value) => value > 0).sort((a, b) => a - b)
  if (active.length === 0) return () => 0

  const quantile = (q: number) => {
    if (active.length === 1) return active[0]
    const position = q * (active.length - 1)
    const lower = Math.floor(position)
    const upper = Math.ceil(position)
    if (lower === upper) return active[lower]
    return active[lower] + (position - lower) * (active[upper] - active[lower])
  }

  const cuts = Array.from({ length: LEVELS - 1 }, (_, i) => quantile((i + 1) / LEVELS))
  return (value: number) => {
    if (value <= 0) return 0
    return 1 + cuts.filter((cut) => value > cut).length
  }
}

/**
 * A year grid of days, one column per week.
 *
 * Built from divs rather than an image so every cell is a real element with its own
 * title - the reason the dashboard's server-rendered chart is inlined too.
 */
export function Heatmap({ days }: { days: DayTotal[] }) {
  const t = useT()
  const language = useLanguage()
  const [hovered, setHovered] = useState<DayTotal | null>(null)

  const { weeks, level } = useMemo(() => {
    const level = levelsFor(days.map((day) => day.seconds))
    if (days.length === 0) return { weeks: [] as (DayTotal | null)[][], level }

    // Pad the first week so weekdays line up in rows.
    const leading = new Date(days[0].date).getDay()
    const cells: (DayTotal | null)[] = [...Array(leading).fill(null), ...days]

    const weeks: (DayTotal | null)[][] = []
    for (let i = 0; i < cells.length; i += 7) {
      const week = cells.slice(i, i + 7)
      while (week.length < 7) week.push(null)
      weeks.push(week)
    }
    return { weeks, level }
  }, [days])

  if (days.length === 0) return null

  return (
    <div>
      <div className="tabular mb-2 h-5 text-xs" aria-live="polite" role="status">
        {hovered ? (
          <>
            <span className="text-fg">{formatDurationCompact(hovered.seconds)}</span>
            <span className="px-1.5 text-fg-subtle">·</span>
            <span className="text-fg-muted">{formatDate(hovered.date, language)}</span>
          </>
        ) : (
          <span className="text-fg-subtle">{t('chart.hoverDay')}</span>
        )}
      </div>

      {/*
        The columns are fluid between a floor and a ceiling, rather than a fixed size.

        A fixed 12px made a year 53 columns wide - about 800px - which forced a
        horizontal scrollbar inside a 768px reading column. Letting them stretch
        without limit was worse in the other direction: a range of six weeks turned
        into a handful of enormous tiles.

        So the columns divide the available width, the grid is capped at the size the
        cells look right at, and it only scrolls once a cell would be too small to
        hover.
      */}
      <div className="overflow-x-auto pb-1">
        <div className="flex gap-2" style={{ minWidth: `${gridWidth(weeks.length, MIN_CELL_PX)}px` }}>
          <div className="grid shrink-0 grid-rows-7 gap-[3px] pt-px" aria-hidden="true">
            {Array.from({ length: 7 }, (_, weekday) => (
              <span key={weekday} className="text-[10px] leading-none text-fg-subtle">
                {LABELLED_WEEKDAYS.has(weekday) ? formatWeekdayName(weekday, language) : ''}
              </span>
            ))}
          </div>

          <div
            className="grid min-w-0 flex-1 gap-[3px]"
            style={{
              gridTemplateColumns: `repeat(${weeks.length}, minmax(0, 1fr))`,
              maxWidth: `${gridWidth(weeks.length, MAX_CELL_PX)}px`,
            }}
            onMouseLeave={() => setHovered(null)}
          >
            {weeks.map((week, weekIndex) => (
              <div key={weekIndex} className="grid grid-rows-7 gap-[3px]">
                {week.map((day, dayIndex) => (
                  <span
                    key={dayIndex}
                    className="aspect-square w-full rounded-[2px]"
                    style={{
                      backgroundColor: day
                        ? `color-mix(in oklab, var(--color-accent) ${level(day.seconds) * 25}%, var(--color-ink-800))`
                        : 'transparent',
                    }}
                    title={
                      day
                        ? t('chart.dayTitle', {
                            time: formatDurationCompact(day.seconds),
                            date: formatDate(day.date, language),
                          })
                        : undefined
                    }
                    onMouseEnter={() => day && setHovered(day)}
                  />
                ))}
              </div>
            ))}
          </div>
        </div>
      </div>

      <div className="mt-2 flex items-center gap-1.5 text-[10px] text-fg-subtle">
        <span>{t('chart.less')}</span>
        {Array.from({ length: LEVELS + 1 }, (_, index) => (
          <span
            key={index}
            className="h-3 w-3 rounded-[2px]"
            style={{
              backgroundColor: `color-mix(in oklab, var(--color-accent) ${index * 25}%, var(--color-ink-800))`,
            }}
          />
        ))}
        <span>{t('chart.more')}</span>
        <span className="ml-2">{t('chart.quartiles')}</span>
      </div>
    </div>
  )
}
