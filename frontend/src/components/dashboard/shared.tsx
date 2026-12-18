import { Fragment, type ReactNode } from 'react'

import { colorFor, MAX_SERIES, OTHER_COLOR } from '@/lib/colors'
import type { SummaryItem } from '@/api/types'
import { useT } from '@/i18n'

/**
 * One colour per project for the whole page, by rank in the selected range: the
 * stacked bars, the today strip, the hourly tracks and the project cards all show a
 * project in the same colour. Past the eighth project everything is "Other" grey.
 */
export function projectColors(projects: SummaryItem[] | undefined): Map<string, string> {
  const ranked = [...(projects ?? [])].sort((a, b) => b.seconds - a.seconds)
  return new Map(ranked.map((item, index) => [item.key, colorFor(item.key, index)]))
}

export function colorOf(colors: Map<string, string>, project: string): string {
  return colors.get(project) ?? OTHER_COLOR
}

/**
 * Legend for the project colours of a chart. Projects past the eighth share the grey
 * "Other" colour, so they get one shared entry instead of several identical swatches.
 */
export function ProjectLegend({ colors, only }: { colors: Map<string, string>; only?: Set<string> }) {
  const t = useT()
  const shown = [...colors.entries()].filter(([name]) => !only || only.has(name))
  const coloured = shown.filter(([, color]) => color !== OTHER_COLOR).slice(0, MAX_SERIES)
  const others = shown.length - coloured.length
  const entries: [string, string][] = others > 0 ? [...coloured, [t('chart.other', { n: others }), OTHER_COLOR]] : coloured
  if (entries.length < 2) return null
  return (
    <div className="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-xs text-fg-muted">
      {entries.map(([name, color]) => (
        <span key={name} className="flex min-w-0 items-center gap-1.5">
          <i aria-hidden="true" className="inline-block h-2.5 w-2.5 shrink-0 rounded-[3px]" style={{ backgroundColor: color }} />
          <span className="truncate">{name}</span>
        </span>
      ))}
    </div>
  )
}

/** Renders `**text**` in a translated message as bold. */
export function withBold(message: string): ReactNode {
  return message.split(/\*\*(.+?)\*\*/g).map((part, index) =>
    index % 2 === 1 ? (
      <b key={index} className="font-bold text-fg">
        {part}
      </b>
    ) : (
      <Fragment key={index}>{part}</Fragment>
    ),
  )
}

/** "Mon 30 Nov" - the end of a range is exclusive, so midnight shows the day before. */
export function formatPeriod(from: string, to: string, locale: string): string {
  const start = new Date(from)
  const end = new Date(to)
  if (end.getHours() === 0 && end.getMinutes() === 0 && end.getTime() > start.getTime()) {
    end.setTime(end.getTime() - 1)
  }
  const day = (date: Date) => date.toLocaleDateString(locale, { weekday: 'short', day: 'numeric', month: 'short' })
  return start.toDateString() === end.toDateString() ? day(start) : `${day(start)} – ${day(end)}`
}
