import { useMemo, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import clsx from 'clsx'

import { request } from '@/api/client'
import { useGoals, useSummary } from '@/api/queries'
import type { Goal, GoalInput, GoalScope, GoalState } from '@/api/types'
import { formatDurationCompact } from '@/lib/format'
import { useLanguage, useT, type MessageKey, type Translate } from '@/i18n'
import { Card } from '@/components/ui/Card'
import { Button, Field, Select, TextInput } from '@/components/ui/Form'
import { EmptyState, ErrorState, LoadingRows } from '@/components/ui/State'

/** Monday first; the values are Date.getDay() numbers. */
const WEEKDAYS = [1, 2, 3, 4, 5, 6, 0]

const EMPTY: GoalInput = {
  title: '',
  period: 'day',
  target_seconds: 3 * 3600,
  direction: 'at_least',
  scope_type: '',
  scope_value: '',
  weekdays: 0b0111110,
}

const STATE_CLASSES: Record<GoalState, string> = {
  reached: 'bg-up',
  missed: 'bg-down',
  open: 'border border-ink-600 bg-transparent',
  off: 'bg-ink-750',
}

function streakKey(period: Goal['period'], n: number): MessageKey {
  if (period === 'week') return n === 1 ? 'goals.streakWeek' : 'goals.streakWeeks'
  return n === 1 ? 'goals.streakDay' : 'goals.streakDays'
}

export function goalDescription(goal: GoalInput, t: Translate): string {
  const target = formatDurationCompact(goal.target_seconds)
  const key: MessageKey =
    goal.direction === 'at_most'
      ? goal.period === 'week'
        ? 'goals.describe.atMostWeek'
        : 'goals.describe.atMostDay'
      : goal.period === 'week'
        ? 'goals.describe.atLeastWeek'
        : 'goals.describe.atLeastDay'
  const base = t(key, { target })
  return goal.scope_type ? `${base} · ${goal.scope_value}` : base
}

export function GoalsPage() {
  const t = useT()
  const goalsQuery = useGoals()
  const [editing, setEditing] = useState<Goal | 'new' | null>(null)

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="text-3xl font-extrabold tracking-tight text-fg">{t('nav.goals')}</h1>
        <div className="ml-auto">
          {editing === null && (
            <Button variant="primary" onClick={() => setEditing('new')}>
              {t('goals.new')}
            </Button>
          )}
        </div>
      </div>
      <p className="max-w-2xl text-sm text-fg-muted">{t('goals.intro')}</p>

      {editing !== null && (
        <GoalForm
          key={editing === 'new' ? 'new' : editing.id}
          goal={editing === 'new' ? undefined : editing}
          onDone={() => setEditing(null)}
        />
      )}

      {goalsQuery.isPending ? (
        <LoadingRows rows={4} />
      ) : goalsQuery.isError ? (
        <ErrorState message={t('goals.loadError')} onRetry={() => goalsQuery.refetch()} />
      ) : goalsQuery.data.length === 0 ? (
        editing === null && (
          <Card>
            <EmptyState message={t('goals.empty')} />
          </Card>
        )
      ) : (
        <div className="grid gap-3 lg:grid-cols-2">
          {goalsQuery.data.map((goal) => (
            <GoalCard key={goal.id} goal={goal} onEdit={() => setEditing(goal)} />
          ))}
        </div>
      )}
    </div>
  )
}

