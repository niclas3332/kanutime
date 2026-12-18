import { useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import clsx from 'clsx'

import { settingsApi, useSettingsAction } from '@/api/settings'
import type { SettingsResponse } from '@/api/types'
import { serverConfig } from '@/lib/bootstrap'
import { useT, type MessageKey } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { ActionStatus, Button, Field, FormActions, TextInput, Toggle } from '@/components/ui/Form'

export function IntegrationsTab({ settings }: { settings: SettingsResponse }) {
  return (
    <>
      <WakatimeOAuthCard settings={settings} />
      <WakatimeApiKeyCard settings={settings} />
      <ShareablesLinkCard />
    </>
  )
}

/** Results the OAuth callback reports in `?wakatime=`, see routes/api/ui/settings_wakatime_oauth.go. */
const CALLBACK_RESULTS: Record<string, { key: MessageKey; ok: boolean }> = {
  connected: { key: 'wakatimeOAuth.result.connected', ok: true },
  not_configured: { key: 'wakatimeOAuth.result.notConfigured', ok: false },
  denied: { key: 'wakatimeOAuth.result.denied', ok: false },
  invalid_state: { key: 'wakatimeOAuth.result.invalidState', ok: false },
  conflict: { key: 'wakatimeOAuth.result.conflict', ok: false },
  no_code: { key: 'wakatimeOAuth.result.noCode', ok: false },
  exchange_failed: { key: 'wakatimeOAuth.result.exchangeFailed', ok: false },
  error: { key: 'wakatimeOAuth.result.error', ok: false },
}

/**
 * Reads the result WakaTime's redirect brought back and removes it from the address, so
 * a reload or a shared link does not repeat it.
 */
function useCallbackResult() {
  const [search, setSearch] = useSearchParams()
  const raw = search.get('wakatime')
  const [result] = useState(() => (raw ? (CALLBACK_RESULTS[raw] ?? CALLBACK_RESULTS.error) : null))

  useEffect(() => {
    if (raw === null) return
    const next = new URLSearchParams(search)
    next.delete('wakatime')
    setSearch(next, { replace: true })
  }, [raw, search, setSearch])

  return result
}

function WakatimeOAuthCard({ settings }: { settings: SettingsResponse }) {
  const t = useT()
  const callbackResult = useCallbackResult()
  const connection = settings.user.wakatime_connection
  const connected = connection === 'oauth'
  const enabled = settings.wakatime_oauth_enabled
  const redirectUrl = `${serverConfig.publicUrl}${serverConfig.basePath}/settings/oauth/wakatime/callback`

  const connect = useSettingsAction(settingsApi.connectWakatimeOAuth, {
    invalidate: [],
    onSuccess: (result) => window.location.assign(result.url),
  })
  const check = useSettingsAction(settingsApi.checkWakatimeOAuth)
  const disconnect = useSettingsAction(settingsApi.disconnectWakatimeOAuth)
  const runImport = useSettingsAction(settingsApi.importWakatime, { invalidate: [] })

  return (
    <Card
      title={t('wakatimeOAuth.title')}
      meta={connected ? t('wakatimeOAuth.connected') : t('settings.wakatime.notConnected')}
    >
      {settings.user.wakatime_api_key_deprecated && (
        <p role="status" className="mb-3 rounded-control border border-accent/60 px-3 py-2 text-sm text-fg">
          {t('wakatimeOAuth.deprecated')}
        </p>
      )}

      <p className="text-sm text-fg-muted">{t('wakatimeOAuth.text')}</p>
      {enabled ? (
        <p className="mt-2 text-xs text-fg-subtle">{t('settings.wakatime.privacy')}</p>
      ) : (
        <div className="mt-2 text-xs text-fg-subtle">
          <p>
            {t('wakatimeOAuth.notConfigured')}{' '}
            <a
              href="https://wakatime.com/apps"
              target="_blank"
              rel="noopener noreferrer"
              className="text-accent hover:text-fg"
            >
              wakatime.com/apps
            </a>{' '}
            {t('wakatimeOAuth.redirectUrl')}
          </p>
          <code className="mt-1 block break-all text-fg-muted">{redirectUrl}</code>
        </div>
      )}

      {enabled && !connected && connection === 'api_key' && (
        <p className="mt-2 text-xs text-fg-subtle">{t('wakatimeOAuth.apiKeyFirst')}</p>
      )}

      {enabled && (
        <FormActions
          status={
            <>
              {callbackResult && (
                <span role="status" className={clsx('text-xs', callbackResult.ok ? 'text-fg-muted' : 'text-danger')}>
                  {t(callbackResult.key)}
                </span>
              )}
              <ActionStatus state={connect.state} message={connect.message} />
              <ActionStatus state={check.state} message={check.message} />
              <ActionStatus state={disconnect.state} message={disconnect.message} />
              <ActionStatus state={runImport.state} message={runImport.message} />
            </>
          }
        >
          {connected ? (
            <>
              <Button disabled={check.state === 'pending'} onClick={() => check.run(undefined)}>
                {t('wakatimeOAuth.check')}
              </Button>
              {serverConfig.features.importEnabled && (
                <Button
                  disabled={runImport.state === 'pending'}
                  onClick={() => runImport.run({ use_legacy_importer: false })}
                >
                  {t('settings.wakatime.import')}
                </Button>
              )}
              <Button
                variant="danger"
                disabled={disconnect.state === 'pending'}
                onClick={() => disconnect.run(undefined)}
              >
                {t('settings.wakatime.disconnect')}
              </Button>
            </>
          ) : (
            <Button
              variant="primary"
              disabled={connection === 'api_key' || connect.state === 'pending'}
              onClick={() => connect.run(undefined)}
            >
              {t('wakatimeOAuth.connect')}
            </Button>
          )}
        </FormActions>
      )}
    </Card>
  )
}

/**
 * The relay by API key, as before the OAuth connection. Upstream keeps it for other wakapi
 * instances and calls it deprecated for WakaTime itself, so it sits folded away unless it
 * is the active connection.
 */
function WakatimeApiKeyCard({ settings }: { settings: SettingsResponse }) {
  const t = useT()
  const connection = settings.user.wakatime_connection
  const connected = connection === 'api_key'
  const [apiKey, setApiKey] = useState('')
  const [apiUrl, setApiUrl] = useState(settings.user.wakatime_api_url)
  const [legacyImporter, setLegacyImporter] = useState(false)

  const connect = useSettingsAction(settingsApi.updateWakatime, {
    onSuccess: () => setApiKey(''),
  })
  const runImport = useSettingsAction(settingsApi.importWakatime, { invalidate: [] })

  return (
    <Card
      title={t('wakatimeOAuth.apiKeyTitle')}
      meta={connected ? t('settings.wakatime.connected') : t('wakatimeOAuth.apiKeyMeta')}
    >
      <details open={connected} className="group">
        <summary className="cursor-pointer text-sm text-fg-muted hover:text-fg">
          {t('wakatimeOAuth.apiKeySummary')}
        </summary>

        <p className="mt-3 text-sm text-fg-muted">
          {t('wakatimeOAuth.apiKeyText')}{' '}
          <code className="break-all text-fg">https://&lt;server&gt;/api/compat/wakatime/v1</code>
        </p>
        <p className="mt-2 text-xs text-fg-subtle">{t('wakatimeOAuth.apiKeyOfficial')}</p>
        {connection === 'oauth' && (
          <p className="mt-2 text-xs text-fg-subtle">{t('wakatimeOAuth.oauthFirst')}</p>
        )}

        <div className="mt-4 grid gap-3 sm:grid-cols-2">
          <Field
            label={t('settings.wakatime.apiUrl')}
            hint={t('settings.wakatime.apiUrlHint', { url: settings.wakatime_api_url })}
          >
            {(id) => (
              <TextInput
                id={id}
                type="url"
                value={apiUrl}
                disabled={connected || connection === 'oauth'}
                placeholder={settings.wakatime_api_url}
                onChange={(event) => setApiUrl(event.target.value)}
              />
            )}
          </Field>
          <Field
            label={t('settings.wakatime.apiKey')}
            hint={connected ? t('settings.wakatime.apiKeyStored') : t('wakatimeOAuth.apiKeyHint')}
          >
            {(id) => (
              <TextInput
                id={id}
                type="password"
                autoComplete="off"
                value={apiKey}
                disabled={connected || connection === 'oauth'}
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
              disabled={!apiKey.trim() || connection === 'oauth' || connect.state === 'pending'}
              onClick={() => connect.run({ api_key: apiKey.trim(), api_url: apiUrl.trim() })}
            >
              {t('settings.wakatime.connect')}
            </Button>
          )}
        </FormActions>
      </details>
    </Card>
  )
}

/** Badges and the readme card moved to the Shareables page. */
function ShareablesLinkCard() {
  const t = useT()
  return (
    <Card title={t('shareables.integrationsLink.title')}>
      <p className="text-sm text-fg-muted">{t('shareables.integrationsLink.text')}</p>
      <div className="mt-3">
        <Link
          to="/shareables"
          className="inline-block rounded-control bg-accent px-3 py-1.5 text-sm font-medium text-on-accent hover:brightness-110"
        >
          {t('shareables.integrationsLink.action')}
        </Link>
      </div>
    </Card>
  )
}
