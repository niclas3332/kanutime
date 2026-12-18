import { useEffect, useId, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { useLocation, useNavigate } from 'react-router'
import clsx from 'clsx'

import { useSummary } from '@/api/queries'
import { formatDurationCompact } from '@/lib/format'
import { useT, type MessageKey } from '@/i18n'
import { Icon, type IconName } from '@/components/ui/Icon'

/** The sidebar's navigation, passed in so every new page is searchable without a second list. */
export type PaletteGroup = {
  label: MessageKey
  items: { label: MessageKey; icon: IconName; to?: string; href?: string; enabled?: boolean }[]
}

type Kind = 'page' | 'project' | 'language'

type Entry = {
  id: string
  kind: Kind
  label: string
  /** Shown right-aligned: the group of a page, the all-time total of a project or language. */
  detail?: string
  icon?: IconName
  run: () => void
}

const SECTION_LABELS: Record<Kind, MessageKey> = {
  page: 'search.pages',
  project: 'search.projects',
  language: 'search.languages',
}

/** How many projects and languages show before anything is typed, and while searching. */
const IDLE_LIMIT = 5
const SEARCH_LIMIT = 10

const IS_MAC = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent)
export const SEARCH_SHORTCUT = IS_MAC ? '⌘K' : 'Ctrl K'

/** 0 for a prefix match, 1 for a match at a word start, 2 anywhere else, -1 for none. */
function rank(label: string, query: string): number {
  const value = label.toLowerCase()
  const index = value.indexOf(query)
  if (index < 0) return -1
  if (index === 0) return 0
  return /[\s\-_./]/.test(value[index - 1]) ? 1 : 2
}

function pick(entries: Entry[], query: string, limit: number): Entry[] {
  if (!query) return entries.slice(0, limit)
  return entries
    .map((entry, order) => ({ entry, order, score: rank(entry.label, query) }))
    .filter((item) => item.score >= 0)
    .sort((a, b) => a.score - b.score || a.order - b.order)
    .slice(0, limit)
    .map((item) => item.entry)
}

type CommandPaletteProps = {
  groups: PaletteGroup[]
  open: boolean
  onOpenChange: (open: boolean) => void
}

/**
 * ⌘K / Ctrl+K search: jump to a page, a project or a language. Actions with side
 * effects (regenerating summaries and the like) stay in Settings on purpose.
 */
