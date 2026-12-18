import { useMemo, useState, type ReactNode } from 'react'
import { Link, useSearchParams } from 'react-router'

import { useAIFiles, useAIOverview, useBootstrap, useSummary } from '@/api/queries'
import type { AICost, AIDayStat, AIFile, AILines, AIOverviewResponse, AITokens } from '@/api/types'
import { currentInterval, toApiParams } from '@/lib/interval'
import { fileName } from '@/lib/entities'
import { AI_COLOR, HUMAN_COLOR, SERIES_COLORS, colorFor } from '@/lib/colors'
import { formatCost, formatCount, formatDurationCompact, formatPercent, formatTokens } from '@/lib/format'
import { Card } from '@/components/ui/Card'
import { EmptyState, ErrorState, LoadingRows, Skeleton } from '@/components/ui/State'
import { RangePicker } from '@/components/ui/RangePicker'
import { useLanguage, useT, type MessageKey } from '@/i18n'
import { StatTile } from '@/components/ui/StatTile'
import { Delta } from '@/components/ui/Delta'
import { Sparkline } from '@/components/charts/Sparkline'
import { SplitBar } from '@/components/charts/SplitBar'
import { RankedBars } from '@/components/charts/RankedBars'
import { colorOf, formatPeriod, projectColors } from '@/components/dashboard/shared'

/** Lines written, counting both additions and removals as work done. */
function lineVolume(lines: AILines, side: 'ai' | 'human'): number {
  return side === 'ai' ? lines.ai_added + lines.ai_removed : lines.human_added + lines.human_removed
}

/** The model the server reports for AI work whose heartbeats did not name one. */
const UNKNOWN_MODEL = 'unknown'

/** Cost is a money figure, not a series identity: one colour for it on the whole page. */
const COST_COLOR = 'var(--color-violet)'

const TOKEN_COLORS = { cache: SERIES_COLORS[1], input: SERIES_COLORS[0], output: SERIES_COLORS[2] }

/**
 * Days before cache tokens were first recorded. On those days the plugins folded cache
 * reads into the input figure, so their cost is an upper bound.
 */
function isBeforeCacheTracking(day: AIDayStat, since: string | null): boolean {
  if (!since) return true
  return new Date(day.date).getTime() < new Date(since).getTime()
}

