import { useMemo, useState } from 'react'
import clsx from 'clsx'

import { settingsApi, useSettingsAction } from '@/api/settings'
import type { SettingsResponse } from '@/api/types'
import { serverConfig } from '@/lib/bootstrap'
import { Card } from '@/components/ui/Card'
import { ActionStatus, Button, Field, FormActions, Select, TextInput, Toggle } from '@/components/ui/Form'
import { LANGUAGES, setLanguage, storedLanguage, useLanguage, useT, type Language } from '@/i18n'
import { PasskeysCard } from './PasskeysCard'

/** 0 is Sunday, as the server stores start_of_week. */
function weekdayName(weekday: number, language: Language): string {
  // 2026-11-01 was a Sunday.
  return new Date(2026, 10, 1 + weekday).toLocaleDateString(language, { weekday: 'long' })
}

/**
 * Every IANA zone the browser knows, which is a better source than a checked-in list:
 * the list ships with the runtime and cannot go stale. Older engines without
 * supportedValuesOf fall back to whatever the account already has.
 */
function timezones(current: string): string[] {
  const supported =
    typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : []
  const all = supported.length > 0 ? supported : [current || 'UTC']
  return all.includes(current) || !current ? all : [current, ...all]
}

export function AccountTab({ settings }: { settings: SettingsResponse }) {
  const t = useT()
  const language = useLanguage()
  const user = settings.user
  const isLocal = user.auth_type === 'local'

  return (
    <>
      <ProfileCard settings={settings} />
      <LanguageCard />
      {isLocal && <PasswordCard />}
      <PasskeysCard settings={settings} />
      {serverConfig.features.invitesEnabled && <InviteCard />}
      <Card title={t('settings.account.title')}>
        <dl className="grid gap-3 text-sm sm:grid-cols-3">
          <div>
            <dt className="eyebrow">{t('settings.account.username')}</dt>
            <dd className="text-fg">{user.id}</dd>
          </div>
          <div>
            <dt className="eyebrow">{t('settings.account.signedUp')}</dt>
            <dd className="tabular text-fg">
              {new Date(user.created_at).toLocaleDateString(language, { day: 'numeric', month: 'long', year: 'numeric' })}
            </dd>
          </div>
          <div>
            <dt className="eyebrow">{t('settings.account.signInMethod')}</dt>
            <dd className="text-fg">{isLocal ? t('settings.account.password') : user.auth_type}</dd>
          </div>
        </dl>
      </Card>
    </>
  )
}

function ProfileCard({ settings }: { settings: SettingsResponse }) {
  const t = useT()
  const language = useLanguage()
  const user = settings.user
  const [email, setEmail] = useState(user.email)
  const [location, setLocation] = useState(user.location)
  const [startOfWeek, setStartOfWeek] = useState(user.start_of_week)
  const [reportsWeekly, setReportsWeekly] = useState(user.reports_weekly)

  const zones = useMemo(() => timezones(user.location), [user.location])
  const action = useSettingsAction(settingsApi.updateProfile)

  return (
    <Card title={t('settings.profile.title')}>
      <div className="grid gap-4 sm:grid-cols-2">
        <Field
          label={t('settings.profile.email')}
          hint={user.has_active_subscription ? t('settings.profile.emailRequired') : t('settings.profile.emailHint')}
        >
          {(id) => (
            <TextInput
              id={id}
              type="email"
              value={email}
              onChange={(event) => setEmail(event.target.value)}
              placeholder={t('settings.profile.emailPlaceholder')}
            />
          )}
        </Field>

        <Field label={t('settings.profile.timezone')} hint={t('settings.profile.timezoneHint')}>
          {(id) => (
            <Select id={id} value={location} onChange={(event) => setLocation(event.target.value)}>
              {zones.map((zone) => (
                <option key={zone} value={zone}>
                  {zone}
                </option>
              ))}
            </Select>
          )}
        </Field>

        <Field label={t('settings.profile.weekStart')}>
          {(id) => (
            <Select id={id} value={startOfWeek} onChange={(event) => setStartOfWeek(Number(event.target.value))}>
              {[0, 1, 2, 3, 4, 5, 6].map((index) => (
                <option key={index} value={index}>
                  {weekdayName(index, language)}
                </option>
              ))}
            </Select>
          )}
        </Field>
      </div>

      <div className="mt-2">
        <Toggle
          label={t('settings.profile.weeklyReport')}
          hint={email ? t('settings.profile.weeklyReportHint') : t('settings.profile.weeklyReportNeedsEmail')}
          checked={reportsWeekly}
          disabled={!email}
          onChange={setReportsWeekly}
        />
      </div>

      <FormActions status={<ActionStatus state={action.state} message={action.message} />}>
        <Button
          variant="primary"
          disabled={action.state === 'pending'}
          onClick={() =>
            action.run({
              email,
              location,
              start_of_week: startOfWeek,
              reports_weekly: reportsWeekly,
              public_leaderboard: settings.user.public_leaderboard,
            })
          }
        >
          {t('settings.profile.save')}
        </Button>
      </FormActions>
    </Card>
  )
}

