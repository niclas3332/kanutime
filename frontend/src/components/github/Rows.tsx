import clsx from 'clsx'

import type { GitHubCommit, GitHubProjectTime, GitHubPullRequest } from '@/api/types'
import { formatDurationCompact } from '@/lib/format'
import { useLanguage, useT, type MessageKey } from '@/i18n'

const GITHUB = 'https://github.com'

function useDates() {
  const language = useLanguage()
  return {
    day: (value: string) => new Date(value).toLocaleDateString(language, { day: 'numeric', month: 'short' }),
    dayTime: (value: string) =>
      new Date(value).toLocaleString(language, { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' }),
  }
}

/** A thin bar showing value against the largest value of the list. */
function ShareBar({ value, max, color = 'var(--color-accent)' }: { value: number; max: number; color?: string }) {
  return (
    <div className="mt-1 h-1 overflow-hidden rounded-full bg-ink-750" aria-hidden="true">
      <div className="h-full rounded-full" style={{ width: `${max > 0 ? Math.min(value / max, 1) * 100 : 0}%`, backgroundColor: color }} />
    </div>
  )
}

/** Commits with the coding time each one took. */
export function CommitRows({ commits, showRepo = true }: { commits: GitHubCommit[]; showRepo?: boolean }) {
  const t = useT()
  const dates = useDates()
  const max = Math.max(...commits.map((c) => c.seconds), 0)

  return (
    <ul className="divide-y divide-ink-700">
      {commits.map((commit) => (
        <li key={`${commit.repo}/${commit.sha}`} className="flex items-start gap-3 py-2.5 first:pt-0 last:pb-0">
          <div className="min-w-0 flex-1">
            <a
              href={`${GITHUB}/${commit.repo}/commit/${commit.sha}`}
              target="_blank"
              rel="noreferrer noopener"
              className="block truncate text-sm text-fg hover:text-accent"
              title={commit.message}
            >
              {commit.message || commit.sha.slice(0, 7)}
            </a>
            <div className="tabular mt-0.5 flex flex-wrap gap-x-2 text-xs text-fg-subtle">
              <span>{dates.dayTime(commit.committed_at)}</span>
              {showRepo && <span className="truncate">{commit.repo}</span>}
              <span className="font-mono">{commit.sha.slice(0, 7)}</span>
              {commit.additions !== null && commit.deletions !== null && (
                <span>
                  <span className="text-up">+{commit.additions.toLocaleString()}</span>{' '}
                  <span className="text-down">−{commit.deletions.toLocaleString()}</span>
                </span>
              )}
            </div>
          </div>
          <div className="w-20 shrink-0 text-right">
            <span
              className="tabular text-sm font-semibold text-fg"
              title={commit.capped ? t('github.commits.capped') : undefined}
            >
              {commit.capped && commit.seconds === 0 ? (
                '—'
              ) : (
                <>
                  {commit.capped && '≥ '}
                  {formatDurationCompact(commit.seconds)}
                </>
              )}
            </span>
            <ShareBar value={commit.seconds} max={max} />
          </div>
        </li>
      ))}
    </ul>
  )
}

const PULL_STATE_CLASSES: Record<string, string> = {
  open: 'border-up/40 text-up',
  draft: 'border-ink-600 text-fg-muted',
  merged: 'border-violet/40 text-violet',
  closed: 'border-down/40 text-down',
}

export function PullRequestRows({ pulls }: { pulls: GitHubPullRequest[] }) {
  const t = useT()
  const dates = useDates()

  return (
    <ul className="divide-y divide-ink-700">
      {pulls.map((pull) => {
        const state = pull.state === 'open' && pull.draft ? 'draft' : pull.state
        return (
          <li key={`${pull.repo}#${pull.number}`} className="flex items-start gap-3 py-2.5 first:pt-0 last:pb-0">
            <div className="min-w-0 flex-1">
              <a
                href={`${GITHUB}/${pull.repo}/pull/${pull.number}`}
                target="_blank"
                rel="noreferrer noopener"
                className="block truncate text-sm text-fg hover:text-accent"
                title={pull.title}
              >
                {pull.title}
              </a>
              <div className="tabular mt-0.5 flex flex-wrap gap-x-2 text-xs text-fg-subtle">
                <span className="truncate">
                  {pull.repo}#{pull.number}
                </span>
                <span>{t('github.pulls.openedOn', { date: dates.day(pull.opened_at) })}</span>
                {pull.merge_seconds !== null && (
                  <span>{t('github.pulls.mergedAfter', { time: formatDurationCompact(pull.merge_seconds) })}</span>
                )}
                {state === 'closed' && pull.closed_at && (
                  <span>{t('github.pulls.closedOn', { date: dates.day(pull.closed_at) })}</span>
                )}
              </div>
            </div>
            <span
              className={clsx(
                'shrink-0 rounded-full border px-2 py-0.5 text-[11px] font-semibold',
                PULL_STATE_CLASSES[state],
              )}
            >
              {t(`github.pulls.state.${state}` as MessageKey)}
            </span>
          </li>
        )
      })}
    </ul>
  )
}

/** Projects with a time, e.g. coded after the last commit. */
export function ProjectTimeRows({ items, showLastCommit = false }: { items: GitHubProjectTime[]; showLastCommit?: boolean }) {
  const t = useT()
  const dates = useDates()
  const max = Math.max(...items.map((item) => item.seconds), 0)

  return (
    <ul className="space-y-3">
      {items.map((item) => (
        <li key={item.project}>
          <div className="flex items-baseline gap-3">
            <span className="min-w-0 flex-1 truncate text-sm text-fg" title={item.project}>
              {item.project}
            </span>
            {showLastCommit && (
              <span className="hidden shrink-0 text-xs text-fg-subtle sm:inline">
                {item.last_commit_at
                  ? t('github.uncommitted.lastCommit', { date: dates.dayTime(item.last_commit_at) })
                  : t('github.uncommitted.noCommit')}
              </span>
            )}
            <span className="tabular shrink-0 text-sm font-semibold text-fg">{formatDurationCompact(item.seconds)}</span>
          </div>
          <ShareBar value={item.seconds} max={max} color="var(--color-fg-subtle)" />
          {showLastCommit && (
            <div className="mt-1 text-xs text-fg-subtle sm:hidden">
              {item.last_commit_at
                ? t('github.uncommitted.lastCommit', { date: dates.dayTime(item.last_commit_at) })
                : t('github.uncommitted.noCommit')}
            </div>
          )}
        </li>
      ))}
    </ul>
  )
}
