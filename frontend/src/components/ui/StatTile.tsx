import type { ReactNode } from 'react'
import clsx from 'clsx'

type StatTileProps = {
  label: string
  value: ReactNode
  /** One line of context under the value, e.g. what the number is averaged over. */
  note?: ReactNode
  /** Change against the previous period, shown before the note. */
  delta?: ReactNode
  /** Sparkline or progress bar at the bottom of the tile. */
  footer?: ReactNode
  /** Draws attention to the primary figure of the screen. */
  emphasis?: boolean
  /** For values that are names rather than numbers, which need room to breathe. */
  small?: boolean
}

export function StatTile({ label, value, note, delta, footer, emphasis = false, small = false }: StatTileProps) {
  return (
    <div
      className={clsx(
        'flex min-w-0 flex-col justify-between rounded-panel border px-4 py-3',
        emphasis ? 'border-accent/30 bg-accent-soft' : 'border-ink-700 bg-ink-850',
      )}
    >
      <div className="min-w-0">
        <div className="eyebrow">{label}</div>
        <div
          className={clsx(
            'tabular mt-1 truncate font-extrabold tracking-tight text-fg',
            emphasis ? 'text-3xl' : small ? 'text-base' : 'text-2xl',
          )}
          title={typeof value === 'string' ? value : undefined}
        >
          {value}
        </div>
        {(delta || note) && (
          <div className="mt-0.5 flex min-w-0 items-baseline gap-1.5 text-xs text-fg-subtle">
            {delta}
            {note && <span className="truncate">{note}</span>}
          </div>
        )}
      </div>
      {footer && <div className="mt-2">{footer}</div>}
    </div>
  )
}
