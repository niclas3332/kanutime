import type { MessageKey, Translate } from '@/i18n'

import { serverConfig } from './bootstrap'

/**
 * Cookie the server has always used to remember the last chosen range across
 * visits (models.PersistentIntervalKey).
 */
const INTERVAL_COOKIE = 'wakapi_summary_interval'

export const DEFAULT_INTERVAL = 'today'

export type IntervalOption = {
  value: string
  /** Message key of the label, translated with useT(). */
  label: MessageKey
  /** Single-key shortcut, carried over from the legacy time picker. */
  hotkey: string
}

/** Same options and shortcuts the legacy time picker offered. */
export const INTERVAL_OPTIONS: IntervalOption[] = [
  { value: 'today', label: 'range.today', hotkey: 'd' },
  { value: 'yesterday', label: 'range.yesterday', hotkey: 'e' },
  { value: 'week', label: 'range.week', hotkey: 'w' },
  { value: 'month', label: 'range.month', hotkey: 'm' },
  { value: 'year', label: 'range.year', hotkey: 'y' },
  { value: 'last_7_days', label: 'range.last_7_days', hotkey: '1' },
  { value: 'last_30_days', label: 'range.last_30_days', hotkey: '2' },
  { value: 'last_6_months', label: 'range.last_6_months', hotkey: '3' },
  { value: 'last_12_months', label: 'range.last_12_months', hotkey: '4' },
  { value: 'any', label: 'range.any', hotkey: 'a' },
]

/** The translated name of a named interval, or the custom range as "from — to". */
export function intervalLabel(t: Translate, interval: string, from?: string, to?: string): string {
  if (from && to) return `${from} — ${to}`
  const option = INTERVAL_OPTIONS.find((o) => o.value === interval)
  return option ? t(option.label) : interval
}

/*
 * Dates in the url are plain YYYY-MM-DD days in the user's time zone, `to` exclusive
 * (midnight after the range) - the same meaning the api gives them. Day arithmetic is
 * done in UTC so a daylight saving switch cannot shift a day.
 */
type DateRange = { from: string; to: string }

function parseDay(day: string): Date | null {
  const match = /^(\d{4})-(\d{2})-(\d{2})/.exec(day)
  if (!match) return null
  return new Date(Date.UTC(Number(match[1]), Number(match[2]) - 1, Number(match[3])))
}

function formatDay(date: Date): string {
  return date.toISOString().slice(0, 10)
}

export function addDays(day: string, days: number): string {
  const date = parseDay(day)
  if (!date) return day
  date.setUTCDate(date.getUTCDate() + days)
  return formatDay(date)
}

function add(date: Date, unit: 'days' | 'months', n: number): Date {
  const next = new Date(date)
  if (unit === 'months') next.setUTCMonth(next.getUTCMonth() + n)
  else next.setUTCDate(next.getUTCDate() + n)
  return next
}

/** How far one step moves for each named interval (upstream #711). */
const NAMED_STEPS: Record<string, ['days' | 'months', number]> = {
  today: ['days', 1],
  yesterday: ['days', 1],
  week: ['days', 7],
  month: ['months', 1],
  year: ['months', 12],
  last_7_days: ['days', 7],
  last_30_days: ['days', 30],
  last_6_months: ['months', 6],
  last_12_months: ['months', 12],
}

/**
 * The previous (-1) or next (+1) period, or null when there is none.
 *
 * A named interval steps by its own length from where it starts (`periodStart`, the
 * `from` the api resolved), so a partial "this week" steps to the whole week before.
 * A custom range spanning whole calendar months steps by months, any other by its
 * length in days. "All time" has no neighbour, and a period that would start after
 * `today` is not offered.
 */
