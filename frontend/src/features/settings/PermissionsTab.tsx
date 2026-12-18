import { useState } from 'react'

import { settingsApi, useSettingsAction } from '@/api/settings'
import type { SettingsResponse, Sharing } from '@/api/types'
import { serverConfig } from '@/lib/bootstrap'
import { useT, type MessageKey } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { ActionStatus, Button, Field, FormActions, Select, Toggle } from '@/components/ui/Form'

/**
 * How far back a public visitor may look. -1 is "everything" and 0 is "nothing", which
 * is why the control is a list of named windows rather than a number field.
 */
const RANGES: { value: number; label: MessageKey }[] = [
  { value: 0, label: 'settings.sharing.range.nothing' },
  { value: 1, label: 'settings.sharing.range.day' },
  { value: 7, label: 'settings.sharing.range.week' },
  { value: 14, label: 'settings.sharing.range.twoWeeks' },
  { value: 30, label: 'settings.sharing.range.month' },
  { value: 183, label: 'settings.sharing.range.halfYear' },
  { value: 365, label: 'settings.sharing.range.year' },
  { value: -1, label: 'settings.sharing.range.everything' },
]

const CATEGORIES: { key: keyof Omit<Sharing, 'max_days'>; label: MessageKey }[] = [
  { key: 'projects', label: 'breakdown.projects' },
  { key: 'languages', label: 'breakdown.languages' },
  { key: 'editors', label: 'breakdown.editors' },
  { key: 'operating_systems', label: 'breakdown.os' },
  { key: 'machines', label: 'breakdown.machines' },
  { key: 'labels', label: 'breakdown.labels' },
  { key: 'activity_chart', label: 'settings.sharing.activityChart' },
]

export function PermissionsTab({ settings }: { settings: SettingsResponse }) {
  return (
    <>
      {serverConfig.features.leaderboardEnabled && <LeaderboardCard settings={settings} />}
      <SharingCard settings={settings} />
    </>
  )
}

function LeaderboardCard({ settings }: { settings: SettingsResponse }) {
  const t = useT()
  const action = useSettingsAction(settingsApi.updateLeaderboardOptIn)

  return (
    <Card title={t('settings.leaderboard.title')}>
      <Toggle
        label={t('settings.leaderboard.toggle')}
        hint={t('settings.leaderboard.hint')}
        checked={settings.user.public_leaderboard}
        disabled={action.state === 'pending'}
        onChange={(enabled) => action.run({ enabled })}
      />
      <FormActions status={<ActionStatus state={action.state} message={action.message} />}>
        {null}
      </FormActions>
    </Card>
  )
}

function SharingCard({ settings }: { settings: SettingsResponse }) {
  const t = useT()
  const [sharing, setSharing] = useState<Sharing>(settings.user.sharing)
  const action = useSettingsAction(settingsApi.updateSharing)

  const nothingShared = sharing.max_days === 0
  const update = (patch: Partial<Sharing>) => setSharing((current) => ({ ...current, ...patch }))

  return (
    <Card title={t('settings.sharing.title')} meta={t('settings.sharing.meta')}>
      <p className="text-sm text-fg-muted">{t('settings.sharing.text')}</p>

      <div className="mt-4 max-w-64">
        <Field label={t('settings.sharing.range')} hint={t('settings.sharing.rangeHint')}>
          {(id) => (
            <Select id={id} value={sharing.max_days} onChange={(event) => update({ max_days: Number(event.target.value) })}>
              {RANGES.map((range) => (
                <option key={range.value} value={range.value}>
                  {t(range.label)}
                </option>
              ))}
            </Select>
          )}
        </Field>
      </div>

      <div className="mt-3 grid gap-1 sm:grid-cols-2">
        {CATEGORIES.map((category) => (
          <Toggle
            key={category.key}
            label={t(category.label)}
            checked={sharing[category.key]}
            // With nothing shared, the individual switches cannot take effect, so they
            // are disabled rather than left looking meaningful.
            disabled={nothingShared}
            onChange={(value) => update({ [category.key]: value } as Partial<Sharing>)}
          />
        ))}
      </div>

      {nothingShared && <p className="mt-2 text-xs text-fg-subtle">{t('settings.sharing.nothingShared')}</p>}

      <FormActions status={<ActionStatus state={action.state} message={action.message} />}>
        <Button variant="primary" disabled={action.state === 'pending'} onClick={() => action.run(sharing)}>
          {t('settings.sharing.save')}
        </Button>
      </FormActions>
    </Card>
  )
}
