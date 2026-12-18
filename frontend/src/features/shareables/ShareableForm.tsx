import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'

import { ApiError, request } from '@/api/client'
import type { Shareable, ShareableConfig, ShareableKind, ShareableTokenResponse } from '@/api/types'
import { useLanguage, useT, type MessageKey } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { Button, Field, FormActions, Select, TextInput, Toggle } from '@/components/ui/Form'
import { Preview } from './Preview'
import { AI_FIGURES, INTERVALS, KINDS, KIND_FIELDS, defaultConfig, fitConfig, kindLabel } from './shared'

const splitList = (value: string) =>
  value
    .split(',')
    .map((part) => part.trim())
    .filter(Boolean)

/**
 * Create or edit one shareable. The preview on the right is rendered by the server from
 * the draft, so it shows exactly what the public url will show.
 */
export function ShareableForm({
  shareable,
  onCreated,
  onDone,
}: {
  shareable?: Shareable
  onCreated: (result: ShareableTokenResponse) => void
  onDone: () => void
}) {
  const t = useT()
  const language = useLanguage()
  const client = useQueryClient()
  const [kind, setKind] = useState<ShareableKind>(shareable?.kind ?? 'languages')
  const [config, setConfig] = useState<ShareableConfig>(shareable?.config ?? defaultConfig('languages', language))
  // Comma lists are kept as typed, so a trailing comma does not vanish while typing.
  const [projectsText, setProjectsText] = useState(config.projects.join(', '))
  const [languagesText, setLanguagesText] = useState(config.languages.join(', '))
  const fields = KIND_FIELDS[kind]
  const has = (field: (typeof fields)[number]) => fields.includes(field)

  const update = (patch: Partial<ShareableConfig>) => setConfig((current) => ({ ...current, ...patch }))

  const save = useMutation({
    mutationFn: async (): Promise<ShareableTokenResponse | null> => {
      if (shareable) {
        await request<Shareable>(`/shareables/${shareable.id}`, { method: 'PUT', body: { enabled: shareable.enabled, config } })
        return null
      }
      return request<ShareableTokenResponse>('/shareables', { method: 'POST', body: { kind, config } })
    },
    onSuccess: async (created) => {
      await client.invalidateQueries({ queryKey: ['shareables'] })
      if (created) onCreated(created)
      onDone()
    },
  })

  const changeKind = (next: ShareableKind) => {
    setKind(next)
    const fitted = fitConfig(next, config)
    if (next === 'ai' && config.ai_figures.length === 0) fitted.ai_figures = defaultConfig('ai', language).ai_figures
    setConfig(fitted)
    setProjectsText(fitted.projects.join(', '))
    setLanguagesText(fitted.languages.join(', '))
  }

  const toggleFigure = (figure: (typeof AI_FIGURES)[number], on: boolean) =>
    update({ ai_figures: on ? [...config.ai_figures, figure] : config.ai_figures.filter((f) => f !== figure) })

  return (
    <Card title={shareable ? t('shareables.editTitle') : t('shareables.new')} meta={shareable ? kindLabel(kind, t) : undefined}>
      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <div className="min-w-0 space-y-4">
          {!shareable && (
            <Field label={t('shareables.field.kind')} hint={t(`shareables.kindHint.${kind}` as MessageKey)}>
              {(id) => (
                <Select id={id} value={kind} onChange={(event) => changeKind(event.target.value as ShareableKind)}>
                  {KINDS.map((option) => (
                    <option key={option} value={option}>
                      {kindLabel(option, t)}
                    </option>
                  ))}
                </Select>
              )}
            </Field>
          )}

          <div className="grid gap-3 sm:grid-cols-2">
            <Field label={t('shareables.field.name')} hint={t('shareables.field.nameHint')}>
              {(id) => (
                <TextInput id={id} maxLength={80} value={config.name} onChange={(event) => update({ name: event.target.value })} />
              )}
            </Field>
            {has('title') && (
              <Field label={t('shareables.field.title')} hint={t('shareables.field.titleHint')}>
                {(id) => (
                  <TextInput id={id} maxLength={80} value={config.title} onChange={(event) => update({ title: event.target.value })} />
                )}
              </Field>
            )}
            {(has('interval') || has('weeklyInterval')) && (
              <Field label={t('shareables.field.interval')}>
                {(id) => (
                  <Select id={id} value={config.interval} onChange={(event) => update({ interval: event.target.value })}>
                    {(has('weeklyInterval') ? (['week', 'last_7_days'] as const) : INTERVALS).map((interval) => (
                      <option key={interval} value={interval}>
                        {t(`range.${interval}` as MessageKey)}
                      </option>
                    ))}
                  </Select>
                )}
              </Field>
            )}
            {has('theme') && (
              <Field label={t('shareables.field.theme')}>
                {(id) => (
                  <Select id={id} value={config.theme} onChange={(event) => update({ theme: event.target.value as ShareableConfig['theme'] })}>
                    <option value="dark">{t('shareables.theme.dark')}</option>
                    <option value="light">{t('shareables.theme.light')}</option>
                  </Select>
                )}
              </Field>
            )}
            {has('lang') && (
              <Field label={t('shareables.field.lang')}>
                {(id) => (
                  <Select id={id} value={config.lang} onChange={(event) => update({ lang: event.target.value as ShareableConfig['lang'] })}>
                    <option value="en">English</option>
                    <option value="de">Deutsch</option>
                  </Select>
                )}
              </Field>
            )}
            {has('limit') && (
              <Field label={t('shareables.field.limit')}>
                {(id) => (
                  <Select id={id} value={config.limit} onChange={(event) => update({ limit: Number(event.target.value) })}>
                    {Array.from({ length: 10 }, (_, i) => i + 1).map((n) => (
                      <option key={n} value={n}>
                        {n}
                      </option>
                    ))}
                  </Select>
                )}
              </Field>
            )}
            {has('project') && (
              <Field label={t('shareables.field.project')} hint={t('shareables.field.projectHint')}>
                {(id) => (
                  <TextInput
                    id={id}
                    value={config.projects[0] ?? ''}
                    onChange={(event) => update({ projects: event.target.value.trim() ? [event.target.value.trim()] : [] })}
                  />
                )}
              </Field>
            )}
            {has('projects') && (
              <Field label={t('shareables.field.projects')} hint={t('shareables.field.projectsHint')}>
                {(id) => (
                  <TextInput
                    id={id}
                    value={projectsText}
                    onChange={(event) => {
                      setProjectsText(event.target.value)
                      update({ projects: splitList(event.target.value) })
                    }}
                  />
                )}
              </Field>
            )}
            {has('languages') && (
              <Field label={t('shareables.field.languages')} hint={t('shareables.field.languagesHint')}>
                {(id) => (
                  <TextInput
                    id={id}
                    value={languagesText}
                    onChange={(event) => {
                      setLanguagesText(event.target.value)
                      update({ languages: splitList(event.target.value) })
                    }}
                  />
                )}
              </Field>
            )}
            {has('badge') && (
              <>
                <Field label={t('shareables.field.label')} hint={t('shareables.field.labelHint')}>
                  {(id) => (
                    <TextInput id={id} maxLength={40} value={config.label} onChange={(event) => update({ label: event.target.value })} />
                  )}
                </Field>
                <Field label={t('shareables.field.color')} hint={t('shareables.field.colorHint')}>
                  {(id) => (
                    <TextInput
                      id={id}
                      maxLength={7}
                      value={config.color}
                      placeholder="ffc53d"
                      onChange={(event) => update({ color: event.target.value })}
                    />
                  )}
                </Field>
              </>
            )}
          </div>

          {(has('showLanguages') || has('showProjects') || has('showActivity')) && (
            <div className="-mx-2">
              {has('showLanguages') && (
                <Toggle label={t('shareables.field.showLanguages')} checked={config.show_languages} onChange={(value) => update({ show_languages: value })} />
              )}
              {has('showProjects') && (
                <Toggle
                  label={t('shareables.field.showProjects')}
                  hint={t('shareables.field.showProjectsHint')}
                  checked={config.show_projects}
                  onChange={(value) => update({ show_projects: value })}
                />
              )}
              {has('showActivity') && (
                <Toggle label={t('shareables.field.showActivity')} checked={config.show_activity} onChange={(value) => update({ show_activity: value })} />
              )}
            </div>
          )}

          {has('ai') && (
            <fieldset className="space-y-1">
              <legend className="text-xs font-medium text-fg-muted">{t('shareables.field.ai')}</legend>
              <p className="text-xs text-fg-subtle">{t('shareables.field.aiHint')}</p>
              <div className="-mx-2 grid sm:grid-cols-2">
                {AI_FIGURES.map((figure) => (
                  <Toggle
                    key={figure}
                    label={t(`shareables.ai.${figure}` as MessageKey)}
                    hint={figure === 'cost' ? t('shareables.ai.costWarning') : undefined}
                    checked={config.ai_figures.includes(figure)}
                    onChange={(value) => toggleFigure(figure, value)}
                  />
                ))}
              </div>
            </fieldset>
          )}
        </div>

        <div className="min-w-0 space-y-1.5">
          <p className="text-xs font-medium text-fg-muted">{t('shareables.preview')}</p>
          <Preview kind={kind} config={config} />
        </div>
      </div>

      <FormActions
        status={
          save.isError ? (
            <span role="status" className="text-xs text-danger">
              {save.error instanceof ApiError ? save.error.message : String(save.error)}
            </span>
          ) : undefined
        }
      >
        <Button onClick={onDone}>{t('shareables.cancel')}</Button>
        <Button variant="primary" disabled={save.isPending} onClick={() => save.mutate()}>
          {shareable ? t('shareables.save') : t('shareables.create')}
        </Button>
      </FormActions>
    </Card>
  )
}
