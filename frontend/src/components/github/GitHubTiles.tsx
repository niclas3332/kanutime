import type { GitHubStats } from '@/api/types'
import { formatDurationCompact } from '@/lib/format'
import { useT } from '@/i18n'
import { StatTile } from '@/components/ui/StatTile'

/** The GitHub figures of a range as stat tiles, on the GitHub page and the dashboard. */
export function GitHubTiles({ stats }: { stats: GitHubStats }) {
  const t = useT()
  const { totals } = stats
  const linesKnown = totals.commits_with_lines > 0

  return (
    <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-5">
      <StatTile
        label={t('github.kpi.commits')}
        value={totals.commits.toLocaleString()}
        emphasis
        note={t(stats.repo_count === 1 ? 'github.repoOne' : 'github.repoMany', { n: stats.repo_count })}
      />
      <StatTile
        label={t('github.kpi.lines')}
        value={
          linesKnown ? (
            <>
              <span className="text-up">+{totals.additions.toLocaleString()}</span>{' '}
              <span className="text-down">−{totals.deletions.toLocaleString()}</span>
            </>
          ) : (
            '—'
          )
        }
        note={
          totals.commits === 0
            ? undefined
            : !linesKnown
              ? t('github.kpi.linesNone')
              : totals.commits_with_lines < totals.commits
                ? t('github.kpi.linesPartial', { n: totals.commits_with_lines, total: totals.commits })
                : undefined
        }
      />
      <StatTile
        label={t('github.kpi.timePerCommit')}
        value={totals.seconds_per_commit !== null ? formatDurationCompact(totals.seconds_per_commit) : '—'}
        note={t('github.kpi.timePerCommitNote')}
      />
      <StatTile
        label={t('github.kpi.pulls')}
        value={`${totals.pull_requests_opened} / ${totals.pull_requests_merged}`}
        note={
          totals.median_merge_seconds !== null
            ? t('github.kpi.mergeTime', { time: formatDurationCompact(totals.median_merge_seconds) })
            : totals.pull_requests_open > 0
              ? t('github.kpi.openNow', { n: totals.pull_requests_open })
              : undefined
        }
      />
      <StatTile
        label={t('github.kpi.uncommitted')}
        value={formatDurationCompact(totals.uncommitted_seconds)}
        note={t('github.kpi.uncommittedNote', { total: formatDurationCompact(totals.linked_seconds) })}
      />
    </div>
  )
}
