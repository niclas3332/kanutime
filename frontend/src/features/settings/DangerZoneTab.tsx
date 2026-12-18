import { useState } from 'react'

import { settingsApi, useSettingsAction } from '@/api/settings'
import type { SettingsResponse } from '@/api/types'
import { appUrl } from '@/api/client'
import { useT } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { ActionStatus, Button, Field, FormActions, TextInput } from '@/components/ui/Form'

/**
 * A destructive action asks for the thing it is about to destroy, typed out.
 *
 * A yes/no dialog is answered reflexively; typing the name is the smallest gate that
 * actually requires reading what is about to happen.
 */
function ConfirmBox({
  expect,
  label,
  hint,
  actionLabel,
  onConfirm,
  disabled,
}: {
  expect: string
  label: string
  hint: string
  actionLabel: string
  onConfirm: () => void
  disabled?: boolean
}) {
  const [typed, setTyped] = useState('')

  return (
    <div className="flex flex-wrap items-end gap-3">
      <Field label={label} hint={hint} className="min-w-56 flex-1">
        {(id) => (
          <TextInput id={id} value={typed} placeholder={expect} onChange={(event) => setTyped(event.target.value)} />
        )}
      </Field>
      <Button
        variant="danger"
        disabled={disabled || typed !== expect}
        onClick={() => {
          onConfirm()
          setTyped('')
        }}
      >
        {actionLabel}
      </Button>
    </div>
  )
}

export function DangerZoneTab({ settings }: { settings: SettingsResponse }) {
  return (
    <>
      <RegenerateCard />
      <UsernameCard settings={settings} />
      <ClearDataCard settings={settings} />
      <DeleteAccountCard settings={settings} />
    </>
  )
}

function RegenerateCard() {
  const t = useT()
  const action = useSettingsAction(settingsApi.regenerateSummaries, { invalidate: [] })

  return (
    <Card title={t('settings.regenerate.title')}>
      <p className="text-sm text-fg-muted">{t('settings.regenerate.text')}</p>
      <FormActions status={<ActionStatus state={action.state} message={action.message} />}>
        <Button disabled={action.state === 'pending'} onClick={() => action.run(undefined as never)}>
          {t('settings.regenerate.button')}
        </Button>
      </FormActions>
    </Card>
  )
}

function UsernameCard({ settings }: { settings: SettingsResponse }) {
  const t = useT()
  const [username, setUsername] = useState('')

  const action = useSettingsAction(settingsApi.changeUsername, {
    onSuccess: (result) => {
      // A local session is keyed on the old username, so it cannot survive the change.
      if ((result as { relogin_required: boolean }).relogin_required) {
        window.location.assign(appUrl('/login'))
      }
    },
  })

  return (
    <Card title={t('settings.username.title')}>
      <p className="text-sm text-fg-muted">{t('settings.username.text')}</p>

      <div className="mt-3 flex flex-wrap items-end gap-3">
        <Field label={t('settings.username.new')} hint={t('settings.username.newHint')} className="min-w-56 flex-1">
          {(id) => (
            <TextInput
              id={id}
              value={username}
              placeholder={settings.user.id}
              onChange={(event) => setUsername(event.target.value)}
            />
          )}
        </Field>
        <Button
          variant="danger"
          disabled={!username.trim() || username.trim() === settings.user.id || action.state === 'pending'}
          onClick={() => action.run({ username: username.trim() })}
        >
          {t('settings.username.button')}
        </Button>
      </div>

      <FormActions status={<ActionStatus state={action.state} message={action.message} />}>
        {null}
      </FormActions>
    </Card>
  )
}

function ClearDataCard({ settings }: { settings: SettingsResponse }) {
  const t = useT()
  const action = useSettingsAction(settingsApi.clearData, { invalidate: [] })

  return (
    <Card title={t('settings.clearData.title')}>
      <p className="text-sm text-fg-muted">{t('settings.clearData.text')}</p>
      <div className="mt-3">
        <ConfirmBox
          expect={settings.user.id}
          label={t('settings.confirmUsername')}
          hint={t('settings.clearData.hint')}
          actionLabel={t('settings.clearData.button')}
          disabled={action.state === 'pending'}
          onConfirm={() => action.run(undefined as never)}
        />
      </div>
      <FormActions status={<ActionStatus state={action.state} message={action.message} />}>
        {null}
      </FormActions>
    </Card>
  )
}

function DeleteAccountCard({ settings }: { settings: SettingsResponse }) {
  const t = useT()
  const action = useSettingsAction(settingsApi.deleteAccount, {
    invalidate: [],
    onSuccess: () => window.location.assign(appUrl('/')),
  })

  return (
    <Card title={t('settings.deleteAccount.title')}>
      <p className="text-sm text-fg-muted">{t('settings.deleteAccount.text')}</p>
      <div className="mt-3">
        <ConfirmBox
          expect={settings.user.id}
          label={t('settings.confirmUsername')}
          hint={t('settings.deleteAccount.hint')}
          actionLabel={t('settings.deleteAccount.button')}
          disabled={action.state === 'pending'}
          onConfirm={() => action.run(undefined as never)}
        />
      </div>
      <FormActions status={<ActionStatus state={action.state} message={action.message} />}>
        {null}
      </FormActions>
    </Card>
  )
}
