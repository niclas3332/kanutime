import { useEffect, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import clsx from 'clsx'

import type { ShareableConfig, ShareableKind } from '@/api/types'
import { useT } from '@/i18n'
import { Skeleton } from '@/components/ui/State'
import { FORMATS, previewUrl } from './shared'

/** Holds a value back until it stopped changing, so typing does not fire a request per key. */
function useDebounced<T>(value: T, delay = 350): T {
  const [debounced, setDebounced] = useState(value)
  useEffect(() => {
    const timer = setTimeout(() => setDebounced(value), delay)
    return () => clearTimeout(timer)
  }, [value, delay])
  return debounced
}

/**
 * What the public url shows, rendered by the same server code. Images and the profile
 * page load straight from the preview endpoint; JSON is fetched and printed.
 */
export function Preview({ kind, config, className }: { kind: ShareableKind; config: ShareableConfig; className?: string }) {
  const t = useT()
  const debounced = useDebounced(JSON.stringify(config))
  const parsed = JSON.parse(debounced) as ShareableConfig
  const src = previewUrl(kind, parsed)
  const [failed, setFailed] = useState<string | null>(null)
  const format = FORMATS[kind]

  const json = useQuery({
    queryKey: ['shareable-preview', kind, debounced],
    enabled: format === 'json',
    queryFn: async ({ signal }) => {
      const response = await fetch(src, { credentials: 'same-origin', signal })
      if (!response.ok) throw new Error(String(response.status))
      return JSON.stringify(await response.json(), null, 2)
    },
  })

  const error = <p className="text-sm text-danger">{t('shareables.previewError')}</p>

  return (
    <div className={clsx('overflow-hidden rounded-control border border-ink-700 bg-ink-900 p-3', className)}>
      {format === 'svg' &&
        (failed === src ? (
          error
        ) : (
          <img
            key={src}
            src={src}
            alt={t('shareables.preview')}
            onError={() => setFailed(src)}
            className={clsx(
              'max-w-full',
              // The activity card is as wide as its weeks: shown at its own size, shrunk on small screens.
              kind === 'badge' ? 'h-5' : kind === 'activity' ? 'h-auto' : 'h-auto w-full max-w-[460px]',
            )}
          />
        ))}
      {format === 'html' && (
        <>
          {/* sandbox without flags: no scripts, no forms, no top navigation */}
          <iframe src={src} sandbox="" title={t('shareables.preview')} className="h-[420px] w-full rounded border-0 bg-ink-950" />
          <a href={src} target="_blank" rel="noreferrer noopener" className="mt-2 inline-block text-xs text-fg-muted underline hover:text-fg">
            {t('shareables.openPreview')}
          </a>
        </>
      )}
      {format === 'json' &&
        (json.isPending ? (
          <Skeleton className="h-24 w-full" />
        ) : json.isError ? (
          error
        ) : (
          <pre className="max-h-72 overflow-auto text-xs leading-relaxed text-fg-muted">{json.data}</pre>
        ))}
    </div>
  )
}
