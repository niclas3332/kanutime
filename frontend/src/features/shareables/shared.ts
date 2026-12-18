import { apiUrl } from '@/api/client'
import type { ShareableAIFigure, ShareableConfig, ShareableFormat, ShareableKind } from '@/api/types'
import type { MessageKey, Translate } from '@/i18n'
import { serverConfig } from '@/lib/bootstrap'

/** Order of the kind picker: pages and cards first, raw data last. */
export const KINDS: ShareableKind[] = [
  'profile',
  'activity',
  'languages',
  'projects',
  'weekly',
  'ai',
  'readme_stats',
  'badge',
  'shields',
  'json',
]

export const FORMATS: Record<ShareableKind, ShareableFormat> = {
  profile: 'html',
  activity: 'svg',
  languages: 'svg',
  projects: 'svg',
  weekly: 'svg',
  ai: 'svg',
  readme_stats: 'svg',
  badge: 'svg',
  shields: 'json',
  json: 'json',
}

export type FieldId =
  | 'title'
  | 'interval'
  | 'weeklyInterval'
  | 'theme'
  | 'lang'
  | 'projects'
  | 'project'
  | 'languages'
  | 'showProjects'
  | 'showLanguages'
  | 'showActivity'
  | 'limit'
  | 'ai'
  | 'badge'

/** Which settings apply to which kind; the server ignores the rest. */
export const KIND_FIELDS: Record<ShareableKind, FieldId[]> = {
  profile: ['title', 'interval', 'lang', 'projects', 'languages', 'showLanguages', 'showProjects', 'showActivity', 'limit', 'ai'],
  activity: ['title', 'theme', 'lang', 'project'],
  languages: ['title', 'interval', 'theme', 'lang', 'projects', 'languages', 'limit'],
  projects: ['title', 'interval', 'theme', 'lang', 'projects', 'languages', 'limit'],
  weekly: ['title', 'weeklyInterval', 'theme', 'lang', 'projects', 'languages', 'showLanguages', 'showProjects'],
  ai: ['title', 'interval', 'theme', 'lang', 'projects', 'ai'],
  readme_stats: ['title', 'interval', 'theme', 'lang', 'projects', 'languages', 'limit'],
  badge: ['interval', 'projects', 'languages', 'badge'],
  shields: ['interval', 'projects', 'languages', 'badge'],
  json: ['interval', 'lang', 'projects', 'languages', 'showLanguages', 'showProjects', 'limit', 'ai'],
}

/** The ranges of the app's range picker that a shareable can use. */
export const INTERVALS = [
  'today',
  'yesterday',
  'week',
  'last_7_days',
  'month',
  'last_30_days',
  'last_6_months',
  'last_12_months',
  'year',
  'any',
] as const

export const AI_FIGURES: ShareableAIFigure[] = ['share', 'lines', 'prompts', 'sessions', 'tokens', 'cost']

export function defaultConfig(kind: ShareableKind, lang: 'en' | 'de'): ShareableConfig {
  return {
    name: '',
    title: '',
    interval: kind === 'weekly' ? 'last_7_days' : 'last_30_days',
    theme: 'dark',
    lang,
    projects: [],
    languages: [],
    show_projects: false,
    show_languages: true,
    show_activity: kind === 'profile',
    limit: 5,
    ai_figures: kind === 'ai' ? ['share', 'lines', 'prompts', 'sessions'] : [],
    label: '',
    color: '',
  }
}

/** Fits a config to a kind the user switched to, so the server accepts it. */
export function fitConfig(kind: ShareableKind, config: ShareableConfig): ShareableConfig {
  const next = { ...config }
  if (kind === 'weekly' && next.interval !== 'week' && next.interval !== 'last_7_days') next.interval = 'last_7_days'
  if (kind === 'activity') {
    next.projects = next.projects.slice(0, 1)
    next.languages = []
  }
  if (kind === 'ai' && next.ai_figures.length === 0) next.ai_figures = ['share', 'lines', 'prompts', 'sessions']
  return next
}

export function kindLabel(kind: ShareableKind, t: Translate): string {
  return t(`shareables.kind.${kind}` as MessageKey)
}

export function previewUrl(kind: ShareableKind, config: ShareableConfig, theme?: string): string {
  return apiUrl('/shareables/preview', { kind, config: JSON.stringify(config), ...(theme ? { theme } : {}) })
}

export function publicUrl(path: string): string {
  return serverConfig.publicUrl.replace(/\/$/, '') + path
}

export type Snippet = { label: MessageKey; value: string }

/** The ways to use a shareable's url, shown once right after it was created. */
export function snippetsFor(kind: ShareableKind, url: string): Snippet[] {
  const alt = 'KanuTime'
  switch (FORMATS[kind]) {
    case 'html':
      return [
        { label: 'shareables.snippet.url', value: url },
        { label: 'shareables.snippet.markdown', value: `[${alt}](${url})` },
        { label: 'shareables.snippet.html', value: `<a href="${url}">${alt}</a>` },
      ]
    case 'json':
      if (kind === 'shields') {
        const badge = `https://img.shields.io/endpoint?url=${encodeURIComponent(url)}`
        return [
          { label: 'shareables.snippet.url', value: url },
          { label: 'shareables.snippet.shields', value: `![${alt}](${badge})` },
        ]
      }
      return [{ label: 'shareables.snippet.url', value: url }]
    default: {
      const snippets: Snippet[] = [
        { label: 'shareables.snippet.url', value: url },
        { label: 'shareables.snippet.markdown', value: `![${alt}](${url})` },
        { label: 'shareables.snippet.html', value: `<img src="${url}" alt="${alt}">` },
      ]
      if (kind !== 'badge') {
        snippets.push({
          label: 'shareables.snippet.auto',
          value:
            `<picture>\n  <source media="(prefers-color-scheme: dark)" srcset="${url}?theme=dark">\n` +
            `  <img src="${url}?theme=light" alt="${alt}">\n</picture>`,
        })
      }
      return snippets
    }
  }
}
