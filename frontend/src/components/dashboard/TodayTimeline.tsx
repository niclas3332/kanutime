import { useMemo, useState } from 'react'

import type { WorkBlock } from '@/api/types'
import { formatDurationCompact, formatTime } from '@/lib/format'
import { useT } from '@/i18n'
import { EmptyState } from '@/components/ui/State'

import { colorOf, ProjectLegend } from './shared'

const DAY_MS = 24 * 60 * 60 * 1000

type TodayTimelineProps = {
  /** Start of today in the user's time zone, as the api reports it. */
  from: string
  blocks: WorkBlock[]
  colors: Map<string, string>
}

/** Today as one 24-hour track: every block of work in its project's colour, plus "now". */
export function TodayTimeline({ from, blocks, colors }: TodayTimelineProps) {
  const t = useT()
  const [hovered, setHovered] = useState<WorkBlock | null>(null)
  const start = new Date(from).getTime()
  const nowPercent = ((Date.now() - start) / DAY_MS) * 100
  const projects = useMemo(() => new Set(blocks.map((block) => block.project)), [blocks])

  if (blocks.length === 0) return <EmptyState message={t('today.empty')} />

  const ticks = [0, 3, 6, 9, 12, 15, 18, 21, 24]

  return (
    <div>
      <div className="tabular mb-5 flex h-5 items-center gap-2 text-xs" aria-live="polite" role="status">
        {hovered ? (
          <>
            <span className="truncate text-fg">{hovered.project}</span>
            <span className="text-fg-subtle">·</span>
            <span className="text-fg-muted">
              {formatTime(hovered.start)} – {formatTime(hovered.end)}
            </span>
            <span className="text-fg-subtle">·</span>
            <span className="text-fg-muted">{formatDurationCompact(hovered.seconds)}</span>
          </>
        ) : (
          <span className="text-fg-subtle">{t('chart.hoverHint')}</span>
        )}
      </div>

      <div className="relative h-9 rounded-control bg-ink-900" onMouseLeave={() => setHovered(null)}>
        {ticks.slice(1, -1).map((hour) => (
          <span
            key={hour}
            aria-hidden="true"
            className="absolute inset-y-0 w-px bg-ink-750"
            style={{ left: `${(hour / 24) * 100}%` }}
          />
        ))}
        {blocks.map((block, index) => {
          const begin = new Date(block.start).getTime()
          const offset = ((begin - start) / DAY_MS) * 100
          const width = ((new Date(block.end).getTime() - begin) / DAY_MS) * 100
          if (offset < -1 || offset > 101) return null
          return (
            <button
              key={`${block.start}-${index}`}
              type="button"
              className="absolute inset-y-1.5 rounded-[3px] ring-2 ring-ink-900 transition-[filter] hover:brightness-125 focus-visible:brightness-125"
              style={{
                left: `${Math.max(offset, 0)}%`,
                width: `${Math.max(width, 0.3)}%`,
                backgroundColor: colorOf(colors, block.project),
              }}
              onMouseEnter={() => setHovered(block)}
              onFocus={() => setHovered(block)}
              aria-label={`${block.project}, ${formatTime(block.start)} – ${formatTime(block.end)}, ${formatDurationCompact(block.seconds)}`}
            />
          )
        })}
        {nowPercent >= 0 && nowPercent <= 100 && (
          <span
            className="pointer-events-none absolute -inset-y-1 w-0.5 rounded-full bg-accent"
            style={{ left: `${nowPercent}%` }}
          >
            <span className="tabular absolute -top-4 left-1/2 -translate-x-1/2 text-[10px] font-bold text-accent">
              {t('today.now')}
            </span>
          </span>
        )}
      </div>

      <div className="tabular relative mt-1.5 h-4 text-[11px] text-fg-subtle" aria-hidden="true">
        {ticks.map((hour, index) => (
          <span
            key={hour}
            // Every third hour does not fit on a phone; there every sixth is enough.
            className={hour % 6 === 0 ? 'absolute' : 'absolute hidden sm:inline'}
            style={{
              left: `${(hour / 24) * 100}%`,
              transform: index === 0 ? 'none' : index === ticks.length - 1 ? 'translateX(-100%)' : 'translateX(-50%)',
            }}
          >
            {String(hour % 24).padStart(2, '0')}:00
          </span>
        ))}
      </div>

      <ProjectLegend colors={colors} only={projects} />
    </div>
  )
}
