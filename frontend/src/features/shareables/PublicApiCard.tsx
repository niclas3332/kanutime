import { useState } from 'react'
import { Link } from 'react-router'
import { useMutation, useQueryClient } from '@tanstack/react-query'

import { request } from '@/api/client'
import { settingsApi, useSettings, useSettingsAction } from '@/api/settings'
import type { SettingsResponse } from '@/api/types'
import { serverConfig } from '@/lib/bootstrap'
import { useT } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { ActionStatus, Button, Field, FormActions, TextInput, Toggle } from '@/components/ui/Form'
import { CopyField } from './CopyField'

const README_STATS_DEFAULT = 'https://github-readme-stats.vercel.app'

/**
 * The "Public API" master switch and the username-based badges and readme card that
 * depend on it. These moved here from Settings → Integrations.
 */
export function PublicApiCard({ enabled }: { enabled: boolean }) {
  const t = useT()
  const client = useQueryClient()
  const settings = useSettings()
  const toggle = useMutation({
    mutationFn: (value: boolean) =>
      request<{ public_api: boolean; message: string }>('/shareables/public-api', { method: 'PUT', body: { enabled: value } }),
    onSuccess: () => client.invalidateQueries({ queryKey: ['shareables'] }),
  })

  return (
    <Card title={t('shareables.publicApi.title')} meta={enabled ? t('shareables.on') : t('shareables.off')}>
      <div className="-mx-2">
        <Toggle
          label={t('shareables.publicApi.toggle')}
          hint={t('shareables.publicApi.hint')}
          checked={enabled}
          disabled={toggle.isPending}
          onChange={(value) => toggle.mutate(value)}
        />
      </div>
      <p className="mt-2 text-xs text-fg-subtle">
        {t('shareables.publicApi.permissions')}{' '}
        <Link to="/settings?tab=permissions" className="text-fg underline underline-offset-2 hover:text-accent">
          {t('shareables.publicApi.permissionsLink')}
        </Link>
      </p>

      {settings.data && <PublicEndpoints settings={settings.data} enabled={enabled} />}
    </Card>
  )
}

function PublicEndpoints({ settings, enabled }: { settings: SettingsResponse; enabled: boolean }) {
  const t = useT()
  const user = settings.user
  const base = serverConfig.publicUrl.replace(/\/$/, '')
  const host = serverConfig.publicUrl.replace(/^https?:\/\//, '').replace(/\/$/, '')
  const [baseUrl, setBaseUrl] = useState(user.readme_stats_base_url)
  const action = useSettingsAction(settingsApi.updateReadmeStatsBaseUrl)

  const badges = [
    `${base}/api/badge/${user.id}/interval:today?label=today`,
    `${base}/api/badge/${user.id}/interval:30_days?label=last%2030d`,
    `https://img.shields.io/endpoint?url=${encodeURIComponent(`${base}/api/compat/shields/v1/${user.id}/interval:all_time`)}&label=All%20time&color=blue`,
  ]
  const cardUrl =
    `${user.readme_stats_base_url || README_STATS_DEFAULT}/api/wakatime` +
    `?username=${encodeURIComponent(user.id)}&api_domain=${encodeURIComponent(host)}` +
    `&bg_color=1A202C&title_color=2F855A&icon_color=2F855A&text_color=ffffff` +
    `&custom_title=${encodeURIComponent(settings.readme_card_title)}&layout=compact`

  return (
    <>
      {!enabled ? (
        <p className="mt-3 rounded border border-ink-700 bg-ink-900 px-3 py-2 text-sm text-fg-muted">
          {t('shareables.publicApi.offNote')}
        </p>
      ) : user.sharing.max_days === 0 ? (
        <p className="mt-3 rounded border border-ink-700 bg-ink-900 px-3 py-2 text-sm text-fg-muted">
          {t('shareables.publicApi.nothingShared')}
        </p>
      ) : (
        <div className="mt-4 space-y-4">
          <div className="space-y-3">
            <h3 className="text-xs font-semibold text-fg">{t('shareables.publicApi.badges')}</h3>
            {badges.map((url) => (
              <div key={url} className="space-y-1.5">
                <img src={url} alt="" className="h-5" />
                <CopyField value={url} />
              </div>
            ))}
          </div>
          <div className="space-y-2">
            <h3 className="text-xs font-semibold text-fg">{t('shareables.publicApi.readmeStats')}</h3>
            <p className="text-xs text-fg-subtle">{t('shareables.publicApi.readmeStatsHint')}</p>
            <img src={cardUrl} alt="" className="max-w-full rounded" />
            <CopyField value={cardUrl} />
          </div>
        </div>
      )}

      <div className="mt-4 max-w-md">
        <Field label={t('shareables.publicApi.readmeStatsBase')} hint={t('shareables.publicApi.readmeStatsBaseHint')}>
          {(id) => (
            <TextInput
              id={id}
              type="url"
              value={baseUrl}
              placeholder={README_STATS_DEFAULT}
              onChange={(event) => setBaseUrl(event.target.value)}
            />
          )}
        </Field>
      </div>
      <FormActions status={<ActionStatus state={action.state} message={action.message} />}>
        <Button variant="primary" disabled={action.state === 'pending'} onClick={() => action.run({ base_url: baseUrl.trim() })}>
          {t('shareables.save')}
        </Button>
      </FormActions>
    </>
  )
}
