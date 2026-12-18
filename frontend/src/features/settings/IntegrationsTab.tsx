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

function WakatimeCard({ settings }: { settings: SettingsResponse }) {
  const connected = settings.user.wakatime_connected
  const [apiKey, setApiKey] = useState('')
  const [apiUrl, setApiUrl] = useState(settings.user.wakatime_api_url)
  const [legacyImporter, setLegacyImporter] = useState(false)

  const connect = useSettingsAction(settingsApi.updateWakatime, {
    onSuccess: () => setApiKey(''),
  })
  const runImport = useSettingsAction(settingsApi.importWakatime, { invalidate: [] })

  return (
    <Card title="WakaTime" meta={connected ? 'connected' : 'not connected'}>
      <p className="text-sm text-fg-muted">
        Relay every heartbeat this instance receives on to WakaTime, so you can use both
        at once. Point the URL at another wakapi instance's{' '}
        <code className="text-fg">/api/compat/wakatime/v1</code> to forward there instead.
      </p>
      <p className="mt-2 text-xs text-fg-subtle">
        The operators of this server can read your WakaTime data while this is on. Leave it
        off if that is not acceptable to you.
      </p>

      <div className="mt-4 grid gap-3 sm:grid-cols-2">
        <Field label="API URL" hint={`Leave empty for ${settings.wakatime_api_url}.`}>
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
          label="API key"
          hint={connected ? 'Stored. Disconnect to replace it.' : 'From your WakaTime account settings.'}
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
            label="Use the legacy importer"
            hint="Slower, but works when the normal import keeps failing."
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
                Import my WakaTime data
              </Button>
            )}
            <Button
              variant="danger"
              disabled={connect.state === 'pending'}
              onClick={() => connect.run({ api_key: '', api_url: '' })}
            >
              Disconnect
            </Button>
          </>
        ) : (
          <Button
            variant="primary"
            disabled={!apiKey.trim() || connect.state === 'pending'}
            onClick={() => connect.run({ api_key: apiKey.trim(), api_url: apiUrl.trim() })}
          >
            Connect
          </Button>
        )}
      </FormActions>
    </Card>
  )
}
