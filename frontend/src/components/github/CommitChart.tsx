import { useMemo, useState } from 'react'
import clsx from 'clsx'

import type { GitHubStats } from '@/api/types'
import { OTHER_COLOR } from '@/lib/colors'
import { formatDurationCompact } from '@/lib/format'
import { useLanguage, useT } from '@/i18n'

const LINKED_COLOR = 'var(--color-accent)'
const COMMIT_COLOR = 'var(--color-violet)'
const TIME_HEIGHT_REM = 9
const COMMIT_HEIGHT_REM = 3.5

type Day = GitHubStats['daily'][number]

/** Round hour steps for the time axis, so it reads in whole or half hours. */
function timeTicks(maxSeconds: number): number[] {
  const steps = [0.25, 0.5, 1, 2, 3, 4, 6, 8, 12, 24, 48].map((h) => h * 3600)
  const step = steps.find((s) => maxSeconds / s <= 3) ?? steps[steps.length - 1]
  const ticks: number[] = []
  for (let value = 0; value <= maxSeconds + 1; value += step) ticks.push(value)
  if (ticks[ticks.length - 1] < maxSeconds) ticks.push(ticks[ticks.length - 1] + step)
  return ticks
}

/**
 * Coding time per day (linked projects and the rest, stacked) above the number of
 * commits per day, on one shared day axis. Two plots instead of one with two value
 * axes: hours and counts cannot share a scale, and a second axis invites reading
 * the crossing of two lines as meaningful.
 */
