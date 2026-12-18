import { useEffect, useState } from 'react'

import { settingsApi, useBranding, useSettingsAction } from '@/api/settings'
import type { Branding } from '@/api/types'
import { useT, type MessageKey } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { ActionStatus, Button, Field, FormActions, TextInput } from '@/components/ui/Form'
import { ErrorState, LoadingRows } from '@/components/ui/State'
import { AiPricesCard } from './AiPricesCard'

type FieldSpec = {
  key: keyof Branding
  label: MessageKey
  hint?: MessageKey
  type?: 'text' | 'url' | 'color'
}

const IDENTITY: FieldSpec[] = [
  { key: 'instance_name', label: 'settings.admin.instanceName', hint: 'settings.admin.instanceNameHint' },
  { key: 'logo_url', label: 'settings.admin.logo', hint: 'settings.admin.logoHint', type: 'url' },
  { key: 'footer_text', label: 'settings.admin.footerText' },
  { key: 'footer_url', label: 'settings.admin.footerUrl', type: 'url' },
]

const BADGES: FieldSpec[] = [
  { key: 'badge_label', label: 'settings.admin.badgeLabel', hint: 'settings.admin.badgeLabelHint' },
  { key: 'badge_color', label: 'settings.admin.badgeColor', hint: 'settings.admin.badgeColorHint' },
  { key: 'readme_card_title', label: 'settings.admin.readmeTitle' },
]

const ACTIVITY: FieldSpec[] = [
  { key: 'activity_title', label: 'settings.admin.activityTitle' },
  { key: 'activity_logo_url', label: 'settings.admin.activityLogo', hint: 'settings.admin.activityLogoHint', type: 'url' },
  { key: 'activity_color_min_dark', label: 'settings.admin.minDark', type: 'color' },
  { key: 'activity_color_max_dark', label: 'settings.admin.maxDark', type: 'color' },
  { key: 'activity_color_min_light', label: 'settings.admin.minLight', type: 'color' },
  { key: 'activity_color_max_light', label: 'settings.admin.maxLight', type: 'color' },
]

export function AdminTab() {
  const t = useT()
  const query = useBranding(true)
  const [draft, setDraft] = useState<Branding | null>(null)
  const [rejected, setRejected] = useState<string[]>([])

  // The form holds the stored overrides, not the effective values, and shows what is
  // in effect as the placeholder. Blank therefore keeps meaning "derive this", so
  // renaming the instance later renames everything that follows from it.
  useEffect(() => {
    if (query.data && !draft) setDraft(query.data.overrides)
  }, [query.data, draft])

  const action = useSettingsAction(settingsApi.updateBranding, {
    invalidate: [['branding']],
    onSuccess: (result) => setRejected((result as { rejected: string[] }).rejected ?? []),
  })

  if (query.isError) {
    return (
      <ErrorState
        message={t('settings.admin.loadError', { error: (query.error as Error).message })}
        onRetry={() => query.refetch()}
      />
    )
  }
  if (query.isPending || !draft || !query.data) {
    return (
      <Card>
        <LoadingRows rows={6} />
      </Card>
    )
  }

  const effective = query.data.effective
  const update = (key: keyof Branding, value: string) =>
    setDraft((current) => (current ? { ...current, [key]: value } : current))

  function renderFields(specs: FieldSpec[]) {
    return (
      <div className="grid gap-4 sm:grid-cols-2">
        {specs.map((spec) => {
          const inherited = draft![spec.key] === ''
          return (
            <Field
              key={spec.key}
              label={t(spec.label)}
              hint={
                rejected.includes(spec.key)
                  ? t('settings.admin.rejected')
                  : inherited
                    ? t('settings.admin.inUse', { value: effective[spec.key] || t('settings.admin.none') })
                    : spec.hint && t(spec.hint)
              }
            >
              {(id) =>
                spec.type === 'color' ? (
                  <div className="flex items-center gap-2">
                    <input
                      type="color"
                      aria-label={t(spec.label)}
                      value={draft![spec.key] || effective[spec.key]}
                      onChange={(event) => update(spec.key, event.target.value)}
                      className="h-9 w-10 shrink-0 rounded-control border border-ink-700 bg-ink-800"
                    />
                    <TextInput
                      id={id}
                      value={draft![spec.key]}
                      placeholder={effective[spec.key]}
                      onChange={(event) => update(spec.key, event.target.value)}
                    />
                  </div>
                ) : (
                  <TextInput
                    id={id}
                    type={spec.type === 'url' ? 'url' : 'text'}
                    value={draft![spec.key]}
                    placeholder={effective[spec.key]}
                    onChange={(event) => update(spec.key, event.target.value)}
                  />
                )
              }
            </Field>
          )
        })}
      </div>
    )
  }

  const save = (
    <FormActions status={<ActionStatus state={action.state} message={action.message} />}>
      <Button
        onClick={() => {
          // Clearing every field is what "use the config file" means here: blank
          // fields inherit, so this drops the overrides rather than pinning them.
          setDraft(Object.fromEntries(Object.keys(draft!).map((key) => [key, ''])) as Branding)
          setRejected([])
        }}
      >
        {t('settings.admin.clearAll')}
      </Button>
      <Button variant="primary" disabled={action.state === 'pending'} onClick={() => action.run(draft!)}>
        {t('settings.admin.save')}
      </Button>
    </FormActions>
  )

  return (
    <>
      <Card title={t('settings.admin.identity')}>
        <p className="text-sm text-fg-muted">{t('settings.admin.identityText')}</p>
        <div className="mt-4">{renderFields(IDENTITY)}</div>
        <div className="mt-4 flex items-center gap-2 rounded-control border border-ink-700 bg-ink-900 px-3 py-2">
          {draft.logo_url || effective.logo_url ? (
            <img src={draft.logo_url || effective.logo_url} alt="" className="h-5 w-5 object-contain" />
          ) : (
            <span
              aria-hidden="true"
              className="inline-block h-5 w-5 rounded-full border-2 border-accent border-r-transparent"
            />
          )}
          <span className="text-sm text-fg">{draft.instance_name || effective.instance_name}</span>
          <span className="eyebrow ml-auto">{t('settings.admin.preview')}</span>
        </div>
      </Card>

      <Card title={t('settings.admin.badges')}>{renderFields(BADGES)}</Card>

      <Card title={t('settings.admin.activity')}>
        <p className="text-sm text-fg-muted">{t('settings.admin.activityText')}</p>
        <div className="mt-4">{renderFields(ACTIVITY)}</div>
        {save}
      </Card>

      <AiPricesCard />
    </>
  )
}
