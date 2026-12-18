import { useState } from 'react'

import { settingsApi, useSettingsAction } from '@/api/settings'
import type { SettingsResponse } from '@/api/types'
import { serverConfig } from '@/lib/bootstrap'
import { useT } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { ActionStatus, Button, Field, FormActions, TextInput, Toggle } from '@/components/ui/Form'

const README_STATS_DEFAULT = 'https://github-readme-stats.vercel.app'

export function IntegrationsTab({ settings }: { settings: SettingsResponse }) {
  return (
    <>
      <WakatimeCard settings={settings} />
      <BadgesCard settings={settings} />
      <ReadmeStatsCard settings={settings} />
    </>
  )
}

function WakatimeCard({ settings }: { settings: SettingsResponse }) {
  const t = useT()
  const connected = settings.user.wakatime_connected
  const [apiKey, setApiKey] = useState('')
  const [apiUrl, setApiUrl] = useState(settings.user.wakatime_api_url)
  const [legacyImporter, setLegacyImporter] = useState(false)

  const connect = useSettingsAction(settingsApi.updateWakatime, {
    onSuccess: () => setApiKey(''),
  })
  const runImport = useSettingsAction(settingsApi.importWakatime, { invalidate: [] })

  return (
    <Card title="WakaTime" meta={connected ? t('settings.wakatime.connected') : t('settings.wakatime.notConnected')}>
      <p className="text-sm text-fg-muted">
        {t('settings.wakatime.text')} <code className="text-fg">/api/compat/wakatime/v1</code>{' '}
        {t('settings.wakatime.textForward')}
      </p>
      <p className="mt-2 text-xs text-fg-subtle">{t('settings.wakatime.privacy')}</p>

      <div className="mt-4 grid gap-3 sm:grid-cols-2">
        <Field label={t('settings.wakatime.apiUrl')} hint={t('settings.wakatime.apiUrlHint', { url: settings.wakatime_api_url })}>
          {(id) => (
            <TextInput
              id={id}
              type="url"
              value={apiUrl}
              disabled={connected}
              placeholder={settings.wakatime_api_url}
              onChange={(event) => setApiUrl(event.target.value)}
            />
          )}
        </Field>
        <Field
          label={t('settings.wakatime.apiKey')}
          hint={connected ? t('settings.wakatime.apiKeyStored') : t('settings.wakatime.apiKeyHint')}
        >
          {(id) => (
            <TextInput
              id={id}
              type="password"
              autoComplete="off"
              value={apiKey}
              disabled={connected}
              placeholder={connected ? '••••••••' : 'waka_...'}
              onChange={(event) => setApiKey(event.target.value)}
            />
          )}
        </Field>
      </div>

      {connected && serverConfig.features.importEnabled && (
        <div className="mt-3">
          <Toggle
            label={t('settings.wakatime.legacyImporter')}
            hint={t('settings.wakatime.legacyImporterHint')}
            checked={legacyImporter}
            onChange={setLegacyImporter}
          />
        </div>
      )}

      <FormActions
        status={
          <>
            <ActionStatus state={connect.state} message={connect.message} />
            <ActionStatus state={runImport.state} message={runImport.message} />
          </>
        }
      >
        {connected ? (
          <>
            {serverConfig.features.importEnabled && (
              <Button
                disabled={runImport.state === 'pending'}
                onClick={() => runImport.run({ use_legacy_importer: legacyImporter })}
              >
                {t('settings.wakatime.import')}
              </Button>
            )}
            <Button
              variant="danger"
              disabled={connect.state === 'pending'}
              onClick={() => connect.run({ api_key: '', api_url: '' })}
            >
              {t('settings.wakatime.disconnect')}
            </Button>
          </>
        ) : (
          <Button
            variant="primary"
            disabled={!apiKey.trim() || connect.state === 'pending'}
            onClick={() => connect.run({ api_key: apiKey.trim(), api_url: apiUrl.trim() })}
          >
            {t('settings.wakatime.connect')}
          </Button>
        )}
      </FormActions>
    </Card>
  )
}