export function AiOverviewPage() {
  const [search] = useSearchParams()
  const params = useMemo(() => toApiParams(search), [search])
  const t = useT()
  const language = useLanguage()

  const query = useAIOverview(params)
  // The summary names the period this range is compared against, and its projects give
  // every project the same colour as on the dashboard.
  const summaryQuery = useSummary(params)
  const previousRange = summaryQuery.data?.previous ?? null
  const previousParams = useMemo(() => {
    const result: Record<string, string> = {}
    if (previousRange) {
      result.from = previousRange.from
      result.to = previousRange.to
    }
    return result
  }, [previousRange])
  const previousQuery = useAIOverview(previousParams, previousRange !== null)
  const previous = previousRange ? previousQuery.data : undefined
  const aiFiles = useAIFiles(params, 'ai')
  const humanFiles = useAIFiles(params, 'human')

  const colors = useMemo(() => {
    const map = projectColors(summaryQuery.data?.summary.projects)
    for (const project of query.data?.by_project ?? []) {
      const key = project.project || 'unknown'
      if (!map.has(key)) map.set(key, colorFor(key, map.size))
    }
    return map
  }, [summaryQuery.data, query.data])

  if (query.isError) {
    return (
      <ErrorState
        message={t('ai.loadError', { error: (query.error as Error).message })}
        onRetry={() => query.refetch()}
      />
    )
  }

  const data = query.data
  const interval = currentInterval(search)
  const rangeName = interval ? t(`range.${interval}` as MessageKey) : t('dashboard.customRange')

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end gap-3">
        <div className="min-w-0">
          <h1 className="text-3xl font-extrabold tracking-tight text-fg">{t('nav.ai')}</h1>
          {data && (
            <p className="tabular mt-1 text-sm text-fg-subtle">
              {rangeName} · {formatPeriod(data.from, data.to, language)}
              {previousRange && (
                <> · {t('dashboard.comparedWith', { period: formatPeriod(previousRange.from, previousRange.to, language) })}</>
              )}
            </p>
          )}
        </div>
        <div className="ml-auto">
          <RangePicker periodStart={data?.from} />
        </div>
      </div>

      {query.isPending || !data ? (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-6">
          {Array.from({ length: 6 }, (_, i) => (
            <Skeleton key={i} className="h-[7.5rem]" />
          ))}
        </div>
      ) : data.totals.tokens.total === 0 && data.ai_seconds === 0 ? (
        <Card>
          <EmptyState message={t('ai.empty')} />
        </Card>
      ) : (
        <>
          <DataNotes data={data} />

          <Kpis data={data} previous={previous} />

          <div className="grid items-start gap-4 xl:grid-cols-2">
            <Card title={t('ai.costByProject')} meta={t('ai.costByProjectMeta')}>
              <CostList
                rows={data.by_project.map((project) => {
                  const name = project.project || 'unknown'
                  return {
                    key: name,
                    label: name,
                    color: colorOf(colors, name),
                    cost: project.cost,
                    tokens: project.tokens.total,
                    lines: lineVolume(project.lines, 'ai'),
                    prompts: project.prompt_count,
                    sessions: project.session_count,
                  }
                })}
                emptyMessage={t('ai.costByProjectEmpty')}
              />
            </Card>
            <Card title={t('ai.costByAgent')} meta={t('ai.costByAgentMeta')}>
              <CostList
                rows={data.by_agent.map((agent) => ({
                  key: agent.agent || 'unknown',
                  label: agent.agent || t('ai.unknownAgent'),
                  cost: agent.cost,
                  tokens: agent.tokens.total,
                  lines: lineVolume(agent.lines, 'ai'),
                  prompts: agent.prompt_count,
                  sessions: agent.session_count,
                }))}
                emptyMessage={t('ai.costByAgentEmpty')}
              />
            </Card>
          </div>

          <div className="grid items-start gap-4 xl:grid-cols-2">
            <Card title={t('ai.costPerDay')} meta={t('ai.costPerDayMeta')}>
              <CostPerDay data={data} />
            </Card>
            <Card title={t('ai.linesPerDay')} meta={t('ai.linesPerDayMeta')}>
              <LinesPerDay data={data} />
            </Card>
          </div>

          <div className="grid items-start gap-4 lg:grid-cols-3">
            <Card title={t('ai.splitTime')} meta={t('ai.splitTimeMeta')}>
              <SplitBar
                parts={[
                  { label: t('ai.partAi'), value: data.ai_seconds, color: AI_COLOR, display: formatDurationCompact(data.ai_seconds) },
                  { label: t('ai.partHuman'), value: data.human_seconds, color: HUMAN_COLOR, display: formatDurationCompact(data.human_seconds) },
                ]}
              />
            </Card>
            <Card title={t('ai.splitLines')} meta={t('ai.splitLinesMeta')}>
              <SplitBar
                parts={[
                  { label: t('ai.partAi'), value: lineVolume(data.totals.lines, 'ai'), color: AI_COLOR, display: formatCount(lineVolume(data.totals.lines, 'ai')) },
                  { label: t('ai.partHuman'), value: lineVolume(data.totals.lines, 'human'), color: HUMAN_COLOR, display: formatCount(lineVolume(data.totals.lines, 'human')) },
                ]}
              />
            </Card>
            <Card title={t('ai.splitTokens')} meta={t('ai.splitTokensMeta')}>
              <SplitBar
                parts={[
                  { label: t('ai.tokensCacheReads'), value: data.totals.tokens.cached_input, color: TOKEN_COLORS.cache, display: formatTokens(data.totals.tokens.cached_input) },
                  { label: t('ai.tokensFreshInput'), value: data.totals.tokens.input, color: TOKEN_COLORS.input, display: formatTokens(data.totals.tokens.input) },
                  { label: t('ai.tokensOutput'), value: data.totals.tokens.output, color: TOKEN_COLORS.output, display: formatTokens(data.totals.tokens.output) },
                ]}
              />
            </Card>
          </div>

          <Card title={t('ai.byModel')} meta={t('ai.byModelMeta', { n: data.by_model.length })}>
            <UsageTable
              firstColumn={t('ai.colModel')}
              emptyMessage={t('ai.byModelEmpty')}
              rows={data.by_model.map((model) => ({
                key: `${model.model}-${model.version}`,
                label: <ModelLabel model={model.model} version={model.version} />,
                ...model,
              }))}
            />
          </Card>

          <div className="grid items-start gap-4 lg:grid-cols-2">
            <Card title={t('ai.aiProjects')} meta={t('ai.linesChanged')}>
              <RankedBars
                items={data.by_project
                  .map((project) => ({ key: project.project || 'unknown', seconds: lineVolume(project.lines, 'ai') }))
                  .filter((item) => item.seconds > 0)}
                emptyMessage={t('ai.aiProjectsEmpty')}
                formatValue={formatCount}
              />
            </Card>
            <Card title={t('ai.humanProjects')} meta={t('ai.linesChanged')}>
              <RankedBars
                items={data.by_project
                  .map((project) => ({ key: project.project || 'unknown', seconds: lineVolume(project.lines, 'human') }))
                  .filter((item) => item.seconds > 0)}
                emptyMessage={t('ai.humanProjectsEmpty')}
                formatValue={formatCount}
              />
            </Card>
          </div>

          <div className="grid items-start gap-4 lg:grid-cols-2">
            <FilesCard title={t('ai.aiFiles')} query={aiFiles} value={(file) => file.ai_lines} />
            <FilesCard title={t('ai.humanFiles')} query={humanFiles} value={(file) => Math.abs(file.human_lines)} />
          </div>
        </>
      )}
    </div>
  )
}

