/**
 * Every duration from /api/ui is a plain number of seconds. The server converts at
 * the edge, because the Go models are not consistent about it - summary item totals
 * count seconds while duration and leaderboard values are nanoseconds.
 */

/** "4 hrs 12 mins", matching the wording the legacy pages used. */
export function formatDuration(seconds: number): string {
  const totalMinutes = Math.floor(seconds / 60)
  const hours = Math.floor(totalMinutes / 60)
  const minutes = totalMinutes % 60

  if (hours === 0 && minutes === 0) {
    const rounded = Math.round(seconds)
    return rounded > 0 ? `${rounded} secs` : '0 mins'
  }
  if (hours === 0) return `${minutes} ${minutes === 1 ? 'min' : 'mins'}`
  if (minutes === 0) return `${hours} ${hours === 1 ? 'hr' : 'hrs'}`
  return `${hours} ${hours === 1 ? 'hr' : 'hrs'} ${minutes} ${minutes === 1 ? 'min' : 'mins'}`
}

/**
 * "8h 58m" - for stat tiles, where the long form does not fit the column and gets
 * truncated. Prose form stays in lists and tooltips, which have the room.
 */
export function formatDurationCompact(seconds: number): string {
  const totalMinutes = Math.floor(seconds / 60)
  const hours = Math.floor(totalMinutes / 60)
  const minutes = totalMinutes % 60

  if (hours === 0 && minutes === 0) return `${Math.round(seconds)}s`
  if (hours === 0) return `${minutes}m`
  if (minutes === 0) return `${hours}h`
  return `${hours}h ${minutes}m`
}

/** "4:12" - compact form for table cells and chart labels. */
export function formatDurationShort(seconds: number): string {
  const totalMinutes = Math.floor(seconds / 60)
  const hours = Math.floor(totalMinutes / 60)
  const minutes = totalMinutes % 60
  return `${hours}:${String(minutes).padStart(2, '0')}`
}

export function formatPercent(value: number, fractionDigits = 0): string {
  return `${(value * 100).toFixed(fractionDigits)}%`
}

const compactNumber = new Intl.NumberFormat(undefined, {
  notation: 'compact',
  maximumFractionDigits: 1,
})

export function formatCount(value: number): string {
  return value >= 10_000 ? compactNumber.format(value) : value.toLocaleString()
}

/**
 * The date helpers take the UI language as `locale`; without it the browser's
 * locale is used, which can differ from the language chosen in Settings.
 */
export function formatDate(value: string | Date, locale?: string): string {
  const date = typeof value === 'string' ? new Date(value) : value
  return date.toLocaleDateString(locale, { day: '2-digit', month: 'short', year: 'numeric' })
}

export function formatDateShort(value: string | Date, locale?: string): string {
  const date = typeof value === 'string' ? new Date(value) : value
  return date.toLocaleDateString(locale, { day: '2-digit', month: 'short' })
}

export function formatTime(value: string | Date, locale?: string): string {
  const date = typeof value === 'string' ? new Date(value) : value
  return date.toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit' })
}

export function formatWeekday(value: string | Date): string {
  const date = typeof value === 'string' ? new Date(value) : value
  return date.toLocaleDateString(undefined, { weekday: 'short' })
}

/** Name of a weekday by number, 0 = Sunday as in Date.getDay(). */
export function formatWeekdayName(weekday: number, locale?: string, style: 'short' | 'long' = 'short'): string {
  // 1 January 2023 was a Sunday.
  return new Date(Date.UTC(2023, 0, 1 + weekday)).toLocaleDateString(locale, { weekday: style, timeZone: 'UTC' })
}

const tokenFormat =new Intl.NumberFormat(undefined, {
  notation: 'compact',
  maximumFractionDigits: 2,
})

/** Token counts run to billions, so they are always shown compact. */
export function formatTokens(value: number): string {
  return tokenFormat.format(value)
}

/**
 * Costs are shown with cents up to $100 and whole units above it: the cents on a
 * four-figure number are noise, and dropping them keeps the column readable.
 */
export function formatCost(value: number): string {
  const digits = Math.abs(value) >= 100 ? 0 : 2
  return `$${value.toLocaleString(undefined, {
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
  })}`
}

/** Go's zero time, which the api uses to mean "no data yet". */
export function isZeroTime(value: string | undefined | null): boolean {
  if (!value) return true
  return new Date(value).getUTCFullYear() <= 1
}
