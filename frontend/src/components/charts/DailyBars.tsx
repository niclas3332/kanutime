import { useMemo, useState } from 'react'

import { colorFor, OTHER_COLOR } from '@/lib/colors'
import { formatDateShort, formatDurationCompact } from '@/lib/format'
import type { TimelineItem } from '@/api/types'
import { useLanguage, useT } from '@/i18n'

const PLOT_HEIGHT_REM = 11

/**
 * Pick a round tick step so the axis reads in whole or half hours rather than in
 * whatever the maximum happens to be.
 */
function axisTicks(maxSeconds: number): { seconds: number; label: string }[] {
  const HOUR = 3600
  const steps = [0.25, 0.5, 1, 2, 3, 4, 6, 8, 12, 24, 48]
  const target = 4
  const step = (steps.find((s) => maxSeconds / (s * HOUR) <= target) ?? steps[steps.length - 1]) * HOUR

  const ticks: { seconds: number; label: string }[] = []
  for (let value = 0; value <= maxSeconds + 1; value += step) {
    // The baseline reads as a plain zero; a unit on it is noise.
    ticks.push({ seconds: value, label: value === 0 ? '0' : formatDurationCompact(value) })
  }
  return ticks
}

/**
 * One stacked column per day, segmented by project.
 *
 * Built from divs rather than a canvas so every segment is a real focusable element
 * with a label - which matters more here than the extra polish a chart library adds.
 */
export function DailyBars({ items, colors }: { items: TimelineItem[]; colors?: Map<string, string> }) {
  const t = useT()
  const language = useLanguage()
  const [hovered, setHovered] = useState<{ date: string; project: string; seconds: number } | null>(
    null,
  )

  const { days, scaleMax, ticks, projectColor } = useMemo(() => {
    const totals = new Map<string, number>()
    for (const day of items) {
      for (const project of day.projects) {
        totals.set(project.name, (totals.get(project.name) ?? 0) + project.seconds)
      }
    }
    const ranked = [...totals.entries()].sort((a, b) => b[1] - a[1]).map(([name]) => name)
    // Given colours keep a project's colour the same across every chart on the page.
    const projectColor = new Map(
      ranked.map((name, index) => [name, colors ? (colors.get(name) ?? OTHER_COLOR) : colorFor(name, index)]),
    )

    const days = items.map((day) => ({
      date: day.date,
      total: day.projects.reduce((sum, p) => sum + p.seconds, 0),
      projects: [...day.projects].sort((a, b) => b.seconds - a.seconds),
    }))

    const max = Math.max(...days.map((d) => d.total), 1)
    const ticks = axisTicks(max)
    // Extend the scale to the top tick so the tallest column meets a gridline.
    const scaleMax = Math.max(max, ticks[ticks.length - 1]?.seconds ?? max)

    return { days, scaleMax, ticks, projectColor }
  }, [items, colors])

  // Long ranges get narrow gaps and fewer date labels: at most about seven labels, so
  // they stay apart on a phone screen too.
  const columnGap = days.length > 14 ? 'gap-[3px]' : 'gap-2'
  const labelEvery = days.length <= 8 ? 1 : Math.ceil(days.length / 7)
  // A phone fits about half as many labels: below sm every second of them stays
  // empty, so neighbouring dates do not run into each other.
  const phoneEvery = labelEvery * 2
  // The last column's label is aligned to the right edge where it would stick out of
  // the chart: on phones always, on wider screens when the columns are narrow.
  const lastAlign = days.length <= 8 ? 'justify-center max-sm:justify-end' : 'justify-end'

  return (
    <div>
      <div className="tabular mb-3 h-5 text-xs" aria-live="polite" role="status">
        {hovered ? (
          <>
            <span className="text-fg">{hovered.project}</span>
            <span className="px-1.5 text-fg-subtle">·</span>
            <span className="text-fg-muted">{formatDateShort(hovered.date, language)}</span>
            <span className="px-1.5 text-fg-subtle">·</span>
            <span className="text-fg-muted">{formatDurationCompact(hovered.seconds)}</span>
          </>
        ) : (
          <span className="text-fg-subtle">{t('chart.hoverHint')}</span>
        )}
      </div>

      <div className="flex gap-2">
        {/* Value axis: labelled ticks, with gridlines carried across the plot. */}
        <div
          className="tabular relative w-12 shrink-0 text-right text-[10px] text-fg-subtle"
          style={{ height: `${PLOT_HEIGHT_REM}rem` }}
          aria-hidden="true"
        >
          {ticks.map((tick) => (
            <span
              key={tick.seconds}
              className="absolute right-0 -translate-y-1/2 pr-1"
              style={{ bottom: `${(tick.seconds / scaleMax) * 100}%` }}
            >
              {tick.label}
            </span>
          ))}
        </div>

        <div className="relative min-w-0 flex-1" style={{ height: `${PLOT_HEIGHT_REM}rem` }}>
          {ticks.map((tick) => (
            <span
              key={tick.seconds}
              aria-hidden="true"
              className="absolute inset-x-0 border-t border-ink-800"
              style={{ bottom: `${(tick.seconds / scaleMax) * 100}%` }}
            />
          ))}

          <div
            className={`absolute inset-0 flex items-end justify-center ${columnGap}`}
            onMouseLeave={() => setHovered(null)}
          >
            {days.map((day) => (
              // 2px between stacked segments so adjacent projects stay separable, and
              // a width cap so a short range does not turn into slabs of colour. No
              // minimum width: a month must fit a phone screen without scrolling.
              <div
                key={day.date}
                className="flex h-full min-w-0 max-w-20 flex-1 flex-col justify-end gap-[2px]"
              >
                {day.projects.map((project) => {
                  const height = (project.seconds / scaleMax) * 100
                  if (height <= 0) return null
                  return (
                    <button
                      key={project.name}
                      type="button"
                      className="w-full rounded-[2px] transition-[filter] hover:brightness-125 focus-visible:brightness-125"
                      style={{
                        height: `${height}%`,
                        minHeight: '2px',
                        backgroundColor: projectColor.get(project.name),
                      }}
                      onMouseEnter={() =>
                        setHovered({ date: day.date, project: project.name, seconds: project.seconds })
                      }
                      onFocus={() =>
                        setHovered({ date: day.date, project: project.name, seconds: project.seconds })
                      }
                      aria-label={`${project.name}, ${formatDateShort(day.date, language)}, ${formatDurationCompact(project.seconds)}`}
                    />
                  )
                })}
              </div>
            ))}
          </div>
        </div>
      </div>

      <div className="tabular mt-1 flex gap-2 overflow-hidden pl-14 text-[10px] text-fg-subtle">
        <div className={`flex min-w-0 flex-1 justify-center ${columnGap}`}>
          {days.map((day, index) => (
            // The label may run wider than its column; the columns between two labels
            // are empty, so it overflows into them.
            <div
              key={day.date}
              className={`flex min-w-0 max-w-20 flex-1 whitespace-nowrap ${index === days.length - 1 ? lastAlign : 'justify-center'} ${index % phoneEvery !== 0 ? 'max-sm:invisible' : ''}`}
            >
              {index % labelEvery === 0 ? formatDateShort(day.date, language) : ''}
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}
