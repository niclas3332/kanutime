import type { SettingsResponse } from '@/api/types'
import { appUrl } from '@/api/client'
import { serverConfig } from '@/lib/bootstrap'
import { useLanguage, useT } from '@/i18n'
import { Card } from '@/components/ui/Card'

/**
 * Checkout stays server-rendered.
 *
 * These are real form posts to the existing Stripe handlers rather than fetch calls:
 * the server answers with a redirect to Stripe, and a browser can only follow that
 * from a navigation. Routing money through a JSON layer would buy nothing and add a
 * place for it to go wrong.
 */
export function SubscriptionTab({ settings }: { settings: SettingsResponse }) {
  const t = useT()
  const language = useLanguage()
  const user = settings.user
  const retention = serverConfig.dataRetentionMonths

  return (
    <>
      <Card title={t('settings.subscription.title')}>
        <p className="text-sm text-fg-muted">{t('settings.subscription.text', { price: settings.subscription_price })}</p>

        {retention > 0 && (
          <p className="mt-3 rounded-control border border-ink-700 bg-ink-900 px-3 py-2 text-sm text-fg-muted">
            {t('settings.subscription.retention', { months: retention })}
          </p>
        )}

        <div className="mt-4">
          {user.has_active_subscription ? (
            <div className="space-y-3">
              <p className="text-sm text-fg">
                {user.subscribed_until
                  ? t('settings.subscription.activeUntil', {
                      date: new Date(user.subscribed_until).toLocaleDateString(language, {
                        day: 'numeric',
                        month: 'long',
                        year: 'numeric',
                      }),
                    })
                  : t('settings.subscription.active')}
              </p>
              <form method="post" action={appUrl('/subscription/portal')}>
                <button
                  type="submit"
                  className="rounded-control bg-accent px-3 py-1.5 text-sm font-medium text-on-accent transition hover:brightness-110"
                >
                  {t('settings.subscription.manage')}
                </button>
              </form>
            </div>
          ) : user.email ? (
            <form method="post" action={appUrl('/subscription/checkout')}>
              <button
                type="submit"
                className="rounded-control bg-accent px-3 py-1.5 text-sm font-medium text-on-accent transition hover:brightness-110"
              >
                {t('settings.subscription.subscribe', { price: settings.subscription_price })}
              </button>
            </form>
          ) : (
            <p className="text-sm text-fg-muted">{t('settings.subscription.needsEmail')}</p>
          )}
        </div>

        <p className="mt-4 text-xs text-fg-subtle">
          {t('settings.subscription.stripeBefore')}{' '}
          <a
            href="https://stripe.com/privacy"
            target="_blank"
            rel="noreferrer noopener"
            className="text-accent hover:text-fg"
          >
            {t('settings.subscription.privacyPolicy')}
          </a>
          {t('settings.subscription.stripeAfter')}
          {settings.support_contact && (
            <>
              {' '}
              {t('settings.subscription.problems')}{' '}
              <a href={`mailto:${settings.support_contact}`} className="text-accent hover:text-fg">
                {settings.support_contact}
              </a>
            </>
          )}
        </p>
      </Card>
    </>
  )
}