/**
 * The interface language. Applies at once and is stored in this browser only, so there
 * is no save button.
 */
function LanguageCard() {
  const t = useT()
  const current = useLanguage()
  const [choice, setChoice] = useState<Language | ''>(storedLanguage() ?? '')

  const options: { value: Language | ''; label: string; hint?: string }[] = [
    ...LANGUAGES.map((language) => ({ value: language.value, label: language.label })),
    {
      value: '',
      label: t('settings.languageAuto'),
      hint: choice === '' ? LANGUAGES.find((language) => language.value === current)?.label : undefined,
    },
  ]

  return (
    <Card title={t('settings.language')} meta={t('settings.languageMeta')}>
      <div role="radiogroup" aria-label={t('settings.language')} className="flex flex-wrap gap-2">
        {options.map((option) => {
          const selected = choice === option.value
          return (
            <button
              key={option.value || 'auto'}
              type="button"
              role="radio"
              aria-checked={selected}
              onClick={() => {
                setChoice(option.value)
                setLanguage(option.value || null)
              }}
              className={clsx(
                'rounded-control border px-3 py-2 text-left text-sm transition-colors',
                selected
                  ? 'border-accent/50 bg-accent-soft font-semibold text-fg'
                  : 'border-ink-700 bg-ink-800 text-fg-muted hover:border-ink-600 hover:text-fg',
              )}
            >
              {option.label}
              {option.hint && <span className="ml-1.5 font-normal text-fg-subtle">({option.hint})</span>}
            </button>
          )
        })}
      </div>
      <p className="mt-3 text-xs text-fg-subtle">{t('settings.languageHint')}</p>
    </Card>
  )
}

function PasswordCard() {
  const t = useT()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [repeat, setRepeat] = useState('')

  const action = useSettingsAction(settingsApi.changePassword, {
    invalidate: [],
    onSuccess: () => {
      setCurrent('')
      setNext('')
      setRepeat('')
    },
  })

  const mismatch = repeat.length > 0 && next !== repeat

  return (
    <Card title={t('settings.password.title')}>
      <div className="grid gap-4 sm:grid-cols-3">
        <Field label={t('settings.password.current')}>
          {(id) => (
            <TextInput
              id={id}
              type="password"
              autoComplete="current-password"
              value={current}
              onChange={(event) => setCurrent(event.target.value)}
            />
          )}
        </Field>
        <Field label={t('settings.password.new')} hint={t('settings.password.newHint')}>
          {(id) => (
            <TextInput
              id={id}
              type="password"
              autoComplete="new-password"
              value={next}
              onChange={(event) => setNext(event.target.value)}
            />
          )}
        </Field>
        <Field label={t('settings.password.repeat')} hint={mismatch ? t('settings.password.mismatch') : undefined}>
          {(id) => (
            <TextInput
              id={id}
              type="password"
              autoComplete="new-password"
              value={repeat}
              onChange={(event) => setRepeat(event.target.value)}
            />
          )}
        </Field>
      </div>

      <FormActions status={<ActionStatus state={action.state} message={action.message} />}>
        <Button
          variant="primary"
          disabled={action.state === 'pending' || !current || !next || mismatch}
          onClick={() => action.run({ password_old: current, password_new: next, password_repeat: repeat })}
        >
          {t('settings.password.change')}
        </Button>
      </FormActions>
    </Card>
  )
}

function InviteCard() {
  const t = useT()
  const [link, setLink] = useState('')
  const [copied, setCopied] = useState(false)

  const action = useSettingsAction(
    async () => {
      const result = await settingsApi.createInvite()
      return { ...result, message: t('settings.invite.created') }
    },
    { invalidate: [], onSuccess: (result) => setLink((result as { link: string }).link) },
  )

  return (
    <Card title={t('settings.invite.title')}>
      <p className="text-sm text-fg-muted">{t('settings.invite.text')}</p>

      {link && (
        <div className="mt-3 flex flex-wrap items-center gap-2">
          <code className="min-w-0 flex-1 truncate rounded-control border border-ink-700 bg-ink-900 px-3 py-2 text-xs text-fg">
            {link}
          </code>
          <Button
            onClick={() => {
              navigator.clipboard.writeText(link).then(
                () => setCopied(true),
                () => setCopied(false),
              )
            }}
          >
            {copied ? t('settings.copied') : t('settings.copy')}
          </Button>
        </div>
      )}

      <FormActions status={<ActionStatus state={action.state} message={action.message} />}>
        <Button disabled={action.state === 'pending'} onClick={() => action.run(undefined as never)}>
          {t('settings.invite.create')}
        </Button>
      </FormActions>
    </Card>
  )
}