function Kpis({ data, previous }: { data: AIOverviewResponse; previous: AIOverviewResponse | undefined }) {
  const t = useT()
  const totals = data.totals
  const before = previous?.totals
  const coding = data.ai_seconds + data.human_seconds
  const addedLines = totals.lines.ai_added + totals.lines.human_added
  const days = data.by_day

  return (
    <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-6">
      <StatTile
        label={t('ai.cost')}
        value={totals.cost.priced || totals.cost.total > 0 ? `≈ ${formatCost(totals.cost.total)}` : '—'}
        emphasis
        delta={<Delta current={totals.cost.total} previous={before?.cost.total} good="neutral" />}
        note={totals.unpriced_tokens > 0 ? t('ai.costNote', { n: formatTokens(totals.unpriced_tokens) }) : undefined}
        footer={
          days.length > 1 ? (
            <Sparkline values={days.map((day) => day.cost.total)} label={t('kpi.aiCostTrend')} color={COST_COLOR} />
          ) : undefined
        }
      />
      <StatTile
        label={t('ai.tokens')}
        value={formatTokens(totals.tokens.total)}
        delta={<Delta current={totals.tokens.total} previous={before?.tokens.total} good="neutral" />}
        note={t('ai.tokensNote', { n: formatTokens(totals.tokens.output) })}
        footer={
          days.length > 1 ? (
            <Sparkline values={days.map((day) => day.tokens.total)} label={t('ai.tokensTrend')} color={COST_COLOR} />
          ) : undefined
        }
      />
      <StatTile
        label={t('ai.aiTime')}
        value={formatDurationCompact(data.ai_seconds)}
        delta={<Delta current={data.ai_seconds} previous={previous?.ai_seconds} good="neutral" />}
        note={coding > 0 ? t('ai.aiTimeNote', { share: Math.round((data.ai_seconds / coding) * 100) }) : undefined}
      />
      <StatTile
        label={t('ai.aiLines')}
        value={formatCount(totals.lines.ai_added)}
        delta={<Delta current={totals.lines.ai_added} previous={before?.lines.ai_added} good="neutral" />}
        note={
          addedLines > 0
            ? t('ai.aiLinesNote', { share: Math.round((totals.lines.ai_added / addedLines) * 100) })
            : undefined
        }
      />
      <StatTile
        label={t('ai.prompts')}
        value={formatCount(totals.prompt_count)}
        delta={<Delta current={totals.prompt_count} previous={before?.prompt_count} good="neutral" />}
        note={
          totals.prompt_count > 0
            ? t('ai.promptsNote', { n: formatCount(Math.round(totals.prompt_length_total / totals.prompt_count)) })
            : undefined
        }
      />
      <StatTile
        label={t('ai.sessions')}
        value={formatCount(totals.session_count)}
        delta={<Delta current={totals.session_count} previous={before?.session_count} good="neutral" />}
        note={
          totals.session_count > 0 && totals.cost.total > 0
            ? t('ai.sessionsNote', { cost: formatCost(totals.cost.total / totals.session_count) })
            : undefined
        }
      />
    </div>
  )
}

