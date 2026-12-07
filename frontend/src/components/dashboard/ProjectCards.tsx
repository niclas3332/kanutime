import type { ReactNode } from 'react'

import type { AIProjectStat, SummaryItem } from '@/api/types'
import { formatCost, formatCount, formatDurationCompact, formatTokens } from '@/lib/format'
import { useT } from '@/i18n'
import { Delta } from '@/components/ui/Delta'
import { Ring } from '@/components/charts/Ring'

import { colorOf } from './shared'

const CARDS = 6

type ProjectCardsProps = {
  projects: SummaryItem[]
  previous: Map<string, number> | undefined
  ai: Map<string, AIProjectStat> | undefined
  previousAi: Map<string, AIProjectStat> | undefined
  languages: Map<string, string>
  colors: Map<string, string>
  onSelect: (project: string) => void
}

/** The top projects of the range as cards, each glowing in its project colour. */
export function ProjectCards({ projects, previous, ai, previousAi, languages, colors, onSelect }: ProjectCardsProps) {
  const t = useT()
  const ranked = [...projects].sort((a, b) => b.seconds - a.seconds)
  const total = ranked.reduce((sum, item) => sum + item.seconds, 0) || 1

  return (
    <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
      {ranked.slice(0, CARDS).map((project) => {
        const color = colorOf(colors, project.key)
        const stat = ai?.get(project.key)
        const before = previousAi?.get(project.key)
        const changed = stat ? stat.lines.ai_added + stat.lines.human_added : 0
        const share = stat && changed > 0 ? stat.lines.ai_added / changed : null
        const language = languages.get(project.key)

        return (
          <button
            key={project.key}
            type="button"
            onClick={() => onSelect(project.key)}
            className="group flex min-w-0 flex-col justify-start rounded-panel border border-ink-700 bg-ink-850 p-4 text-left transition hover:border-ink-600 focus-visible:border-ink-600"
            style={{ boxShadow: `0 18px 40px -28px ${color}, inset 0 1px 0 0 ${color}33` }}
            aria-label={t('projects.cardLabel', { project: project.key, time: formatDurationCompact(project.seconds) })}
          >
            <div className="flex w-full items-start gap-3">
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2">
                  <i aria-hidden="true" className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ backgroundColor: color }} />
                  <span className="truncate font-bold text-fg" title={project.key}>
                    {project.key}
                  </span>
                </div>
                <div className="tabular mt-1 text-2xl font-extrabold text-fg">{formatDurationCompact(project.seconds)}</div>
                <div className="flex items-baseline gap-1.5 text-xs text-fg-subtle">
                  <Delta current={project.seconds} previous={previous ? (previous.get(project.key) ?? 0) : undefined} />
                  {language && <span className="truncate">{language}</span>}
                </div>
              </div>
              {share !== null && (
                <Ring
                  share={share}
                  size={56}
                  stroke={6}
                  color={color}
                  label={t('ai.shareLabel', { share: Math.round(share * 100) })}
                />
              )}
            </div>

            <div className="mt-3 h-1.5 w-full overflow-hidden rounded-full bg-ink-750" aria-hidden="true">
              <div className="h-full rounded-full" style={{ width: `${(project.seconds / total) * 100}%`, backgroundColor: color }} />
            </div>
            <div className="tabular mt-1 text-[11px] text-fg-subtle">
              {t('projects.shareOfTime', { share: Math.round((project.seconds / total) * 100) })}
            </div>

            {stat && (
              <dl className="tabular mt-3 grid w-full grid-cols-3 gap-x-3 gap-y-2 text-xs">
                <Figure label={t('ai.aiLines')} value={formatCount(stat.lines.ai_added)}>
                  <Delta current={stat.lines.ai_added} previous={previousAi ? (before?.lines.ai_added ?? 0) : undefined} good="neutral" />
                </Figure>
                <Figure label={t('ai.humanLines')} value={formatCount(stat.lines.human_added)}>
                  <Delta current={stat.lines.human_added} previous={previousAi ? (before?.lines.human_added ?? 0) : undefined} good="neutral" />
                </Figure>
                <Figure label={t('ai.prompts')} value={formatCount(stat.prompt_count)} />
                <Figure label={t('ai.sessions')} value={formatCount(stat.session_count)} />
                <Figure label={t('ai.tokens')} value={formatTokens(stat.tokens.total)} />
                <Figure label={t('ai.cost')} value={stat.cost.total > 0 ? `≈ ${formatCost(stat.cost.total)}` : '—'} />
              </dl>
            )}
          </button>
        )
      })}
    </div>
  )
}

function Figure({ label, value, children }: { label: string; value: string; children?: ReactNode }) {
  return (
    <div className="min-w-0">
      <dt className="truncate text-fg-subtle">{label}</dt>
      <dd className="flex items-baseline gap-1 font-bold text-fg">
        {value}
        {children && <span className="text-[11px] font-normal">{children}</span>}
      </dd>
    </div>
  )
}
