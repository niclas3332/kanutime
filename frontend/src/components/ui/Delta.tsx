import clsx from 'clsx'

import { changeKind } from '@/lib/change'
import { useT } from '@/i18n'

type DeltaProps = {
  current: number
  /** undefined while the previous period is loading or when there is none. */
  previous: number | undefined | null
  /**
   * Which direction is good news. Time coded going up is green; cost going up is
   * not bad news by itself, so it stays neutral.
   */
  good?: 'up' | 'down' | 'neutral'
  className?: string
}

/** "↗ 18%" / "↘ 9%" / "new" against the previous period. Renders nothing without one. */
export function Delta({ current, previous, good = 'up', className }: DeltaProps) {
  const t = useT()
  const kind = changeKind(current, previous)
  if (kind === 'none') return null

  const tone =
    kind === 'flat' || good === 'neutral'
      ? 'text-fg-muted'
      : kind === 'new' || kind === good
        ? 'text-up'
        : 'text-down'

  let text: string
  if (kind === 'new') text = t('change.new')
  else if (kind === 'flat') text = t('change.flat')
  else {
    const percent = Math.round((Math.abs(current - previous!) / previous!) * 100)
    text = `${kind === 'up' ? '↗' : '↘'} ${percent.toLocaleString()}%`
  }

  return <span className={clsx('tabular font-semibold whitespace-nowrap', tone, className)}>{text}</span>
}