function GoalCard({ goal, onEdit }: { goal: Goal; onEdit: () => void }) {
  const t = useT()
  const language = useLanguage()
  const client = useQueryClient()
  const [confirming, setConfirming] = useState(false)
  const remove = useMutation({
    mutationFn: () => request(`/goals/${goal.id}`, { method: 'DELETE' }),
    onSuccess: () => client.invalidateQueries({ queryKey: ['goals'] }),
  })

  const { progress } = goal
  const share = goal.target_seconds > 0 ? progress.current_seconds / goal.target_seconds : 0
  const atMost = goal.direction === 'at_most'
  const over = atMost && !progress.reached

  let status: string
  if (!progress.applies_now) status = t('goals.status.off')
  else if (atMost)
    status = over
      ? t('goals.status.over', { time: formatDurationCompact(progress.current_seconds - goal.target_seconds) })
      : t('goals.status.left', { time: formatDurationCompact(goal.target_seconds - progress.current_seconds) })
  else
    status = progress.reached
      ? t('goals.status.reached')
      : t('goals.status.toGo', { time: formatDurationCompact(goal.target_seconds - progress.current_seconds) })

  const periodLabel = (from: string) =>
    goal.period === 'week'
      ? t('goals.weekOf', { day: new Date(from).toLocaleDateString(language, { day: 'numeric', month: 'short' }) })
      : new Date(from).toLocaleDateString(language, { weekday: 'short', day: 'numeric', month: 'short' })

  return (
    <Card
      title={goal.title || goalDescription(goal, t)}
      meta={goal.title ? goalDescription(goal, t) : undefined}
      actions={
        <>
          <Button onClick={onEdit} className="px-2 py-1 text-xs">
            {t('goals.edit')}
          </Button>
          <Button
            variant="danger"
            className="px-2 py-1 text-xs"
            disabled={remove.isPending}
            onClick={() => (confirming ? remove.mutate() : setConfirming(true))}
            onBlur={() => setConfirming(false)}
          >
            {confirming ? t('goals.confirmDelete') : t('goals.delete')}
          </Button>
        </>
      }
    >
      <div className="flex items-baseline gap-2">
        <span className="tabular text-3xl font-extrabold text-fg">{formatDurationCompact(progress.current_seconds)}</span>
        <span className="tabular text-sm text-fg-subtle">/ {formatDurationCompact(goal.target_seconds)}</span>
        <span className={clsx('ml-auto text-sm font-semibold', over ? 'text-down' : progress.reached ? 'text-up' : 'text-fg-muted')}>
          {status}
        </span>
      </div>

      <div
        className="mt-3 h-2 overflow-hidden rounded-full bg-ink-750"
        role="progressbar"
        aria-valuemin={0}
        aria-valuemax={goal.target_seconds}
        aria-valuenow={Math.round(progress.current_seconds)}
        aria-label={status}
      >
        <div
          className={clsx('h-full rounded-full', over ? 'bg-down' : 'bg-accent')}
          style={{ width: `${Math.min(share, 1) * 100}%` }}
        />
      </div>

      <div className="mt-4 flex items-center justify-between gap-3 text-xs text-fg-subtle">
        <span>{t('goals.history', { n: progress.history.length })}</span>
        <span className="font-semibold text-fg-muted">
          🔥 {t(streakKey(goal.period, progress.streak), { n: progress.streak })}
        </span>
      </div>
      <ol className="mt-2 flex flex-wrap gap-1" aria-label={t('goals.historyLabel')}>
        {progress.history.map((period) => (
          <li
            key={period.from}
            className={clsx('h-4 w-4 rounded-[4px]', STATE_CLASSES[period.state])}
            title={`${periodLabel(period.from)} · ${formatDurationCompact(period.seconds)} · ${t(`goals.state.${period.state}` as MessageKey)}`}
          >
            <span className="sr-only">
              {periodLabel(period.from)}: {t(`goals.state.${period.state}` as MessageKey)}
            </span>
          </li>
        ))}
      </ol>
      <div className="mt-2 flex flex-wrap gap-x-3 gap-y-1 text-[11px] text-fg-subtle">
        {(['reached', 'missed', 'open', 'off'] as const).map((state) => (
          <span key={state} className="flex items-center gap-1">
            <i aria-hidden="true" className={clsx('inline-block h-2.5 w-2.5 rounded-[3px]', STATE_CLASSES[state])} />
            {t(`goals.state.${state}` as MessageKey)}
          </span>
        ))}
      </div>
      {remove.isError && <p className="mt-2 text-xs text-danger">{(remove.error as Error).message}</p>}
    </Card>
  )
}