export function shiftedRange(
  search: URLSearchParams,
  periodStart: string | undefined,
  direction: -1 | 1,
  today: string,
): DateRange | null {
  const customFrom = search.get('from')
  const customTo = search.get('to')

  let from: Date | null
  let step: ['days' | 'months', number] | undefined
  if (customFrom && customTo) {
    from = parseDay(customFrom)
    const to = parseDay(customTo)
    if (!from || !to || to <= from) return null
    step =
      from.getUTCDate() === 1 && to.getUTCDate() === 1
        ? ['months', (to.getUTCFullYear() - from.getUTCFullYear()) * 12 + (to.getUTCMonth() - from.getUTCMonth())]
        : ['days', Math.round((to.getTime() - from.getTime()) / 86_400_000)]
  } else {
    step = NAMED_STEPS[currentInterval(search)]
    from = periodStart ? parseDay(periodStart) : null
  }
  if (!from || !step) return null

  const [unit, size] = step
  const nextFrom = add(from, unit, direction * size)
  const range = { from: formatDay(nextFrom), to: formatDay(add(nextFrom, unit, size)) }
  if (direction > 0 && range.from > today) return null
  return range
}

/** Today in the browser's time zone as YYYY-MM-DD. */
export function localToday(): string {
  const now = new Date()
  return formatDay(new Date(Date.UTC(now.getFullYear(), now.getMonth(), now.getDate())))
}

export function readIntervalCookie(): string | null {
  const match = document.cookie.match(new RegExp(`(?:^|; )${INTERVAL_COOKIE}=([^;]*)`))
  return match ? decodeURIComponent(match[1]) : null
}

/**
 * Persist the chosen range.
 *
 * Path must be set explicitly: the legacy server-side write emitted a bare
 * Set-Cookie, which browsers scope to /summary. Writing from any other route
 * without a path would create a second cookie that shadows it.
 */
export function writeIntervalCookie(interval: string): void {
  const path = serverConfig.basePath || '/'
  document.cookie = `${INTERVAL_COOKIE}=${encodeURIComponent(interval)}; path=${path}; SameSite=Lax; max-age=${60 * 60 * 24 * 365}`
}

/** Filters the summary endpoints accept, in the order the UI shows them. */
export const FILTER_KEYS = ['project', 'language', 'editor', 'machine', 'operating_system', 'label', 'category', 'branch', 'entity'] as const

export type FilterKey = (typeof FILTER_KEYS)[number]

export type RangeParams = {
  interval?: string
  from?: string
  to?: string
}

/**
 * Turn the current url search params into the query the api expects.
 *
 * The url is the source of truth for range and filters, which is what keeps deep
 * links and browser back/forward working the way they did before.
 */
export function toApiParams(search: URLSearchParams): Record<string, string> {
  const params: Record<string, string> = {}

  const from = search.get('from')
  const to = search.get('to')
  if (from && to) {
    params.from = from
    params.to = to
  } else {
    params.interval = search.get('interval') || readIntervalCookie() || DEFAULT_INTERVAL
  }

  for (const key of FILTER_KEYS) {
    const value = search.get(key)
    if (value) params[key] = value
  }
  return params
}

/**
 * Only the range part of the url (interval, or from and to), so a link to another
 * page keeps the range but none of the filters. Empty when the range comes from the
 * cookie, which the target page reads the same way.
 */
export function rangeQuery(search: URLSearchParams): Record<string, string> {
  const from = search.get('from')
  const to = search.get('to')
  if (from && to) return { from, to }
  const interval = search.get('interval')
  return interval ? { interval } : {}
}

/** The project page, keeping the current range. */
export function projectPageUrl(project: string, search: URLSearchParams): string {
  const query = new URLSearchParams(rangeQuery(search)).toString()
  return `/projects/${encodeURIComponent(project)}${query ? `?${query}` : ''}`
}

export function currentInterval(search: URLSearchParams): string {
  if (search.get('from') && search.get('to')) return ''
  return search.get('interval') || readIntervalCookie() || DEFAULT_INTERVAL
}

export function activeFilters(search: URLSearchParams): { key: FilterKey; value: string }[] {
  return FILTER_KEYS.flatMap((key) => {
    const value = search.get(key)
    return value ? [{ key, value }] : []
  })
}
