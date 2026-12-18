import { useState } from 'react'

import { colorFor, OTHER_KEY, sliceTop } from '@/lib/colors'
import { formatDurationCompact } from '@/lib/format'
import type { SummaryItem } from '@/api/types'
import { useT } from '@/i18n'
import { EmptyState } from '@/components/ui/State'
import { Delta } from '@/components/ui/Delta'

type RankedBarsProps = {
  items: SummaryItem[]
  /** Identity colours from the server, where the entity type has them. */
  identityColors?: Record<string, string>
  /** How many rows to show before the "show all" control. */
  initialLimit?: number
  /** Called when a row is activated, e.g. to apply it as a filter. */
  onSelect?: (key: string) => void
  emptyMessage?: string
  /**
   * Shorten a key for display, keeping the full value as the row's tooltip.
   * Used for file entities, whose keys are absolute paths.
   */
  formatLabel?: (key: string) => string
  /**
   * Render the magnitude. Defaults to a duration, because that is what most of these
   * lists carry; the AI screens rank line counts through the same component.
   */
  formatValue?: (value: number) => string
  /** Values of the previous period by key; each row then shows its change. */
  previous?: Map<string, number>
}

/**
 * A ranked list with a magnitude bar behind each row.
 *
 * Chosen over a donut for every categorical breakdown: the job is comparing
 * magnitudes and reading names, which a sorted bar does directly. Every row is
 * labelled, so identity never depends on colour alone.
 */
export function RankedBars({
  items,
  identityColors,
  initialLimit = 8,
  onSelect,
  emptyMessage,
  formatLabel,
  formatValue = formatDurationCompact,
  previous,
}: RankedBarsProps) {
  const t = useT()
  const [expanded, setExpanded] = useState(false)

  if (items.length === 0) return <EmptyState message={emptyMessage ?? t('chart.empty')} />

  const sorted = [...items].sort((a, b) => b.seconds - a.seconds)
  const grandTotal = sorted.reduce((sum, item) => sum + item.seconds, 0)

  const { shown, otherSeconds, otherCount } = expanded
    ? { shown: sorted, otherSeconds: 0, otherCount: 0 }
    : sliceTop(sorted, initialLimit)

  const rows = [...shown]
  if (otherSeconds > 0) rows.push({ key: OTHER_KEY, seconds: otherSeconds })

  // Scale against the widest row that is actually drawn, not against the largest
  // single entry: "Other" is a sum and routinely outgrows the top entry, which
  // would push its bar past the full width of the track.
  const max = rows.reduce((widest, item) => Math.max(widest, item.seconds), 0)

  return (
    <div>
      <ul className="space-y-1.5">
        {rows.map((item, index) => {
          const share = grandTotal > 0 ? item.seconds / grandTotal : 0
          const width = max > 0 ? Math.min(100, Math.max((item.seconds / max) * 100, 1.5)) : 0
          const color = colorFor(item.key, index, identityColors)
          const isOther = item.key === OTHER_KEY
          const label = isOther ? t('chart.other', { n: otherCount }) : (formatLabel?.(item.key) ?? item.key)
          // The tooltip carries the untruncated value whenever it differs.
          const fullLabel = isOther || label === item.key ? undefined : item.key
          const interactive = Boolean(onSelect) && !isOther

          // Label and value sit on the card surface in text tokens, never on the
          // mark and never in the series colour. The bar is a thin rule underneath,
          // so a long name stays readable no matter how wide its magnitude is.
          const content = (
            <>
              <div className="flex w-full items-baseline justify-between gap-3">
                <span className="truncate text-sm text-fg" title={fullLabel}>
                  {label}
                </span>
                <span className="tabular shrink-0 text-xs text-fg-muted">
                  {previous && !isOther && (
                    <Delta current={item.seconds} previous={previous.get(item.key) ?? 0} className="mr-2" />
                  )}
                  {formatValue(item.seconds)}
                  <span className="ml-2 text-fg-subtle">
                    {(share * 100).toFixed(share < 0.1 ? 1 : 0)}%
                  </span>
                </span>
              </div>
              <div className="mt-1.5 h-[3px] w-full overflow-hidden rounded-full bg-ink-800">
                <div
                  aria-hidden="true"
                  className="h-full rounded-full"
                  style={{ width: `${width}%`, backgroundColor: color }}
                />
              </div>
            </>
          )

          return (
            <li key={item.key}>
              {interactive ? (
                <button
                  type="button"
                  onClick={() => onSelect?.(item.key)}
                  title={t('chart.filterBy', { value: fullLabel ?? label })}
                  className="block w-full rounded-sm px-2 py-1.5 text-left transition-colors hover:bg-ink-800"
                >
                  {content}
                </button>
              ) : (
                <div className="rounded-sm px-2 py-1.5">{content}</div>
              )}
            </li>
          )
        })}
      </ul>

      {sorted.length > initialLimit && (
        <button
          type="button"
          onClick={() => setExpanded((value) => !value)}
          className="mt-3 text-xs text-accent transition-colors hover:text-fg"
        >
          {expanded ? t('chart.showTop', { n: initialLimit }) : t('chart.showAll', { n: sorted.length })}
        </button>
      )}
    </div>
  )
}