/** A badge url with its live preview and a copy button. */
function BadgeRow({ url, alt }: { url: string; alt: string }) {
  const t = useT()
  const [copied, setCopied] = useState(false)

  return (
    <li className="flex flex-wrap items-center gap-3 py-2">
      <img src={url} alt={alt} className="h-5 shrink-0" />
      <code className="min-w-0 flex-1 truncate rounded-control border border-ink-700 bg-ink-900 px-3 py-1.5 text-xs text-fg-muted">
        {url}
      </code>
      <Button
        onClick={() =>
          navigator.clipboard.writeText(url).then(
            () => setCopied(true),
            () => setCopied(false),
          )
        }
      >
        {copied ? t('settings.copied') : t('settings.copy')}
      </Button>
    </li>
  )
}

function BadgesCard({ settings }: { settings: SettingsResponse }) {
  const t = useT()
  const user = settings.user
  const base = serverConfig.publicUrl.replace(/\/$/, '')
  const shares = user.sharing.max_days !== 0

  const badges = [
    { url: `${base}/api/badge/${user.id}/interval:today?label=today`, alt: t('settings.badges.altToday') },
    {
      url: `${base}/api/badge/${user.id}/interval:30_days?label=last%2030d`,
      alt: t('settings.badges.altMonth'),
    },
    {
      url: `https://img.shields.io/endpoint?url=${encodeURIComponent(`${base}/api/compat/shields/v1/${user.id}/interval:all_time`)}&label=All%20time&color=blue`,
      alt: t('settings.badges.altShields'),
    },
  ]

  return (
    <Card title={t('settings.badges.title')} meta={t('settings.badges.meta')}>
      <p className="text-sm text-fg-muted">
        {t('settings.badges.textBefore')} <code className="text-fg">label</code> {t('settings.badges.and')}{' '}
        <code className="text-fg">color</code> {t('settings.badges.textAfter')}
      </p>

      {shares ? (
        <ul className="mt-3 divide-y divide-ink-700">
          {badges.map((badge) => (
            <BadgeRow key={badge.url} url={badge.url} alt={badge.alt} />
          ))}
        </ul>
      ) : (
        <p className="mt-3 rounded-control border border-ink-700 bg-ink-900 px-3 py-2 text-sm text-fg-muted">
          {t('settings.badges.needsSharing')}
        </p>
      )}
    </Card>
  )
}

function ReadmeStatsCard({ settings }: { settings: SettingsResponse }) {
  const t = useT()
  const user = settings.user
  const [baseUrl, setBaseUrl] = useState(user.readme_stats_base_url)
  const action = useSettingsAction(settingsApi.updateReadmeStatsBaseUrl)

  const host = serverConfig.publicUrl.replace(/^https?:\/\//, '').replace(/\/$/, '')
  const cardUrl =
    `${user.readme_stats_base_url || README_STATS_DEFAULT}/api/wakatime` +
    `?username=${encodeURIComponent(user.id)}&api_domain=${encodeURIComponent(host)}` +
    `&bg_color=1A202C&title_color=2F855A&icon_color=2F855A&text_color=ffffff` +
    `&custom_title=${encodeURIComponent(settings.readme_card_title)}&layout=compact`

  return (
    <Card title={t('settings.readme.title')} meta={t('settings.readme.meta')}>
      <p className="text-sm text-fg-muted">{t('settings.readme.text')}</p>

      {user.sharing.max_days === 0 ? (
        <p className="mt-3 rounded-control border border-ink-700 bg-ink-900 px-3 py-2 text-sm text-fg-muted">
          {t('settings.readme.needsSharing')}
        </p>
      ) : (
        <>
          <img src={cardUrl} alt={t('settings.readme.preview')} className="mt-3 max-w-full rounded-control" />
          <textarea
            readOnly
            rows={4}
            value={cardUrl}
            aria-label={t('settings.readme.url')}
            className="mt-3 w-full resize-none rounded-control border border-ink-700 bg-ink-900 px-3 py-2 text-xs text-fg-muted"
          />
        </>
      )}

      <div className="mt-4 max-w-md">
        <Field label={t('settings.readme.baseUrl')} hint={t('settings.readme.baseUrlHint')}>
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
          {t('settings.save')}
        </Button>
      </FormActions>
    </Card>
  )
}
