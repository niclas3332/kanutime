/**
 * Change of a figure against the previous period, as a ratio (0.18 = +18 %).
 *
 * null means there is nothing to compare: no previous period (all time), or the
 * previous value was zero, where a percentage would be infinite. Callers show "new"
 * for a figure that went from zero to something.
 */
export function relativeChange(current: number, previous: number | undefined | null): number | null {
  if (previous === undefined || previous === null || previous === 0) return null
  return (current - previous) / previous
}

export type ChangeKind = 'up' | 'down' | 'flat' | 'new' | 'none'

/** Below half a percent a change is reported as no change. */
const FLAT = 0.005

export function changeKind(current: number, previous: number | undefined | null): ChangeKind {
  if (previous === undefined || previous === null) return 'none'
  if (previous === 0) return current > 0 ? 'new' : 'none'
  const ratio = (current - previous) / previous
  if (Math.abs(ratio) < FLAT) return 'flat'
  return ratio > 0 ? 'up' : 'down'
}

/** Map key -> seconds, for comparing lists of summary items by key. */
export function byKey(items: { key: string; seconds: number }[] | undefined): Map<string, number> {
  return new Map((items ?? []).map((item) => [item.key, item.seconds]))
}