function GoalForm({ goal, onDone }: { goal?: Goal; onDone: () => void }) {
  const t = useT()
  const language = useLanguage()
  const client = useQueryClient()
  const [draft, setDraft] = useState<GoalInput>(
    goal
      ? {
          title: goal.title,
          period: goal.period,
          target_seconds: goal.target_seconds,
          direction: goal.direction,
          scope_type: goal.scope_type,
          scope_value: goal.scope_value,
          weekdays: goal.weekdays,
        }
      : EMPTY,
  )
  const save = useMutation({
    mutationFn: (body: GoalInput) =>
      request(goal ? `/goals/${goal.id}` : '/goals', { method: goal ? 'PUT' : 'POST', body }),
    onSuccess: async () => {
      await client.invalidateQueries({ queryKey: ['goals'] })
      onDone()
    },
  })

  // Suggestions for the scope come from what was tracked in the past 30 days.
  const summary = useSummary({ interval: 'last_30_days' })
  const suggestions = useMemo(() => {
    const filters = summary.data?.available_filters
    if (!filters) return []
    switch (draft.scope_type) {
      case 'project':
        return filters.projects
      case 'language':
        return filters.languages
      case 'label':
        return filters.labels
      case 'category':
        return filters.categories
      default:
        return []
    }
  }, [summary.data, draft.scope_type])

  const hours = Math.floor(draft.target_seconds / 3600)
  const minutes = Math.round((draft.target_seconds % 3600) / 60)
  const setTarget = (h: number, m: number) =>
    setDraft({ ...draft, target_seconds: Math.max(0, h) * 3600 + Math.max(0, Math.min(59, m)) * 60 })
  const weekdayName = (day: number) =>
    // 4 January 1970 was a Sunday.
    new Date(Date.UTC(1970, 0, 4 + day)).toLocaleDateString(language, { weekday: 'short', timeZone: 'UTC' })

  const valid =
    draft.target_seconds > 0 && (draft.period === 'week' || draft.weekdays > 0) && (!draft.scope_type || draft.scope_value.trim())

  return (
    <Card title={goal ? t('goals.editTitle') : t('goals.new')}>
      <form
        className="grid gap-4 md:grid-cols-2"
        onSubmit={(event) => {
          event.preventDefault()
          if (valid) save.mutate(draft)
        }}
      >
        <Field label={t('goals.field.title')} hint={t('goals.field.titleHint')} className="md:col-span-2">
          {(id) => (
            <TextInput
              id={id}
              value={draft.title}
              maxLength={128}
              placeholder={goalDescription(draft, t)}
              onChange={(e) => setDraft({ ...draft, title: e.target.value })}
            />
          )}
        </Field>
        <Field label={t('goals.field.direction')}>
          {(id) => (
            <Select
              id={id}
              value={draft.direction}
              onChange={(e) => setDraft({ ...draft, direction: e.target.value as GoalInput['direction'] })}
            >
              <option value="at_least">{t('goals.direction.atLeast')}</option>
              <option value="at_most">{t('goals.direction.atMost')}</option>
            </Select>
          )}
        </Field>
        <Field label={t('goals.field.period')}>
          {(id) => (
            <Select
              id={id}
              value={draft.period}
              onChange={(e) => setDraft({ ...draft, period: e.target.value as GoalInput['period'] })}
            >
              <option value="day">{t('goals.period.day')}</option>
              <option value="week">{t('goals.period.week')}</option>
            </Select>
          )}
        </Field>
        <Field label={t('goals.field.target')}>
          {(id) => (
            <div className="flex items-center gap-2">
              <div className="w-20">
                <TextInput
                  id={id}
                  type="number"
                  min={0}
                  max={draft.period === 'week' ? 168 : 24}
                  value={hours}
                  onChange={(e) => setTarget(Number(e.target.value), minutes)}
                  aria-label={t('goals.field.hours')}
                />
              </div>
              <span className="text-sm text-fg-subtle">h</span>
              <div className="w-20">
                <TextInput
                  type="number"
                  min={0}
                  max={59}
                  step={5}
                  value={minutes}
                  onChange={(e) => setTarget(hours, Number(e.target.value))}
                  aria-label={t('goals.field.minutes')}
                />
              </div>
              <span className="text-sm text-fg-subtle">min</span>
            </div>
          )}
        </Field>
        <Field label={t('goals.field.scope')} hint={t('goals.field.scopeHint')}>
          {(id) => (
            <div className="flex gap-2">
              <Select
                id={id}
                value={draft.scope_type}
                onChange={(e) =>
                  setDraft({ ...draft, scope_type: e.target.value as GoalScope, scope_value: e.target.value ? draft.scope_value : '' })
                }
                className="w-40 shrink-0"
              >
                <option value="">{t('goals.scope.all')}</option>
                <option value="project">{t('goals.scope.project')}</option>
                <option value="language">{t('goals.scope.language')}</option>
                <option value="label">{t('goals.scope.label')}</option>
                <option value="category">{t('goals.scope.category')}</option>
              </Select>
              {draft.scope_type && (
                <>
                  <TextInput
                    list="goal-scope-suggestions"
                    value={draft.scope_value}
                    onChange={(e) => setDraft({ ...draft, scope_value: e.target.value })}
                    aria-label={t('goals.field.scopeValue')}
                    required
                  />
                  <datalist id="goal-scope-suggestions">
                    {suggestions.map((value) => (
                      <option key={value} value={value} />
                    ))}
                  </datalist>
                </>
              )}
            </div>
          )}
        </Field>
        {draft.period === 'day' && (
          <fieldset className="md:col-span-2">
            <legend className="mb-1.5 text-xs font-medium text-fg-muted">{t('goals.field.weekdays')}</legend>
            <div className="flex flex-wrap gap-1.5">
              {WEEKDAYS.map((day) => {
                const on = (draft.weekdays & (1 << day)) !== 0
                return (
                  <button
                    key={day}
                    type="button"
                    aria-pressed={on}
                    onClick={() => setDraft({ ...draft, weekdays: draft.weekdays ^ (1 << day) })}
                    className={clsx(
                      'min-w-12 rounded-control border px-2.5 py-1.5 text-sm transition',
                      on ? 'border-accent/50 bg-accent-soft font-semibold text-fg' : 'border-ink-700 text-fg-subtle hover:text-fg',
                    )}
                  >
                    {weekdayName(day)}
                  </button>
                )
              })}
            </div>
          </fieldset>
        )}
        <div className="flex items-center gap-2 md:col-span-2">
          <Button type="submit" variant="primary" disabled={!valid || save.isPending}>
            {goal ? t('goals.save') : t('goals.create')}
          </Button>
          <Button type="button" onClick={onDone}>
            {t('goals.cancel')}
          </Button>
          {save.isError && <span className="text-xs text-danger">{(save.error as Error).message}</span>}
        </div>
      </form>
    </Card>
  )
}
