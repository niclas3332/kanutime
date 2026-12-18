import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import clsx from 'clsx'

import { request } from '@/api/client'
import { useShareables } from '@/api/queries'
import type { Shareable, ShareableTokenResponse } from '@/api/types'
import { formatDate } from '@/lib/format'
import { useT } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { Button, Toggle } from '@/components/ui/Form'
import { EmptyState, ErrorState, LoadingRows } from '@/components/ui/State'
import { CopyField } from '@/features/shareables/CopyField'
import { Preview } from '@/features/shareables/Preview'
import { PublicApiCard } from '@/features/shareables/PublicApiCard'
import { ShareableForm } from '@/features/shareables/ShareableForm'
import { kindLabel, publicUrl, snippetsFor } from '@/features/shareables/shared'

export function ShareablesPage() {
  const t = useT()
  const query = useShareables()
  const [editing, setEditing] = useState<Shareable | 'new' | null>(null)
  const [revealed, setRevealed] = useState<ShareableTokenResponse | null>(null)

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="text-3xl font-extrabold tracking-tight text-fg">{t('nav.shareables')}</h1>
        <div className="ml-auto">
          {editing === null && (
            <Button variant="primary" onClick={() => setEditing('new')}>
              {t('shareables.new')}
            </Button>
          )}
        </div>
      </div>
      <p className="max-w-2xl text-sm text-fg-muted">{t('shareables.intro')}</p>

      {revealed && <TokenPanel result={revealed} onDone={() => setRevealed(null)} />}

      {editing !== null && (
        <ShareableForm
          key={editing === 'new' ? 'new' : editing.id}
          shareable={editing === 'new' ? undefined : editing}
          onCreated={setRevealed}
          onDone={() => setEditing(null)}
        />
      )}

      {query.isPending ? (
        <LoadingRows rows={4} />
      ) : query.isError ? (
        <ErrorState message={t('shareables.loadError')} onRetry={() => query.refetch()} />
      ) : (
        <>
          {query.data.items.length === 0
            ? editing === null && (
                <Card>
                  <EmptyState
                    message={t('shareables.empty')}
                    action={
                      <Button variant="primary" onClick={() => setEditing('new')}>
                        {t('shareables.new')}
                      </Button>
                    }
                  />
                </Card>
              )
            : (
                <div className="grid gap-3 xl:grid-cols-2">
                  {query.data.items.map((item) => (
                    <ShareableCard key={item.id} shareable={item} onEdit={() => setEditing(item)} onRegenerated={setRevealed} />
                  ))}
                </div>
              )}
          <PublicApiCard enabled={query.data.public_api} />
        </>
      )}
    </div>
  )
}

/** The one moment the url is visible: right after creating or regenerating. */
function TokenPanel({ result, onDone }: { result: ShareableTokenResponse; onDone: () => void }) {
  const t = useT()
  const url = publicUrl(result.path)
  const name = result.item.config.name || kindLabel(result.item.kind, t)

  return (
    <Card title={t('shareables.tokenTitle', { name })} className="border-accent/60">
      <p className="text-sm text-fg-muted">{t('shareables.tokenWarning')}</p>
      <div className="mt-3 space-y-3">
        {snippetsFor(result.item.kind, url).map((snippet) => (
          <CopyField key={snippet.label} label={t(snippet.label)} value={snippet.value} />
        ))}
      </div>
      <div className="mt-4 flex justify-end">
        <Button variant="primary" onClick={onDone}>
          {t('shareables.done')}
        </Button>
      </div>
    </Card>
  )
}

function ShareableCard({
  shareable,
  onEdit,
  onRegenerated,
}: {
  shareable: Shareable
  onEdit: () => void
  onRegenerated: (result: ShareableTokenResponse) => void
}) {
  const t = useT()
  const client = useQueryClient()
  const [confirm, setConfirm] = useState<'delete' | 'regenerate' | null>(null)
  const refresh = () => client.invalidateQueries({ queryKey: ['shareables'] })

  const toggle = useMutation({
    mutationFn: (enabled: boolean) =>
      request<Shareable>(`/shareables/${shareable.id}`, { method: 'PUT', body: { enabled, config: shareable.config } }),
    onSuccess: refresh,
  })
  const regenerate = useMutation({
    mutationFn: () => request<ShareableTokenResponse>(`/shareables/${shareable.id}/token`, { method: 'POST' }),
    onSuccess: async (result) => {
      await refresh()
      onRegenerated(result)
      window.scrollTo({ top: 0, behavior: 'smooth' })
    },
  })
  const remove = useMutation({
    mutationFn: () => request(`/shareables/${shareable.id}`, { method: 'DELETE' }),
    onSuccess: refresh,
  })

  const used = shareable.last_used_at
    ? t('shareables.lastUsed', { date: formatDate(shareable.last_used_at) })
    : t('shareables.neverUsed')
  const busy = toggle.isPending || regenerate.isPending || remove.isPending

  return (
    <Card
      title={shareable.config.name || kindLabel(shareable.kind, t)}
      meta={shareable.config.name ? kindLabel(shareable.kind, t) : undefined}
      actions={
        <Button onClick={onEdit} className="px-2 py-1 text-xs">
          {t('shareables.edit')}
        </Button>
      }
    >
      <div className={clsx(!shareable.enabled && 'opacity-50')}>
        <Preview kind={shareable.kind} config={shareable.config} />
      </div>

      <div className="-mx-2 mt-3">
        <Toggle
          label={`${t('shareables.enabled')}: ${shareable.enabled ? t('shareables.on') : t('shareables.off')}`}
          hint={t('shareables.enabledHint')}
          checked={shareable.enabled}
          disabled={busy}
          onChange={(value) => toggle.mutate(value)}
        />
      </div>

      <p className="mt-2 text-xs text-fg-subtle">
        {t('shareables.created', { date: formatDate(shareable.created_at) })} · {used}
      </p>
      <p className="mt-1 text-xs text-fg-subtle">{t('shareables.urlHidden')}</p>

      <div className="mt-4 flex flex-wrap items-center justify-end gap-2 border-t border-ink-700 pt-3">
        <Button
          disabled={busy}
          onClick={() => (confirm === 'regenerate' ? regenerate.mutate() : setConfirm('regenerate'))}
          onBlur={() => setConfirm(null)}
        >
          {confirm === 'regenerate' ? t('shareables.confirmRegenerate') : t('shareables.regenerate')}
        </Button>
        <Button
          variant="danger"
          disabled={busy}
          onClick={() => (confirm === 'delete' ? remove.mutate() : setConfirm('delete'))}
          onBlur={() => setConfirm(null)}
        >
          {confirm === 'delete' ? t('shareables.confirmDelete') : t('shareables.delete')}
        </Button>
      </div>
    </Card>
  )
}