export function CommandPalette({ groups, open, onOpenChange }: CommandPaletteProps) {
  useEffect(() => {
    function onKeyDown(event: globalThis.KeyboardEvent) {
      if ((event.metaKey || event.ctrlKey) && !event.altKey && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        onOpenChange(!open)
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [open, onOpenChange])

  if (!open) return null
  return <PaletteDialog groups={groups} onClose={() => onOpenChange(false)} />
}

function PaletteDialog({ groups, onClose }: { groups: PaletteGroup[]; onClose: () => void }) {
  const t = useT()
  const navigate = useNavigate()
  const location = useLocation()
  const [query, setQuery] = useState('')
  const [active, setActive] = useState(0)
  const dialogRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const listRef = useRef<HTMLDivElement>(null)
  const titleId = useId()
  const listId = useId()

  // Projects and languages of all time - one pre-aggregated summary, shared with the
  // dashboard's cache when it shows the same range.
  const summaryQuery = useSummary({ interval: 'any' })

  // Focus moves into the dialog and back to where it came from; the page behind
  // does not scroll while it is open.
  useEffect(() => {
    const previous = document.activeElement as HTMLElement | null
    const overflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    inputRef.current?.focus()
    return () => {
      document.body.style.overflow = overflow
      previous?.focus?.()
    }
  }, [])

  /**
   * A project or language opens the dashboard filtered by it. On the dashboard the
   * current range stays, exactly like clicking a row there; from any other page the
   * view covers all time, the same scope this list was built from.
   */
  function openFiltered(key: 'project' | 'language', value: string) {
    const params = location.pathname === '/summary' ? new URLSearchParams(location.search) : new URLSearchParams({ interval: 'any' })
    params.set(key, value)
    navigate(`/summary?${params}`)
  }

  const entries = useMemo(() => {
    const pages: Entry[] = groups.flatMap((group) =>
      group.items
        .filter((item) => item.enabled !== false)
        .map((item) => ({
          id: `page:${item.label}`,
          kind: 'page' as const,
          label: t(item.label),
          detail: t(group.label),
          icon: item.icon,
          run: () => (item.to ? navigate(item.to) : window.location.assign(item.href!)),
        })),
    )
    const byTime = (items: { key: string; seconds: number }[]) => [...items].sort((a, b) => b.seconds - a.seconds)
    const summary = summaryQuery.data?.summary
    const projects: Entry[] = byTime(summary?.projects ?? []).map((item) => ({
      id: `project:${item.key}`,
      kind: 'project',
      label: item.key,
      detail: formatDurationCompact(item.seconds),
      icon: 'projects',
      run: () => openFiltered('project', item.key),
    }))
    const languages: Entry[] = byTime(summary?.languages ?? []).map((item) => ({
      id: `language:${item.key}`,
      kind: 'language',
      label: item.key,
      detail: formatDurationCompact(item.seconds),
      icon: 'language',
      run: () => openFiltered('language', item.key),
    }))
    return { pages, projects, languages }
  }, [groups, summaryQuery.data, t, navigate, location])

  const needle = query.trim().toLowerCase()
  const limit = needle ? SEARCH_LIMIT : IDLE_LIMIT
  const sections = (
    [
      ['page', pick(entries.pages, needle, entries.pages.length)],
      ['project', pick(entries.projects, needle, limit)],
      ['language', pick(entries.languages, needle, limit)],
    ] as [Kind, Entry[]][]
  ).filter(([, items]) => items.length > 0)
  const flat = sections.flatMap(([, items]) => items)
  const current = Math.min(active, Math.max(flat.length - 1, 0))
  const optionId = (index: number) => `${listId}-option-${index}`

  useEffect(() => {
    listRef.current?.querySelector(`[data-index="${current}"]`)?.scrollIntoView({ block: 'nearest' })
  }, [current])

  function choose(entry: Entry | undefined) {
    if (!entry) return
    onClose()
    entry.run()
  }

  function onKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    switch (event.key) {
      case 'Escape':
        event.preventDefault()
        onClose()
        return
      case 'ArrowDown':
        event.preventDefault()
        if (flat.length) setActive((current + 1) % flat.length)
        return
      case 'ArrowUp':
        event.preventDefault()
        if (flat.length) setActive((current - 1 + flat.length) % flat.length)
        return
      case 'Enter':
        if (event.target === inputRef.current) {
          event.preventDefault()
          choose(flat[current])
        }
        return
      case 'Tab': {
        // Focus trap: Tab and Shift+Tab cycle inside the dialog.
        const focusable = dialogRef.current?.querySelectorAll<HTMLElement>('input, button')
        if (!focusable || focusable.length === 0) return
        const first = focusable[0]
        const last = focusable[focusable.length - 1]
        if (event.shiftKey && document.activeElement === first) {
          event.preventDefault()
          last.focus()
        } else if (!event.shiftKey && document.activeElement === last) {
          event.preventDefault()
          first.focus()
        }
      }
    }
  }

  let index = -1
  return (
    <div
      className="fixed inset-0 z-50 flex items-start justify-center bg-black/60 px-3 pt-[8vh] sm:pt-[14vh]"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose()
      }}
    >
      <div
        ref={dialogRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        onKeyDown={onKeyDown}
        className="flex max-h-[80vh] w-full max-w-xl flex-col overflow-hidden rounded-panel border border-ink-600 bg-ink-850"
      >
        <h2 id={titleId} className="sr-only">
          {t('search.title')}
        </h2>
        <div className="flex items-center gap-2 border-b border-ink-700 px-3">
          <Icon name="search" className="h-4 w-4 shrink-0 text-fg-subtle" />
          <input
            ref={inputRef}
            type="text"
            role="combobox"
            aria-expanded="true"
            aria-controls={listId}
            aria-autocomplete="list"
            aria-activedescendant={flat.length ? optionId(current) : undefined}
            aria-label={t('search.title')}
            placeholder={t('search.placeholder')}
            autoComplete="off"
            spellCheck={false}
            value={query}
            onChange={(event) => {
              setQuery(event.target.value)
              setActive(0)
            }}
            // The field is the dialog's only input and always holds the focus, so the
            // global focus outline (unlayered, it beats a utility) would only clip at
            // the dialog's edge.
            style={{ outline: 'none' }}
            // 16px on phones: a smaller font makes iOS zoom into the field.
            className="h-12 min-w-0 flex-1 bg-transparent text-base text-fg placeholder:text-fg-subtle sm:text-sm"
          />
          <button
            type="button"
            onClick={onClose}
            aria-label={t('search.close')}
            className="shrink-0 rounded border border-ink-700 px-1.5 py-0.5 text-[11px] text-fg-subtle transition-colors hover:border-ink-600 hover:text-fg"
          >
            Esc
          </button>
        </div>

        <div ref={listRef} id={listId} role="listbox" aria-label={t('search.results')} className="min-h-0 overflow-y-auto p-1.5">
          {sections.map(([kind, items]) => (
            <div key={kind} role="group" aria-labelledby={`${listId}-${kind}`} className="pb-1">
              <div id={`${listId}-${kind}`} role="presentation" className="eyebrow px-2.5 pt-2 pb-1">
                {t(SECTION_LABELS[kind])}
              </div>
              {items.map((entry) => {
                index += 1
                const position = index
                return (
                  <div
                    key={entry.id}
                    id={optionId(position)}
                    data-index={position}
                    role="option"
                    aria-selected={position === current}
                    onMouseMove={() => position !== current && setActive(position)}
                    onClick={() => choose(entry)}
                    className={clsx(
                      'flex cursor-pointer items-center gap-2.5 rounded-control px-2.5 py-2 text-sm',
                      position === current ? 'bg-ink-750 text-fg' : 'text-fg-muted',
                    )}
                  >
                    {entry.icon && <Icon name={entry.icon} className="h-4 w-4 shrink-0 text-fg-subtle" />}
                    <span className="min-w-0 flex-1 truncate">{entry.label}</span>
                    {entry.detail && <span className="tabular shrink-0 text-xs text-fg-subtle">{entry.detail}</span>}
                  </div>
                )
              })}
            </div>
          ))}

          {needle && flat.length === 0 && !summaryQuery.isPending && (
            <p className="px-3 py-6 text-center text-sm text-fg-muted">{t('search.noResults', { query: query.trim() })}</p>
          )}
          {summaryQuery.isPending && <p className="px-3 py-2 text-xs text-fg-subtle">{t('search.loading')}</p>}
          {summaryQuery.isError && <p className="px-3 py-2 text-xs text-danger">{t('search.loadError')}</p>}
        </div>

        <p className="hidden border-t border-ink-700 px-3 py-2 text-[11px] text-fg-subtle sm:block">{t('search.hint')}</p>
      </div>
    </div>
  )
}
