import { useState } from 'react'

import { settingsApi, useSettingsAction } from '@/api/settings'
import type { SettingsResponse } from '@/api/types'
import { useT, type MessageKey } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { ActionStatus, Button, Field, FormActions, Select, TextInput, Toggle } from '@/components/ui/Form'
import { EmptyState } from '@/components/ui/State'

/**
 * Entity types, matching the constants in models/summary.go. Only the types an alias
 * can actually target are offered.
 */
const ALIAS_TYPES: { value: number; label: MessageKey }[] = [
  { value: 0, label: 'settings.aliases.type.project' },
  { value: 1, label: 'settings.aliases.type.language' },
  { value: 2, label: 'settings.aliases.type.editor' },
  { value: 3, label: 'settings.aliases.type.os' },
  { value: 4, label: 'settings.aliases.type.machine' },
]

function aliasTypeLabel(type: number): MessageKey {
  return ALIAS_TYPES.find((entry) => entry.value === type)?.label ?? 'settings.aliases.type.unknown'
}

export function DataTab({ settings }: { settings: SettingsResponse }) {
  return (
    <>
      <UnknownProjectsCard settings={settings} />
      <AliasesCard settings={settings} />
      <LabelsCard settings={settings} />
      <LanguageMappingsCard settings={settings} />
      <TimeoutCard settings={settings} />
    </>
  )
}

function UnknownProjectsCard({ settings }: { settings: SettingsResponse }) {
  const t = useT()
  const action = useSettingsAction(settingsApi.updateExcludeUnknownProjects)

  return (
    <Card title={t('settings.unknownProjects.title')}>
      <Toggle
        label={t('settings.unknownProjects.toggle')}
        hint={t('settings.unknownProjects.hint')}
        checked={settings.user.exclude_unknown_projects}
        disabled={action.state === 'pending'}
        onChange={(enabled) => action.run({ enabled })}
      />
      <FormActions status={<ActionStatus state={action.state} message={action.message} />}>
        {null}
      </FormActions>
    </Card>
  )
}

function AliasesCard({ settings }: { settings: SettingsResponse }) {
  const t = useT()
  const [key, setKey] = useState('')
  const [value, setValue] = useState('')
  const [type, setType] = useState<number>(0)

  const create = useSettingsAction(settingsApi.createAlias, {
    onSuccess: () => {
      setKey('')
      setValue('')
    },
  })
  const remove = useSettingsAction((input: { key: string; type: number }) =>
    settingsApi.deleteAlias(input.key, input.type),
  )

  return (
    <Card title={t('settings.aliases.title')} meta={t('settings.aliases.meta')}>
      <p className="text-sm text-fg-muted">
        {t('settings.aliases.text')} <code className="text-fg">*</code> {t('settings.aliases.wildcard')}{' '}
        <code className="text-fg">wakapi-*</code>.
      </p>

      {settings.aliases.length === 0 ? (
        <EmptyState message={t('settings.aliases.empty')} />
      ) : (
        <ul className="mt-3 divide-y divide-ink-700">
          {settings.aliases.map((alias) => (
            <li key={`${alias.type}-${alias.key}`} className="flex items-start gap-3 py-2">
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-baseline gap-2">
                  <span className="text-sm font-medium text-fg">{alias.key}</span>
                  <span className="eyebrow">{t(aliasTypeLabel(alias.type))}</span>
                </div>
                <div className="mt-0.5 truncate text-xs text-fg-subtle">
                  {t('settings.aliases.from', { values: alias.values.join(', ') })}
                </div>
              </div>
              <Button
                variant="danger"
                disabled={remove.state === 'pending'}
                onClick={() => remove.run({ key: alias.key, type: alias.type })}
              >
                {t('settings.remove')}
              </Button>
            </li>
          ))}
        </ul>
      )}

      <div className="mt-4 grid gap-3 sm:grid-cols-[1fr_1fr_10rem]">
        <Field label={t('settings.aliases.original')} hint={t('settings.aliases.originalHint')}>
          {(id) => <TextInput id={id} value={value} onChange={(event) => setValue(event.target.value)} />}
        </Field>
        <Field label={t('settings.aliases.shownAs')} hint={t('settings.aliases.shownAsHint')}>
          {(id) => <TextInput id={id} value={key} onChange={(event) => setKey(event.target.value)} />}
        </Field>
        <Field label={t('settings.aliases.type')}>
          {(id) => (
            <Select id={id} value={type} onChange={(event) => setType(Number(event.target.value))}>
              {ALIAS_TYPES.map((entry) => (
                <option key={entry.value} value={entry.value}>
                  {t(entry.label)}
                </option>
              ))}
            </Select>
          )}
        </Field>
      </div>

      <FormActions
        status={
          <>
            <ActionStatus state={create.state} message={create.message} />
            <ActionStatus state={remove.state} message={remove.message} />
          </>
        }
      >
        <Button
          variant="primary"
          disabled={!key.trim() || !value.trim() || create.state === 'pending'}
          onClick={() => create.run({ key: key.trim(), value: value.trim(), type })}
        >
          {t('settings.aliases.add')}
        </Button>
      </FormActions>
    </Card>
  )
}

