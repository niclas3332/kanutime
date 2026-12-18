import { Link, useSearchParams } from 'react-router'

import { appUrl } from '@/api/client'
import { useT } from '@/i18n'
import { formatDurationCompact } from '@/lib/format'
import { currentInterval, projectPageUrl, rangeQuery } from '@/lib/interval'

type ProjectHeaderProps = {
  project: string
  userId: string
  seconds: number
  /**
   * Where the header links to: the project page (from the dashboard's project
   * filter) or back to the dashboard filtered by the project (from the project page).
   */
  link: 'page' | 'dashboard'
}

/**
 * Heading for one project, carrying the readme badge for it - the same pairing the
 * legacy page had, and the only place the badge url is offered outside the settings
 * screen.
 */
export function ProjectHeader({ project, userId, seconds, link }: ProjectHeaderProps) {
  const t = useT()
  const [search] = useSearchParams()
  const interval = currentInterval(search)

  // "-" is how wakapi spells "heartbeats that carried no project".
  const title = project === '-' ? t('projects.unknown') : project
  const badgeUrl = interval
    ? appUrl(
        `/api/badge/${encodeURIComponent(userId)}/interval:${encodeURIComponent(interval)}/project:${encodeURIComponent(project)}`,
      )
    : null
  const target =
    link === 'page'
      ? projectPageUrl(project, search)
      : `/summary?${new URLSearchParams({ ...rangeQuery(search), project }).toString()}`

  return (
    <div className="flex flex-wrap items-baseline gap-x-4 gap-y-2">
      <h2 className="min-w-0 truncate text-xl font-semibold text-fg">{title}</h2>
      <span className="tabular text-sm text-fg-muted">{formatDurationCompact(seconds)}</span>
      <Link to={target} className="text-sm text-accent transition-colors hover:text-fg">
        {link === 'page' ? t('projects.openPage') : t('projects.openDashboard')} →
      </Link>
      {badgeUrl && (
        <a
          href={badgeUrl}
          target="_blank"
          rel="noreferrer noopener"
          className="ml-auto"
          title={t('projects.badgeTitle')}
        >
          <img src={badgeUrl} alt={t('projects.badgeAlt', { project: title })} className="h-5" />
        </a>
      )}
    </div>
  )
}