/**
 * What the numbers on this page can and cannot say.
 *
 * Shown above the figures rather than under them: a cost that leaves out tokens, or
 * prices cache reads at the full input rate, is worse than no cost at all if the reader
 * does not know it.
 */
function DataNotes({ data }: { data: AIOverviewResponse }) {
  const t = useT()
  const language = useLanguage()
  const isAdmin = useBootstrap().data?.user.is_admin ?? false
  const notes: ReactNode[] = []

  const since = data.cached_tokens_since
  const daysBefore = data.by_day.filter((day) => day.tokens.total > 0 && isBeforeCacheTracking(day, since))
  if (daysBefore.length > 0) {
    if (!since) {
      notes.push(t('ai.noteCacheNever'))
    } else {
      const sinceCost = data.by_day
        .filter((day) => !isBeforeCacheTracking(day, since))
        .reduce((sum, day) => sum + day.cost.total, 0)
      const date = new Date(since).toLocaleDateString(language, { day: 'numeric', month: 'short', year: 'numeric' })
      notes.push(
        <>
          <b className="font-semibold text-fg">{t('ai.noteCacheTitle', { date })}</b>{' '}
          {t('ai.noteCacheBody', { cost: formatCost(sinceCost), date })}
        </>,
      )
    }
  }

  if (data.totals.unpriced_tokens > 0) {
    const exact = data.totals.unpriced_tokens / data.totals.tokens.total
    // Rounding a real share down to "0%" reads as "none", which is the opposite of
    // what this note is for.
    const share = exact < 0.01 ? t('ai.underOnePercent') : t('ai.percent', { n: Math.round(exact * 100) })
    notes.push(
      <>
        <b className="font-semibold text-fg">
          {t('ai.noteNoPriceTitle', { tokens: formatTokens(data.totals.unpriced_tokens), share })}
        </b>{' '}
        {t('ai.noteNoPriceBody')}{' '}
        {isAdmin ? (
          <Link to="/settings?tab=admin" className="text-accent underline underline-offset-2 hover:text-fg">
            {t('ai.editPrices')}
          </Link>
        ) : (
          t('ai.askAdmin')
        )}
      </>,
    )
  }

  if (!data.prices_configured) {
    notes.push(t('ai.noteDefaultPrices'))
  }

  if (notes.length === 0) return null

  return (
    <section aria-label={t('ai.notesTitle')} className="rounded-panel border border-ink-700 bg-ink-850 px-4 py-3">
      <h2 className="eyebrow mb-1.5">{t('ai.notesTitle')}</h2>
      <ul className="space-y-1.5 text-xs text-fg-muted">
        {notes.map((note, index) => (
          <li key={index} className="flex gap-2">
            <span aria-hidden="true" className="mt-[0.4rem] h-1 w-1 shrink-0 rounded-full bg-fg-subtle" />
            <span className="min-w-0">{note}</span>
          </li>
        ))}
      </ul>
    </section>
  )
}

