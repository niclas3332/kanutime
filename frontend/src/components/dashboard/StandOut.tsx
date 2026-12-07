import type { AIOverviewResponse, InsightsResponse, Summary, TimelineItem } from '@/api/types'
import { byKey } from '@/lib/change'
import { formatCount, formatDurationCompact } from '@/lib/format'
import { useLanguage, useT, type Translate } from '@/i18n'
import { EmptyState } from '@/components/ui/State'

import { withBold } from './shared'

type Fact = { icon: string; title: string; detail: string }

type StandOutProps = {
  summary: Summary
  previous: Summary | undefined
  insights: InsightsResponse | undefined
  timeline: TimelineItem[]
  ai: AIOverviewResponse | undefined
}

/** "What stood out": a handful of generated sentences about the selected range. */
export function StandOut(props: StandOutProps) {
  const t = useT()
  const language = useLanguage()
  const facts = buildFacts(props, t, language)

  if (facts.length === 0) return <EmptyState message={t('standout.nothing')} />
  return (
    <ul className="space-y-3">
      {facts.map((fact) => (
        <li key={fact.title} className="flex gap-3">
          <span aria-hidden="true" className="grid h-8 w-8 shrink-0 place-items-center rounded-control bg-ink-750 text-base">
            {fact.icon}
          </span>
          <div className="min-w-0 text-sm">
            <div className="text-fg-muted">{withBold(fact.title)}</div>
            <div className="text-xs text-fg-subtle">{fact.detail}</div>
          </div>
        </li>
      ))}
    </ul>
  )
}

function buildFacts(
  { summary, previous, insights, timeline, ai }: StandOutProps,
  t: Translate,
  language: string,
): Fact[] {
  const facts: Fact[] = []
  const weekday = (date: string) =>
    new Date(date).toLocaleDateString(language, { weekday: 'long', day: 'numeric', month: 'short' })

  // Busiest day, and what it was spent on when the per-day split is known.
  const busiest = insights?.most_active_day
  if (busiest && busiest.seconds > 0 && (insights?.active_days ?? 0) > 1) {
    const day = timeline.find((entry) => entry.date.slice(0, 10) === busiest.date.slice(0, 10))
    const top = day ? [...day.projects].sort((a, b) => b.seconds - a.seconds)[0] : undefined
    facts.push({
      icon: '📈',
      title: t('standout.busiest', { day: weekday(busiest.date) }),
      detail: top
        ? t('standout.busiestDetailProject', {
            time: formatDurationCompact(busiest.seconds),
            project: top.name,
            projectTime: formatDurationCompact(top.seconds),
          })
        : formatDurationCompact(busiest.seconds),
    })
  }

  // Project of the period.
  const projects = [...summary.projects].sort((a, b) => b.seconds - a.seconds)
  const before = previous ? byKey(previous.projects) : undefined
  const top = projects[0]
  if (top && top.seconds > 0) {
    const was = before?.get(top.key) ?? 0
    facts.push({
      icon: '🎯',
      title: t('standout.topProject', { project: top.key }),
      detail: !before
        ? formatDurationCompact(top.seconds)
        : was === 0
          ? t('standout.topProjectNew', { time: formatDurationCompact(top.seconds) })
          : t('standout.topProjectWas', { time: formatDurationCompact(top.seconds), was: formatDurationCompact(was) }),
    })
  }

  // Active days and streak.
  if (insights && insights.day_count > 1) {
    facts.push({
      icon: '🔥',
      title: t('standout.activeDays', { active: insights.active_days, days: insights.day_count }),
      detail: t('standout.streak', { current: insights.streak.current, longest: insights.streak.longest }),
    })
  }

  // AI share of the changed lines.
  if (ai) {
    const aiLines = ai.totals.lines.ai_added
    const humanLines = ai.totals.lines.human_added
    if (aiLines + humanLines > 0 && aiLines > 0) {
      const share = Math.round((aiLines / (aiLines + humanLines)) * 100)
      const agents = ai.by_agent.map((agent) => agent.agent).slice(0, 3).join(', ')
      facts.push({
        icon: '🤖',
        title: t('standout.aiShare', { share }),
        detail: t('standout.aiShareDetail', {
          lines: formatCount(aiLines),
          agents: agents || '—',
          sessions: formatCount(ai.totals.session_count),
        }),
      })
    }
  }

  // Biggest rise and fall among the other projects.
  if (before) {
    const changes = new Map<string, number>()
    for (const item of summary.projects) changes.set(item.key, item.seconds - (before.get(item.key) ?? 0))
    for (const [key, seconds] of before) if (!changes.has(key)) changes.set(key, -seconds)
    changes.delete(top?.key ?? '')

    const sorted = [...changes.entries()].sort((a, b) => b[1] - a[1])
    const rise = sorted[0]
    const fall = sorted[sorted.length - 1]
    const minute = 60
    if (rise && rise[1] >= 15 * minute) {
      facts.push({
        icon: '⬆️',
        title: t('standout.rise', { project: rise[0] }),
        detail: t('standout.changeDetail', { sign: '+', time: formatDurationCompact(rise[1]) }),
      })
    }
    if (fall && fall !== rise && fall[1] <= -15 * minute) {
      facts.push({
        icon: '⬇️',
        title: t('standout.fall', { project: fall[0] }),
        detail: t('standout.changeDetail', { sign: '−', time: formatDurationCompact(-fall[1]) }),
      })
    }
  }

  return facts
}
