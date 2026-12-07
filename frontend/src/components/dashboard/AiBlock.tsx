import type { ReactNode } from 'react'

import type { AIAgentStat, AILines, AITokens, AICost } from '@/api/types'
import { SERIES_COLORS } from '@/lib/colors'
import { formatCost, formatCount, formatTokens } from '@/lib/format'
import { useT } from '@/i18n'
import { Delta } from '@/components/ui/Delta'
import { Ring } from '@/components/charts/Ring'

/** The AI figures of one period, for all projects or for one. */
export type AIFigures = {
  lines: AILines
  tokens: AITokens
  cost: AICost
  prompts: number
  sessions: number
  agents: AIAgentStat[]
  /** Coded seconds in the same period, for cost per hour. */
  codedSeconds: number
}

const TOKEN_COLORS = { input: SERIES_COLORS[0], cache: SERIES_COLORS[1], output: SERIES_COLORS[2] }

type AiBlockProps = {
  current: AIFigures
  previous: AIFigures | undefined
  pricesConfigured: boolean
}

export function AiBlock({ current, previous, pricesConfigured }: AiBlockProps) {
  const t = useT()
  const changed = current.lines.ai_added + current.lines.human_added
  const share = changed > 0 ? current.lines.ai_added / changed : 0
  const perHour = (figures: AIFigures) => (figures.codedSeconds > 0 ? figures.cost.total / (figures.codedSeconds / 3600) : 0)
  const tokens = current.tokens
  const tokenTotal = tokens.total || 1

  return (
    <div className="grid gap-5 lg:grid-cols-[auto_1fr]">
      <div className="flex items-center gap-4">
        <Ring share={share} size={104} label={t('ai.shareLabel', { share: Math.round(share * 100) })} />
        <div className="text-xs text-fg-subtle">
          <div className="text-sm font-bold text-fg">{t('ai.share')}</div>
          <div>{t('ai.shareHint')}</div>
          <div className="mt-1">
            <Delta current={share} previous={previous ? shareOf(previous.lines) : undefined} good="neutral" />
          </div>
        </div>
      </div>

      <div className="grid grid-cols-2 gap-x-5 gap-y-3 sm:grid-cols-4">
        <Metric label={t('ai.aiLines')} value={formatCount(current.lines.ai_added)}>
          <Delta current={current.lines.ai_added} previous={previous?.lines.ai_added} good="neutral" />
        </Metric>
        <Metric label={t('ai.humanLines')} value={formatCount(current.lines.human_added)}>
          <Delta current={current.lines.human_added} previous={previous?.lines.human_added} good="neutral" />
        </Metric>
        <Metric label={t('ai.prompts')} value={formatCount(current.prompts)}>
          <Delta current={current.prompts} previous={previous?.prompts} good="neutral" />
        </Metric>
        <Metric label={t('ai.sessions')} value={formatCount(current.sessions)}>
          <Delta current={current.sessions} previous={previous?.sessions} good="neutral" />
        </Metric>
        <Metric label={t('ai.cost')} value={current.cost.priced || current.cost.total > 0 ? `≈ ${formatCost(current.cost.total)}` : '—'}>
          <Delta current={current.cost.total} previous={previous?.cost.total} good="neutral" />
        </Metric>
        <Metric label={t('ai.costPerHour')} value={perHour(current) > 0 ? formatCost(perHour(current)) : '—'}>
          <Delta current={perHour(current)} previous={previous ? perHour(previous) : undefined} good="neutral" />
        </Metric>
        <Metric label={t('ai.tokens')} value={formatTokens(tokens.total)}>
          <Delta current={tokens.total} previous={previous?.tokens.total} good="neutral" />
        </Metric>
        <Metric
          label={t('ai.agents')}
          value={current.agents.length > 0 ? String(current.agents.length) : '—'}
          small
        >
          <span className="truncate">{current.agents.slice(0, 3).map((a) => a.agent).join(', ')}</span>
        </Metric>

        <div className="col-span-2 sm:col-span-4">
          <div className="flex h-2.5 gap-[2px] overflow-hidden rounded-full bg-ink-750" aria-hidden="true">
            {(
              [
                ['input', tokens.input],
                ['cache', tokens.cached_input],
                ['output', tokens.output],
              ] as const
            ).map(([key, value]) =>
              value > 0 ? (
                <div key={key} style={{ width: `${(value / tokenTotal) * 100}%`, backgroundColor: TOKEN_COLORS[key] }} />
              ) : null,
            )}
          </div>
          <div className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs text-fg-muted">
            <LegendItem color={TOKEN_COLORS.input} label={t('ai.tokensInput')} value={formatTokens(tokens.input)} />
            <LegendItem color={TOKEN_COLORS.cache} label={t('ai.tokensCache')} value={formatTokens(tokens.cached_input)} />
            <LegendItem color={TOKEN_COLORS.output} label={t('ai.tokensOutput')} value={formatTokens(tokens.output)} />
            {!pricesConfigured && (
              <span className="ml-auto text-fg-subtle">{t('ai.defaultPrices')}</span>
            )}
          </div>
        </div>
      </div>
    </div>
  )
}

function shareOf(lines: AILines): number | undefined {
  const changed = lines.ai_added + lines.human_added
  return changed > 0 ? lines.ai_added / changed : undefined
}

function Metric({ label, value, small, children }: { label: string; value: string; small?: boolean; children?: ReactNode }) {
  return (
    <div className="min-w-0">
      <div className="eyebrow">{label}</div>
      <div className={`tabular truncate font-extrabold text-fg ${small ? 'text-base' : 'text-xl'}`}>{value}</div>
      <div className="flex min-w-0 text-xs text-fg-subtle">{children}</div>
    </div>
  )
}

function LegendItem({ color, label, value }: { color: string; label: string; value: string }) {
  return (
    <span className="flex items-center gap-1.5">
      <i aria-hidden="true" className="inline-block h-2.5 w-2.5 rounded-[3px]" style={{ backgroundColor: color }} />
      {label} <span className="tabular text-fg">{value}</span>
    </span>
  )
}