type CostRow = {
  key: string
  label: string
  /** Project colour; agents have no identity colour. */
  color?: string
  cost: AICost
  tokens: number
  lines: number
  prompts: number
  sessions: number
}

/**
 * Cost per project or agent as a ranked list. The bar is the share of the priced cost;
 * the line under it carries the volume behind that cost.
 */
function CostList({ rows, emptyMessage }: { rows: CostRow[]; emptyMessage: string }) {
  const t = useT()
  const [expanded, setExpanded] = useState(false)
  const limit = 8

  const visible = rows.filter((row) => row.tokens > 0 || row.cost.total > 0)
  if (visible.length === 0) return <EmptyState message={emptyMessage} />

  const sorted = [...visible].sort((a, b) => b.cost.total - a.cost.total || b.tokens - a.tokens)
  const total = sorted.reduce((sum, row) => sum + row.cost.total, 0)
  const max = sorted[0].cost.total
  const shown = expanded ? sorted : sorted.slice(0, limit)

  return (
    <div>
      <ul className="space-y-2.5">
        {shown.map((row) => {
          const share = total > 0 ? row.cost.total / total : 0
          return (
            <li key={row.key} className="min-w-0">
              <div className="flex items-baseline gap-2">
                {row.color && (
                  <i
                    aria-hidden="true"
                    className="inline-block h-2.5 w-2.5 shrink-0 self-center rounded-[3px]"
                    style={{ backgroundColor: row.color }}
                  />
                )}
                <span className="min-w-0 truncate text-sm text-fg" title={row.label}>
                  {row.label}
                </span>
                <span className="tabular ml-auto shrink-0 text-sm font-semibold text-fg">
                  {row.cost.priced ? formatCost(row.cost.total) : <span className="font-normal text-fg-subtle">{t('ai.noPrice')}</span>}
                </span>
                <span className="tabular w-10 shrink-0 text-right text-xs text-fg-subtle">
                  {row.cost.priced ? formatPercent(share) : ''}
                </span>
              </div>
              <div
                className="mt-1 h-[3px] w-full overflow-hidden rounded-full bg-ink-800"
                title={`${row.label}: ${row.cost.priced ? formatCost(row.cost.total) : t('ai.noPrice')}`}
              >
                <div
                  className="h-full rounded-full"
                  style={{
                    width: `${max > 0 ? Math.max((row.cost.total / max) * 100, row.cost.total > 0 ? 1.5 : 0) : 0}%`,
                    backgroundColor: COST_COLOR,
                  }}
                />
              </div>
              <div className="tabular mt-1 text-xs leading-snug text-fg-subtle">
                {t('ai.costRowDetail', {
                  tokens: formatTokens(row.tokens),
                  lines: formatCount(row.lines),
                  prompts: formatCount(row.prompts),
                  sessions: formatCount(row.sessions),
                })}
              </div>
            </li>
          )
        })}
      </ul>
      {sorted.length > limit && (
        <button
          type="button"
          onClick={() => setExpanded((value) => !value)}
          className="mt-3 text-xs text-accent transition-colors hover:text-fg"
        >
          {expanded ? t('ai.showTop', { n: limit }) : t('ai.showAll', { n: sorted.length })}
        </button>
      )}
    </div>
  )
}

/**
 * Cost per day. Days before cache tokens were recorded are hatched: their cost is an
 * upper bound, and the chart must not draw them like the measured ones.
 */