function LabelsCard({ settings }: { settings: SettingsResponse }) {
  const t = useT()
  const [label, setLabel] = useState('')
  const [selected, setSelected] = useState<string[]>([])

  const create = useSettingsAction(settingsApi.createLabels, {
    onSuccess: () => {
      setLabel('')
      setSelected([])
    },
  })
  const remove = useSettingsAction((input: { label: string; project: string }) =>
    settingsApi.deleteLabel(input.label, input.project),
  )

  return (
    <Card title={t('settings.labels.title')} meta={t('settings.labels.meta')}>
      <p className="text-sm text-fg-muted">{t('settings.labels.text')}</p>

      {settings.labels.length === 0 ? (
        <EmptyState message={t('settings.labels.empty')} />
      ) : (
        <ul className="mt-3 space-y-3">
          {settings.labels.map((group) => (
            <li key={group.label}>
              <div className="text-sm font-medium text-fg">{group.label}</div>
              <ul className="mt-1.5 flex flex-wrap gap-1.5">
                {group.projects.map((project) => (
                  <li key={project}>
                    {/* The chip is the project; its × removes just that one assignment. */}
                    <span className="inline-flex items-center gap-1.5 rounded-full border border-ink-700 bg-ink-800 py-1 pr-1 pl-2.5 text-xs text-fg-muted">
                      {project}
                      <button
                        type="button"
                        aria-label={t('settings.labels.removeProject', { project, label: group.label })}
                        disabled={remove.state === 'pending'}
                        onClick={() => remove.run({ label: group.label, project })}
                        className="flex h-4 w-4 items-center justify-center rounded-full text-fg-subtle transition-colors hover:bg-ink-700 hover:text-danger"
                      >
                        ×
                      </button>
                    </span>
                  </li>
                ))}
              </ul>
            </li>
          ))}
        </ul>
      )}

      <div className="mt-4 grid gap-3 sm:grid-cols-2">
        <Field label={t('settings.labels.label')}>
          {(id) => (
            <TextInput id={id} value={label} placeholder="work" onChange={(event) => setLabel(event.target.value)} />
          )}
        </Field>
        <Field
          label={t('settings.labels.projects')}
          hint={
            selected.length > 0
              ? t('settings.labels.selected', { n: selected.length })
              : t('settings.labels.pickHint')
          }
        >
          {(id) => (
            <select
              id={id}
              multiple
              size={Math.min(6, Math.max(3, settings.projects.length))}
              value={selected}
              onChange={(event) => setSelected(Array.from(event.target.selectedOptions, (option) => option.value))}
              className="w-full rounded-control border border-ink-700 bg-ink-800 px-3 py-2 text-sm text-fg"
            >
              {settings.projects.map((project) => (
                <option key={project} value={project}>
                  {project}
                </option>
              ))}
            </select>
          )}
        </Field>
      </div>

      <FormActions
        status={
          <>
            <ActionStatus state={create.state} message={create.message} />
            <ActionStatus state={remove.state} message={remove.message} />
          </>
        }
      >
        <Button
          variant="primary"
          disabled={!label.trim() || selected.length === 0 || create.state === 'pending'}
          onClick={() => create.run({ label: label.trim(), projects: selected })}
        >
          {t('settings.labels.assign')}
        </Button>
      </FormActions>
    </Card>
  )
}

