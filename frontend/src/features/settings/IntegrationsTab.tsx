import { useState } from 'react'
import { Link } from 'react-router'

import { settingsApi, useSettingsAction } from '@/api/settings'
import type { SettingsResponse } from '@/api/types'
import { serverConfig } from '@/lib/bootstrap'
import { useT } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { ActionStatus, Button, Field, FormActions, TextInput, Toggle } from '@/components/ui/Form'

export function IntegrationsTab({ settings }: { settings: SettingsResponse }) {
  return (
    <>
      <WakatimeCard settings={settings} />
      <ShareablesLinkCard />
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