function CostPerDay({ data }: { data: AIOverviewResponse }) {
  const t = useT()
  const language = useLanguage()
  const days = data.by_day
  if (days.length === 0 || days.every((day) => day.cost.total === 0)) {
    return <EmptyState message={t('ai.costPerDayEmpty')} />
  }

  const max = days.reduce((widest, day) => Math.max(widest, day.cost.total), 0)
  const hasEstimated = days.some((day) => day.cost.total > 0 && isBeforeCacheTracking(day, data.cached_tokens_since))
  const hatched = 'repeating-linear-gradient(135deg, var(--color-violet) 0 3px, transparent 3px 6px)'

  return (
    <div>
      <div className="flex h-40 items-end gap-1">
        {days.map((day) => {
          const estimated = isBeforeCacheTracking(day, data.cached_tokens_since)
          const label = new Date(day.date).toLocaleDateString(language, { weekday: 'short', day: 'numeric', month: 'short' })
          const value = `≈ ${formatCost(day.cost.total)}`
          return (
            <div
              key={day.date}
              className="flex h-full min-w-1 max-w-8 flex-1 flex-col justify-end"
              title={estimated ? `${label}: ${value} (${t('ai.upperBound')})` : `${label}: ${value}`}
            >
              {day.cost.total > 0 && (
                <span
                  className="w-full rounded-[2px] border border-violet"
                  style={{
                    height: `${(day.cost.total / max) * 100}%`,
                    background: estimated ? hatched : COST_COLOR,
                  }}
                />
              )}
            </div>
          )
        })}
      </div>
      <div className="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-xs text-fg-muted">
        <span className="flex items-center gap-1.5">
          <i aria-hidden="true" className="inline-block h-2.5 w-2.5 rounded-[3px]" style={{ backgroundColor: COST_COLOR }} />
          {t('ai.legendMeasured')}
        </span>
        {hasEstimated && (
          <span className="flex items-center gap-1.5">
            <i
              aria-hidden="true"
              className="inline-block h-2.5 w-2.5 rounded-[3px] border border-violet"
              style={{ background: hatched }}
            />
            {t('ai.legendUpperBound')}
          </span>
        )}
      </div>
    </div>
  )
}

/** One stacked column per day: AI lines against hand-written lines. */
function LinesPerDay({ data }: { data: AIOverviewResponse }) {
  const t = useT()
  const language = useLanguage()
  const days = data.by_day.filter((day) => lineVolume(day.lines, 'ai') > 0 || lineVolume(day.lines, 'human') > 0)
  if (days.length === 0) {
    return <EmptyState message={t('ai.linesPerDayEmpty')} />
  }

  const max = days.reduce(
    (widest, day) => Math.max(widest, lineVolume(day.lines, 'ai') + lineVolume(day.lines, 'human')),
    0,
  )

  return (
    <div>
      <div className="flex h-40 items-end gap-1">
        {days.map((day) => {
          const ai = lineVolume(day.lines, 'ai')
          const human = lineVolume(day.lines, 'human')
          const label = new Date(day.date).toLocaleDateString(language, { weekday: 'short', day: 'numeric', month: 'short' })
          return (
            <div
              key={day.date}
              className="flex h-full min-w-1 max-w-8 flex-1 flex-col justify-end gap-[2px]"
              title={t('ai.linesPerDayTooltip', { day: label, ai: formatCount(ai), human: formatCount(human) })}
            >
              {ai > 0 && (
                <span className="w-full rounded-[2px]" style={{ height: `${(ai / max) * 100}%`, backgroundColor: AI_COLOR }} />
              )}
              {human > 0 && (
                <span className="w-full rounded-[2px]" style={{ height: `${(human / max) * 100}%`, backgroundColor: HUMAN_COLOR }} />
              )}
            </div>
          )
        })}
      </div>
      <div className="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-xs text-fg-muted">
        <span className="flex items-center gap-1.5">
          <i aria-hidden="true" className="inline-block h-2.5 w-2.5 rounded-[3px]" style={{ backgroundColor: AI_COLOR }} />
          {t('ai.partAi')}
        </span>
        <span className="flex items-center gap-1.5">
          <i aria-hidden="true" className="inline-block h-2.5 w-2.5 rounded-[3px]" style={{ backgroundColor: HUMAN_COLOR }} />
          {t('ai.partHuman')}
        </span>
      </div>
    </div>
  )
}