export function CommitChart({ days }: { days: Day[] }) {
  const t = useT()
  const language = useLanguage()
  const [active, setActive] = useState<Day | null>(null)

  const { ticks, timeMax, commitMax } = useMemo(() => {
    const max = Math.max(...days.map((d) => d.seconds), 1)
    const ticks = timeTicks(max)
    return {
      ticks,
      timeMax: ticks[ticks.length - 1] || max,
      commitMax: Math.max(...days.map((d) => d.commits), 1),
    }
  }, [days])

  const dense = days.length > 45
  // At most about six date labels: they have to fit a phone screen without overlapping.
  const labelEvery = days.length <= 7 ? 1 : days.length <= 14 ? 2 : Math.ceil(days.length / 6)
  const dayLabel = (date: string, long = false) =>
    new Date(date).toLocaleDateString(language, long ? { weekday: 'short', day: 'numeric', month: 'short' } : { day: 'numeric', month: 'short' })
  const commitsText = (n: number) => t(n === 1 ? 'github.commitOne' : 'github.commitMany', { n })

  return (
    <div>
      <div className="tabular mb-3 min-h-5 text-xs" role="status" aria-live="polite">
        {active ? (
          <>
            <span className="text-fg">{dayLabel(active.date, true)}</span>
            <span className="px-1.5 text-fg-subtle">·</span>
            <span className="text-fg-muted">
              {t('github.chart.day', {
                coded: formatDurationCompact(active.seconds),
                linked: formatDurationCompact(active.linked_seconds),
              })}
            </span>
            <span className="px-1.5 text-fg-subtle">·</span>
            <span className="text-fg-muted">{commitsText(active.commits)}</span>
          </>
        ) : (
          <span className="text-fg-subtle">{t('github.chart.hint')}</span>
        )}
      </div>

      <div className="flex gap-2 pt-2" role="group" aria-label={t('github.chart.label')}>
        <div className="tabular relative w-10 shrink-0 text-right text-[10px] text-fg-subtle" aria-hidden="true">
          <div className="relative" style={{ height: `${TIME_HEIGHT_REM}rem` }}>
            {ticks.map((tick) => (
              <span key={tick} className="absolute right-0 -translate-y-1/2 pr-1" style={{ bottom: `${(tick / timeMax) * 100}%` }}>
                {tick === 0 ? '0' : formatDurationCompact(tick)}
              </span>
            ))}
          </div>
          <div className="relative mt-2" style={{ height: `${COMMIT_HEIGHT_REM}rem` }}>
            <span className="absolute top-0 right-0 pr-1">{commitMax}</span>
            <span className="absolute right-0 bottom-0 translate-y-1/2 pr-1">0</span>
          </div>
        </div>

        <div className="relative min-w-0 flex-1" onMouseLeave={() => setActive(null)}>
          <div className="pointer-events-none absolute inset-x-0 top-0" style={{ height: `${TIME_HEIGHT_REM}rem` }} aria-hidden="true">
            {ticks.map((tick) => (
              <span key={tick} className="absolute inset-x-0 border-t border-ink-800" style={{ bottom: `${(tick / timeMax) * 100}%` }} />
            ))}
          </div>
          <div className={clsx('relative flex', dense ? 'gap-px' : 'gap-1')}>
            {days.map((day) => {
              const other = Math.max(day.seconds - day.linked_seconds, 0)
              const label = `${dayLabel(day.date, true)}: ${t('github.chart.day', {
                coded: formatDurationCompact(day.seconds),
                linked: formatDurationCompact(day.linked_seconds),
              })}, ${commitsText(day.commits)}`
              return (
                <button
                  key={day.date}
                  type="button"
                  className={clsx(
                    'group flex min-w-0 flex-1 flex-col rounded-[3px] outline-none focus-visible:bg-ink-800',
                    active?.date === day.date && 'bg-ink-800/60',
                  )}
                  onMouseEnter={() => setActive(day)}
                  onFocus={() => setActive(day)}
                  onBlur={() => setActive(null)}
                  aria-label={label}
                >
                  <span className="flex w-full flex-col justify-end gap-px" style={{ height: `${TIME_HEIGHT_REM}rem` }}>
                    {other > 0 && (
                      <span
                        className="w-full rounded-t-[2px]"
                        style={{ height: `${(other / timeMax) * 100}%`, minHeight: 2, backgroundColor: OTHER_COLOR }}
                      />
                    )}
                    {day.linked_seconds > 0 && (
                      <span
                        className={clsx('w-full', other > 0 ? '' : 'rounded-t-[2px]')}
                        style={{ height: `${(day.linked_seconds / timeMax) * 100}%`, minHeight: 2, backgroundColor: LINKED_COLOR }}
                      />
                    )}
                  </span>
                  <span className="mt-2 flex w-full flex-col justify-end border-t border-ink-700" style={{ height: `${COMMIT_HEIGHT_REM}rem` }}>
                    {day.commits > 0 && (
                      <span
                        className="w-full rounded-t-[2px]"
                        style={{ height: `${(day.commits / commitMax) * 100}%`, minHeight: 3, backgroundColor: COMMIT_COLOR }}
                      />
                    )}
                  </span>
                </button>
              )
            })}
          </div>
          <div className={clsx('tabular mt-1 flex text-[10px] text-fg-subtle', dense ? 'gap-px' : 'gap-1')} aria-hidden="true">
            {days.map((day, index) => (
              <span
                key={day.date}
                className={clsx(
                  'flex min-w-0 flex-1 overflow-visible whitespace-nowrap',
                  // The last label grows to the left, so it stays inside the card.
                  index === days.length - 1 ? 'justify-end' : 'justify-center',
                )}
              >
                {index % labelEvery === 0 ? dayLabel(day.date) : ''}
              </span>
            ))}
          </div>
        </div>
      </div>

      <div className="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-xs text-fg-muted">
        {[
          { color: LINKED_COLOR, label: t('github.chart.linked') },
          { color: OTHER_COLOR, label: t('github.chart.other') },
          { color: COMMIT_COLOR, label: t('github.chart.commits') },
        ].map((entry) => (
          <span key={entry.label} className="flex items-center gap-1.5">
            <i aria-hidden="true" className="inline-block h-2.5 w-2.5 rounded-[3px]" style={{ backgroundColor: entry.color }} />
            {entry.label}
          </span>
        ))}
      </div>
    </div>
  )
}
