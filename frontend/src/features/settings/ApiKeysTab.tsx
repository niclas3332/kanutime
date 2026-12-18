import { useState } from 'react'

import { settingsApi, useSettingsAction } from '@/api/settings'
import type { SettingsResponse } from '@/api/types'
import { appUrl } from '@/api/client'
import { useT } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { ActionStatus, Button, Field, FormActions, TextInput, Toggle } from '@/components/ui/Form'

export function ApiKeysTab({ settings }: { settings: SettingsResponse }) {
  return (
    <>
      <KeyListCard settings={settings} />
      <NewKeyCard />
    </>
  )
}

/** A key is a secret: hidden by default, revealed on request, copyable either way. */
function KeyValue({ value }: { value: string }) {
  const t = useT()
  const [revealed, setRevealed] = useState(false)
  const [copied, setCopied] = useState(false)

  return (
    <div className="flex flex-wrap items-center gap-2">
      <code className="min-w-0 flex-1 truncate rounded-control border border-ink-700 bg-ink-900 px-3 py-1.5 text-xs text-fg-muted">
        {revealed ? value : '•'.repeat(Math.min(value.length, 36))}
      </code>
      <Button onClick={() => setRevealed((current) => !current)}>
        {revealed ? t('settings.apiKeys.hide') : t('settings.apiKeys.show')}
      </Button>
      <Button
        onClick={() =>
          navigator.clipboard.writeText(value).then(
            () => setCopied(true),
            () => setCopied(false),
          )
        }
      >
        {copied ? t('settings.copied') : t('settings.copy')}
      </Button>
    </div>
  )
}

function KeyListCard({ settings }: { settings: SettingsResponse }) {
  const t = useT()
  const reset = useSettingsAction(settingsApi.resetApiKey)
  const remove = useSettingsAction(settingsApi.deleteApiKey)
  const [confirmingReset, setConfirmingReset] = useState(false)

  return (
    <Card title={t('settings.apiKeys.title')}>
      <p className="text-sm text-fg-muted">
        {t('settings.apiKeys.text')}{' '}
        <a href={appUrl('/setup')} className="text-accent hover:text-fg">
          {t('settings.apiKeys.setupLink')}
        </a>
      </p>

      <ul className="mt-3 space-y-4">
        {settings.api_keys.map((key) => (
          <li key={key.api_key}>
            <div className="mb-1.5 flex flex-wrap items-center gap-2">
              <span className="text-sm font-medium text-fg">{key.label}</span>
              {key.read_only && <span className="eyebrow">{t('settings.apiKeys.readOnlyBadge')}</span>}
              {key.primary ? (
                <span className="eyebrow">{t('settings.apiKeys.mainKey')}</span>
              ) : (
                <Button
                  variant="danger"
                  className="ml-auto"
                  disabled={remove.state === 'pending'}
                  onClick={() => remove.run(key.api_key)}
                >
                  {t('settings.delete')}
                </Button>
              )}
            </div>
            <KeyValue value={key.api_key} />
          </li>
        ))}
      </ul>

      <FormActions
        status={
          <>
            <ActionStatus state={reset.state} message={reset.message} />
            <ActionStatus state={remove.state} message={remove.message} />
          </>
        }
      >
        {confirmingReset ? (
          <>
            <span className="text-xs text-fg-muted">{t('settings.apiKeys.regenerateWarning')}</span>
            <Button onClick={() => setConfirmingReset(false)}>{t('settings.cancel')}</Button>
            <Button
              variant="danger"
              disabled={reset.state === 'pending'}
              onClick={() => {
                setConfirmingReset(false)
                reset.run(undefined as never)
              }}
            >
              {t('settings.apiKeys.regenerateAnyway')}
            </Button>
          </>
        ) : (
          <Button onClick={() => setConfirmingReset(true)}>{t('settings.apiKeys.regenerate')}</Button>
        )}
      </FormActions>
    </Card>
  )
}

function NewKeyCard() {
  const t = useT()
  const [label, setLabel] = useState('')
  const [readOnly, setReadOnly] = useState(false)

  const create = useSettingsAction(
    async (input: { label: string; read_only: boolean }) => {
      const key = await settingsApi.createApiKey(input)
      return { ...key, message: t('settings.apiKeys.created', { label: key.label }) }
    },
    { onSuccess: () => setLabel('') },
  )

  return (
    <Card title={t('settings.apiKeys.newTitle')}>
      <p className="text-sm text-fg-muted">{t('settings.apiKeys.newText')}</p>

      <div className="mt-3 max-w-md">
        <Field label={t('settings.apiKeys.name')}>
          {(id) => (
            <TextInput
              id={id}
              value={label}
              placeholder={t('settings.apiKeys.namePlaceholder')}
              onChange={(event) => setLabel(event.target.value)}
            />
          )}
        </Field>
      </div>

      <div className="mt-2">
        <Toggle
          label={t('settings.apiKeys.readOnly')}
          hint={t('settings.apiKeys.readOnlyHint')}
          checked={readOnly}
          onChange={setReadOnly}
        />
      </div>

      <FormActions status={<ActionStatus state={create.state} message={create.message} />}>
        <Button
          variant="primary"
          disabled={!label.trim() || create.state === 'pending'}
          onClick={() => create.run({ label: label.trim(), read_only: readOnly })}
        >
          {t('settings.apiKeys.create')}
        </Button>
      </FormActions>
    </Card>
  )
}