function ModelLabel({ model, version }: { model: string; version: string }) {
  const t = useT()
  if (model === UNKNOWN_MODEL) {
    return (
      <>
        <span className="text-fg">{t('ai.unknownModel')}</span>
        <span className="ml-1.5 text-xs text-fg-subtle">{t('ai.unknownModelHint')}</span>
      </>
    )
  }
  return (
    <>
      <span className="text-fg">{model}</span>
      {version && <span className="ml-1.5 text-fg-subtle">{version}</span>}
    </>
  )
}

type UsageRow = {
  key: string
  label: ReactNode
  lines: AILines
  tokens: AITokens
  cost: AICost
  prompt_count: number
}

/** Tokens, lines, prompts and cost per model. */
function UsageTable({ firstColumn, rows, emptyMessage }: { firstColumn: string; rows: UsageRow[]; emptyMessage: string }) {
  const t = useT()
  if (rows.length === 0) {
    return <EmptyState message={emptyMessage} />
  }

  const headers: MessageKey[] = ['ai.tokensCache', 'ai.tokensInput', 'ai.tokensOutput', 'ai.aiLines', 'ai.prompts', 'ai.cost']

  return (
    <div className="overflow-x-auto">
      <table className="w-full min-w-[44rem] text-sm">
        <thead>
          <tr className="border-b border-ink-700 text-left">
            <th className="eyebrow pb-2 font-normal">{firstColumn}</th>
            {headers.map((header) => (
              <th key={header} className="eyebrow pb-2 text-right font-normal">
                {t(header)}
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="divide-y divide-ink-700">
          {rows.map((row) => (
            <tr key={row.key}>
              <td className="py-2 pr-3">{row.label}</td>
              <td className="tabular py-2 text-right text-fg-muted">{formatTokens(row.tokens.cached_input)}</td>
              <td className="tabular py-2 text-right text-fg-muted">{formatTokens(row.tokens.input)}</td>
              <td className="tabular py-2 text-right text-fg-muted">{formatTokens(row.tokens.output)}</td>
              <td className="tabular py-2 text-right text-fg-muted">{formatCount(lineVolume(row.lines, 'ai'))}</td>
              <td className="tabular py-2 text-right text-fg-muted">{formatCount(row.prompt_count)}</td>
              {row.cost.priced ? (
                <td className="tabular py-2 text-right text-fg">{formatCost(row.cost.total)}</td>
              ) : (
                <td className="tabular py-2 text-right text-fg-subtle" title={t('ai.noPriceHint')}>
                  {t('ai.noPrice')}
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function FilesCard({
  title,
  query,
  value,
}: {
  title: string
  query: ReturnType<typeof useAIFiles>
  value: (file: AIFile) => number
}) {
  const t = useT()
  return (
    <Card title={title} meta={t('ai.linesChanged')}>
      {query.isPending ? (
        <LoadingRows rows={6} />
      ) : query.isError ? (
        <ErrorState message={t('ai.filesError')} onRetry={() => query.refetch()} />
      ) : (
        <>
          <RankedBars
            items={(query.data?.items ?? [])
              .map((file) => ({ key: file.entity, seconds: value(file) }))
              .filter((item) => item.seconds > 0)}
            emptyMessage={t('ai.filesEmpty')}
            formatLabel={fileName}
            formatValue={formatCount}
          />
          {query.data?.truncated && (
            <p className="mt-3 text-xs text-fg-subtle">{t('ai.filesTruncated', { n: query.data.limit })}</p>
          )}
        </>
      )}
    </Card>
  )
}
