import { useEffect, useRef, useState } from 'react'
import { useSearchParams } from 'react-router'

import { Icon } from '@/components/ui/Icon'
import { useLanguage, useT, type MessageKey } from '@/i18n'
import {
  INTERVAL_OPTIONS,
  addDays,
  currentInterval,
  localToday,
  shiftedRange,
  writeIntervalCookie,
} from '@/lib/interval'

type RangePickerProps = {
  /**
   * Where the shown period starts, as the api resolved it (`from` of the response).
   * Needed to step a named interval like "this week" to its neighbour.
   */
  periodStart?: string
}

/**
 * Range selector for the dashboard.
 *
 * Keeps the single-key shortcuts the legacy picker had (D, E, W, M, Y, 1-4, A) and
 * keeps writing the interval cookie, so the chosen range still survives a visit.
 * The arrows step to the previous / next period (upstream #711).
 */
export function RangePicker({ periodStart }: RangePickerProps) {
  const t = useT()
  const language = useLanguage()
  const [search, setSearch] = useSearchParams()
  const [open, setOpen] = useState(false)
  const containerRef = useRef<HTMLDivElement>(null)

  const from = search.get('from') ?? ''
  const to = search.get('to') ?? ''
  const interval = currentInterval(search)
  const today = localToday()
  const previous = shiftedRange(search, periodStart, -1, today)
  const next = shiftedRange(search, periodStart, 1, today)

  // The url's `to` is exclusive; people read a range by its last day.
  const lastDay = to ? addDays(to, -1) : ''
  const label =
    from && to ? formatRange(from, lastDay, language) : t(`range.${interval}` as MessageKey) || interval

  function applyInterval(value: string) {
    const params = new URLSearchParams(search)
    params.set('interval', value)
    params.delete('from')
    params.delete('to')
    writeIntervalCookie(value)
    setSearch(params)
    setOpen(false)
  }

  function applyCustomRange(nextFrom: string, nextTo: string) {
    const params = new URLSearchParams(search)
    params.set('from', nextFrom)
    params.set('to', nextTo)
    params.delete('interval')
    setSearch(params)
    setOpen(false)
  }

  // Shortcuts stay out of the way while the user is typing in a field.
  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if (event.metaKey || event.ctrlKey || event.altKey) return
      const target = event.target as HTMLElement | null
      if (target && ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName)) return

      const option = INTERVAL_OPTIONS.find((o) => o.hotkey === event.key.toLowerCase())
      if (option) {
        event.preventDefault()
        applyInterval(option.value)
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  })

  useEffect(() => {
    if (!open) return
    function onClick(event: MouseEvent) {
      if (!containerRef.current?.contains(event.target as Node)) setOpen(false)
    }
    function onKey(event: KeyboardEvent) {
      if (event.key === 'Escape') setOpen(false)
    }
    document.addEventListener('mousedown', onClick)
    window.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('mousedown', onClick)
      window.removeEventListener('keydown', onKey)
    }
  }, [open])

  const arrowClasses =
    'flex h-8 w-8 items-center justify-center rounded-control text-fg-muted transition-colors hover:bg-ink-800 hover:text-fg disabled:pointer-events-none disabled:opacity-30'

  return (
    <div className="relative flex items-center gap-1 rounded-[11px] bg-ink-800 p-[3px]" ref={containerRef}>
      <button
        type="button"
        className={arrowClasses}
        disabled={!previous}
        onClick={() => previous && applyCustomRange(previous.from, previous.to)}
        aria-label={t('range.previous')}
        title={t('range.previous')}
      >
        <Icon name="chevronLeft" />
      </button>
      <button
        type="button"
        onClick={() => setOpen((value) => !value)}
        className="flex h-8 items-center gap-2 rounded-control bg-ink-950 px-3 text-sm font-semibold text-fg transition-colors hover:bg-ink-750"
        aria-expanded={open}
        aria-haspopup="true"
      >
        <span>{label}</span>
        <span aria-hidden="true" className="text-fg-subtle">
          ▾
        </span>
      </button>
      <button
        type="button"
        className={arrowClasses}
        disabled={!next}
        onClick={() => next && applyCustomRange(next.from, next.to)}
        aria-label={t('range.next')}
        title={t('range.next')}
      >
        <Icon name="chevronRight" />
      </button>

      {open && (
        <div className="absolute top-full right-0 z-30 mt-2 w-64 rounded-panel border border-ink-700 bg-ink-850 p-1.5 shadow-xl">
          <ul>
            {INTERVAL_OPTIONS.map((option) => (
              <li key={option.value}>
                <button
                  type="button"
                  onClick={() => applyInterval(option.value)}
                  className={
                    'flex w-full items-center justify-between rounded-control px-3 py-1.5 text-left text-sm transition-colors hover:bg-ink-800 ' +
                    (option.value === interval ? 'font-semibold text-accent' : 'text-fg')
                  }
                >
                  {t(`range.${option.value}` as MessageKey)}
                  <kbd className="rounded border border-ink-700 px-1 text-[10px] text-fg-subtle">
                    {option.hotkey.toUpperCase()}
                  </kbd>
                </button>
              </li>
            ))}
          </ul>

          <form
            className="mt-1 border-t border-ink-700 p-2"
            onSubmit={(event) => {
              event.preventDefault()
              const data = new FormData(event.currentTarget)
              const nextFrom = String(data.get('from') ?? '')
              const nextLastDay = String(data.get('to') ?? '')
              // The field asks for the last day; the url wants the day after it.
              if (nextFrom && nextLastDay) applyCustomRange(nextFrom, addDays(nextLastDay, 1))
            }}
          >
            <label className="eyebrow block" htmlFor="range-from">
              {t('range.start')}
            </label>
            <input
              id="range-from"
              name="from"
              type="date"
              defaultValue={from}
              required
              className="mb-2 w-full rounded-control border border-ink-700 bg-ink-800 px-2 py-1 text-sm text-fg"
            />
            <label className="eyebrow block" htmlFor="range-to">
              {t('range.end')}
            </label>
            <input
              id="range-to"
              name="to"
              type="date"
              defaultValue={lastDay}
              required
              className="mb-2 w-full rounded-control border border-ink-700 bg-ink-800 px-2 py-1 text-sm text-fg"
            />
            <button
              type="submit"
              className="w-full rounded-control bg-accent px-3 py-1.5 text-xs font-semibold text-on-accent transition hover:brightness-110"
            >
              {t('range.apply')}
            </button>
          </form>
        </div>
      )}
    </div>
  )
}

function formatRange(first: string, last: string, language: string): string {
  const format = (day: string) =>
    new Date(`${day}T00:00:00Z`).toLocaleDateString(language, {
      day: 'numeric',
      month: 'short',
      year: 'numeric',
      timeZone: 'UTC',
    })
  return first === last ? format(first) : `${format(first)} – ${format(last)}`
}