function LanguageMappingsCard({ settings }: { settings: SettingsResponse }) {
  const t = useT()
  const [extension, setExtension] = useState('')
  const [language, setLanguage] = useState('')

  const create = useSettingsAction(settingsApi.createLanguageMapping, {
    onSuccess: () => {
      setExtension('')
      setLanguage('')
    },
  })
  const remove = useSettingsAction(settingsApi.deleteLanguageMapping)

  return (
    <Card title={t('settings.mappings.title')} meta={t('settings.mappings.meta')}>
      <p className="text-sm text-fg-muted">{t('settings.mappings.text')}</p>

      {settings.language_mappings.length === 0 ? (
        <EmptyState message={t('settings.mappings.empty')} />
      ) : (
        <ul className="mt-3 divide-y divide-ink-700">
          {settings.language_mappings.map((mapping) => (
            <li key={mapping.id} className="flex items-center gap-3 py-2 text-sm">
              <code className="text-fg">.{mapping.extension}</code>
              <span className="text-fg-subtle">→</span>
              <span className="text-fg">{mapping.language}</span>
              <Button
                variant="danger"
                className="ml-auto"
                disabled={remove.state === 'pending'}
                onClick={() => remove.run(mapping.id)}
              >
                {t('settings.remove')}
              </Button>
            </li>
          ))}
        </ul>
      )}

      <div className="mt-4 grid gap-3 sm:grid-cols-2">
        <Field label={t('settings.mappings.extension')} hint={t('settings.mappings.extensionHint')}>
          {(id) => (
            <TextInput id={id} value={extension} placeholder="vue" onChange={(event) => setExtension(event.target.value)} />
          )}
        </Field>
        <Field label={t('settings.mappings.language')}>
          {(id) => (
            <TextInput id={id} value={language} placeholder="Vue" onChange={(event) => setLanguage(event.target.value)} />
          )}
        </Field>
      </div>

      <FormActions
        status={
          <>
            <ActionStatus state={create.state} message={create.message} />
            <ActionStatus state={remove.state} message={remove.message} />
          </>
        }
      >
        <Button
          variant="primary"
          disabled={!extension.trim() || !language.trim() || create.state === 'pending'}
          onClick={() => create.run({ extension: extension.trim(), language: language.trim() })}
        >
          {t('settings.mappings.add')}
        </Button>
      </FormActions>
    </Card>
  )
}

function TimeoutCard({ settings }: { settings: SettingsResponse }) {
  const t = useT()
  const [minutes, setMinutes] = useState(Math.round(settings.user.heartbeats_timeout_sec / 60))
  const action = useSettingsAction(settingsApi.updateHeartbeatsTimeout)

  return (
    <Card title={t('settings.timeout.title')}>
      <p className="text-sm text-fg-muted">{t('settings.timeout.text')}</p>

      <div className="mt-3 max-w-48">
        <Field label={t('settings.timeout.minutes')} hint={t('settings.timeout.minutesHint')}>
          {(id) => (
            <TextInput
              id={id}
              type="number"
              min={1}
              max={60}
              value={minutes}
              onChange={(event) => setMinutes(Number(event.target.value))}
            />
          )}
        </Field>
      </div>

      <FormActions status={<ActionStatus state={action.state} message={action.message} />}>
        <Button variant="primary" disabled={action.state === 'pending'} onClick={() => action.run({ minutes })}>
          {t('settings.timeout.save')}
        </Button>
      </FormActions>
    </Card>
  )
}
