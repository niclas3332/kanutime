/**
 * Mirrors of the DTOs in routes/api/ui. Kept hand-written rather than generated so
 * the shape stays readable; the Go structs are the source of truth.
 */

/** Every duration in this api is a plain number of seconds. */
export type SummaryItem = {
  key: string
  seconds: number
}

export type Summary = {
  from: string
  to: string
  num_heartbeats: number
  projects: SummaryItem[]
  languages: SummaryItem[]
  editors: SummaryItem[]
  operating_systems: SummaryItem[]
  machines: SummaryItem[]
  labels: SummaryItem[]
  branches: SummaryItem[]
  entities: SummaryItem[]
  categories: SummaryItem[]
}

export type AvailableFilters = {
  projects: string[]
  languages: string[]
  machines: string[]
  labels: string[]
  categories: string[]
}

export type SummaryResponse = {
  summary: Summary
  available_filters: AvailableFilters
  editor_colors: Record<string, string>
  language_colors: Record<string, string>
  os_colors: Record<string, string>
  user_first_data: string
  data_retention_months: number
  /** The period this range is compared against; null for all time. */
  previous: { from: string; to: string } | null
}

export type TimelineItem = {
  date: string
  projects: { name: string; seconds: number }[]
}

export type TimelineResponse = {
  items: TimelineItem[]
  available: boolean
  min_range_days: number
  max_range_days: number
}

export type HourlyBreakdownItem = {
  from_time: string
  seconds: number
  entity: string
}

export type HourlyProject = {
  project: string
  items: HourlyBreakdownItem[]
}

/** Uninterrupted work on one project; seconds can be less than end - start. */
export type WorkBlock = {
  project: string
  start: string
  end: string
  seconds: number
}

export type BlocksResponse = {
  from: string
  to: string
  blocks: WorkBlock[]
  sessions: number
  total_seconds: number
  previous: { from: string; to: string } | null
}

export type HourlyResponse = {
  from: string
  items: HourlyProject[]
  truncated: boolean
  max_durations: number
}

export type ProjectItem = {
  project: string
  top_language: string
  /** Heartbeats recorded. Kept for tooltips; the list shows `seconds`. */
  count: number
  /** All-time total tracked on this project. */
  seconds: number
  first: string
  last: string
}

export type Paged<T> = {
  items: T[]
  page: number
  page_size: number
  has_more: boolean
}

export type LeaderboardItem = {
  rank: number
  user_id: string
  seconds: number
  key: string | null
  is_me: boolean
  languages?: string[]
}

export type LeaderboardResponse = {
  items: LeaderboardItem[]
  by: string
  key: string
  top_keys: string[]
  interval_label: string
  page: number
  page_size: number
  has_more: boolean
}

export type Sharing = {
  max_days: number
  projects: boolean
  languages: boolean
  editors: boolean
  operating_systems: boolean
  machines: boolean
  labels: boolean
  activity_chart: boolean
}

export type User = {
  id: string
  email: string
  api_key: string
  location: string
  start_of_week: number
  created_at: string
  last_logged_in_at: string
  auth_type: string
  is_admin: boolean
  has_data: boolean
  reports_weekly: boolean
  public_leaderboard: boolean
  exclude_unknown_projects: boolean
  heartbeats_timeout_sec: number
  readme_stats_base_url: string
  sharing: Sharing
  wakatime_connected: boolean
  /** How the WakaTime relay is connected: OAuth (official WakaTime), an API key (another wakapi), or not at all. */
  wakatime_connection: '' | 'api_key' | 'oauth'
  wakatime_api_url: string
  /** An API key connection to the official WakaTime, which WakaTime deprecated in favour of OAuth. */
  wakatime_api_key_deprecated: boolean
  has_active_subscription: boolean
  subscribed_until: string | null
}

export type BootstrapResponse = {
  user: User
}

/** One alias with every original name mapping onto it. */
export type AliasGroup = {
  key: string
  type: number
  values: string[]
}

export type LabelGroup = {
  label: string
  projects: string[]
}

export type LanguageMapping = {
  id: number
  extension: string
  language: string
}

export type ApiKeyItem = {
  label: string
  api_key: string
  read_only: boolean
  /** The account's main key: regenerable, not deletable. */
  primary: boolean
}

export type WebauthnCredential = {
  name: string
  created_at: string
  last_used_at: string | null
}

export type SettingsResponse = {
  user: User
  aliases: AliasGroup[]
  labels: LabelGroup[]
  language_mappings: LanguageMapping[]
  api_keys: ApiKeyItem[]
  projects: string[]
  webauthn_credentials: WebauthnCredential[]
  readme_card_title: string
  subscription_price: string
  support_contact: string
  wakatime_api_url: string
  /** False when the server has no WakaTime OAuth app configured. */
  wakatime_oauth_enabled: boolean
}

/** Instance-wide identity. Admin only. */
export type Branding = {
  instance_name: string
  badge_label: string
  badge_color: string
  readme_card_title: string
  logo_url: string
  footer_text: string
  footer_url: string
  activity_title: string
  activity_logo_url: string
  activity_color_min_dark: string
  activity_color_max_dark: string
  activity_color_min_light: string
  activity_color_max_light: string
}

export type BrandingResponse = {
  effective: Branding
  overrides: Branding
  defaults: Branding
}

export type DayTotal = {
  date: string
  seconds: number
}

export type WeekdayStat = {
  /** 0 is Sunday, matching Date.getDay(). */
  weekday: number
  total_seconds: number
  average_seconds: number
  days: number
}

export type Streak = {
  current: number
  longest: number
  longest_start: string | null
  longest_end: string | null
}

export type InsightsResponse = {
  from: string
  to: string
  total_seconds: number
  daily_average: number
  active_days: number
  day_count: number
  ai_seconds: number
  human_seconds: number
  most_active_day: DayTotal | null
  daily: DayTotal[]
  weekdays: WeekdayStat[]
  streak: Streak
  projects: SummaryItem[]
  languages: SummaryItem[]
  editors: SummaryItem[]
  operating_systems: SummaryItem[]
  machines: SummaryItem[]
  categories: SummaryItem[]
  language_colors: Record<string, string>
  editor_colors: Record<string, string>
  os_colors: Record<string, string>
  /** The period before the range, the default for comparing; null for all time and in Wrapped. */
  previous?: { from: string; to: string } | null
}

/** Coded time per project, summed into day, week (7 days from the range start) or month buckets. */
export type SeriesResponse = {
  from: string
  to: string
  bucket: 'day' | 'week' | 'month'
  /** Start of every bucket. */
  buckets: string[]
  /** Busiest project first; `seconds` has one value per bucket. */
  projects: { project: string; seconds: number[] }[]
}

export type WrappedResponse = InsightsResponse & { year: number }

export type AITokens = {
  input: number
  cached_input: number
  output: number
  total: number
}

export type AILines = {
  ai_added: number
  ai_removed: number
  human_added: number
  human_removed: number
}

export type AICost = {
  input: number
  cached_input: number
  output: number
  total: number
  /** False when no price is configured for the model, in which case the figures are 0. */
  priced: boolean
}

export type AIModelStat = {
  model: string
  version: string
  lines: AILines
  tokens: AITokens
  cost: AICost
  prompt_count: number
  session_count: number
}

/** AI work of one agent (the tool that ran the models, e.g. Claude Code or Codex). */
export type AIAgentStat = {
  agent: string
  lines: AILines
  tokens: AITokens
  cost: AICost
  prompt_count: number
  session_count: number
}

export type AIDayStat = {
  date: string
  lines: AILines
  tokens: AITokens
  cost: AICost
  /** False when the day predates cache-token recording, making its cost an upper bound. */
  cache_tracked: boolean
}

export type AIProjectStat = {
  project: string
  lines: AILines
  tokens: AITokens
  cost: AICost
  prompt_count: number
  session_count: number
}

export type AIOverviewResponse = {
  from: string
  to: string
  totals: {
    lines: AILines
    tokens: AITokens
    cost: AICost
    prompt_count: number
    prompt_length_total: number
    session_count: number
    heartbeat_count: number
    unpriced_tokens: number
    tokens_tracked: AITokens
    cost_tracked: AICost
  }
  /** Includes the model "unknown" for AI work whose heartbeats named no model. */
  by_model: AIModelStat[]
  by_agent: AIAgentStat[]
  by_day: AIDayStat[]
  by_project: AIProjectStat[]
  ai_seconds: number
  human_seconds: number
  cached_tokens_since: string | null
  prices_configured: boolean
}

export type AIFile = {
  entity: string
  project: string
  ai_lines: number
  human_lines: number
  prompts: number
  heartbeats: number
}

export type AIFilesResponse = {
  items: AIFile[]
  limit: number
  truncated: boolean
}

/** model -> version -> price per million tokens. */
export type AIPriceTable = Record<
  string,
  Record<string, { input: number; cached_input: number; output: number }>
>

export type AIPricesResponse = {
  prices: AIPriceTable
  defaults: AIPriceTable
  customized: boolean
}

export type GoalPeriodName = 'day' | 'week'
export type GoalDirection = 'at_least' | 'at_most'
export type GoalScope = '' | 'project' | 'language' | 'label' | 'category'
export type GoalState = 'reached' | 'missed' | 'open' | 'off'

export type GoalInput = {
  title: string
  period: GoalPeriodName
  target_seconds: number
  direction: GoalDirection
  scope_type: GoalScope
  scope_value: string
  /** Bit set over Date.getDay(): bit 0 is Sunday. */
  weekdays: number
}

export type Goal = GoalInput & {
  id: number
  progress: {
    current_seconds: number
    /** For an "at most" goal: still within the limit. */
    reached: boolean
    applies_now: boolean
    streak: number
    history: { from: string; seconds: number; state: GoalState }[]
  }
}

/** How one daily goal went on one calendar day; goals that do not apply are left out. */
export type CalendarDayGoal = {
  id: number
  seconds: number
  state: Exclude<GoalState, 'off'>
}

export type CalendarDay = {
  /** Midnight in the user's time zone; the first ten characters are the day. */
  date: string
  seconds: number
  projects: SummaryItem[]
  goals: CalendarDayGoal[]
}

export type CalendarResponse = {
  from: string
  to: string
  first_data: string
  /** One summary over the whole range - the dashboard's figure, not the sum of the days. */
  total_seconds: number
  /** The daily goals the days refer to by id. */
  goals: (GoalInput & { id: number })[]
  /** Up to today at the latest - days that have not happened yet are not reported. */
  days: CalendarDay[]
}

/** One working session: durations of any project with gaps below the heartbeat timeout. */
export type WorkSession = {
  start: string
  end: string
  /** Time worked, which can be less than end - start. */
  seconds: number
  /** Main project first. */
  projects: { name: string; seconds: number }[]
  /** Empty when the plugin sent none. */
  language: string
  branch: string
  ai_lines_added: number
  human_lines_added: number
  prompts: number
}

export type SessionDay = {
  /** YYYY-MM-DD in the user's time zone. */
  date: string
  /** Sessions that started on this day. */
  sessions: number
  seconds: number
  switches: number
}

export type SessionsResponse = {
  from: string
  to: string
  timeout_seconds: number
  switch_window_seconds: number
  total_sessions: number
  total_seconds: number
  total_switches: number
  total_prompts: number
  /** Prompts of the range that lie in no session. */
  prompts_outside: number
  /** Newest first; only this list is paged. */
  items: WorkSession[]
  page: number
  page_size: number
  has_more: boolean
  longest: WorkSession[]
  /** Only days with time or sessions, oldest first. */
  days: SessionDay[]
  /** Seconds per [weekday][hour]; weekday 0 is Sunday. */
  heatmap: number[][]
}

export type GitHubStatus = 'ok' | 'token_invalid' | 'token_unreadable'

export type GitHubRepo = {
  id: number
  github_id: number
  full_name: string
  default_branch: string
  private: boolean
  /** Project override; empty means the project with the repo's name. */
  project: string
  effective_project: string
  last_sync_at: string | null
  last_error: string
}

/** The GitHub connection as Settings shows it. Never carries the token. */
export type GitHubState = {
  enabled: boolean
  /** Why the feature is off: the secrets key is "missing" or "invalid". */
  disabled_reason: '' | 'missing' | 'invalid'
  connected: boolean
  login: string
  status: GitHubStatus | ''
  last_sync_at: string | null
  last_error: string
  paused_until: string | null
  repos: GitHubRepo[]
}

export type GitHubRemoteRepo = {
  github_id: number
  full_name: string
  default_branch: string
  private: boolean
  archived: boolean
  pushed_at: string
}

export type GitHubCommit = {
  sha: string
  repo: string
  project: string
  message: string
  committed_at: string
  additions: number | null
  deletions: number | null
  /** Coding time on the project since the previous commit. */
  seconds: number
  /** The previous commit is older than 30 days or missing; the time counts 30 days back. */
  capped: boolean
}

export type GitHubPullRequest = {
  repo: string
  number: number
  title: string
  state: 'open' | 'merged' | 'closed'
  draft: boolean
  opened_at: string
  merged_at: string | null
  closed_at: string | null
  merge_seconds: number | null
}

export type GitHubProjectTime = {
  project: string
  seconds: number
  last_commit_at?: string
}

export type GitHubStats = {
  connected: boolean
  repo_count: number
  from: string
  to: string
  totals: {
    commits: number
    additions: number
    deletions: number
    commits_with_lines: number
    pull_requests_opened: number
    pull_requests_merged: number
    pull_requests_closed: number
    pull_requests_open: number
    median_merge_seconds: number | null
    coded_seconds: number
    linked_seconds: number
    uncommitted_seconds: number
    seconds_per_commit: number | null
  }
  daily: { date: string; commits: number; seconds: number; linked_seconds: number }[]
  commits: GitHubCommit[]
  pull_requests: GitHubPullRequest[]
  uncommitted: GitHubProjectTime[]
  unlinked: GitHubProjectTime[]
}

export type ShareableKind =
  | 'profile'
  | 'activity'
  | 'languages'
  | 'projects'
  | 'weekly'
  | 'ai'
  | 'json'
  | 'badge'
  | 'shields'
  | 'readme_stats'

export type ShareableFormat = 'html' | 'svg' | 'json'
export type ShareableAIFigure = 'share' | 'lines' | 'prompts' | 'sessions' | 'tokens' | 'cost'

export type ShareableConfig = {
  name: string
  title: string
  interval: string
  theme: 'dark' | 'light'
  lang: 'en' | 'de'
  projects: string[]
  languages: string[]
  show_projects: boolean
  show_languages: boolean
  show_activity: boolean
  limit: number
  ai_figures: ShareableAIFigure[]
  label: string
  color: string
}

export type Shareable = {
  id: number
  kind: ShareableKind
  format: ShareableFormat
  enabled: boolean
  config: ShareableConfig
  created_at: string
  last_used_at: string | null
}

export type ShareablesResponse = {
  public_api: boolean
  items: Shareable[]
}

/** The only response that carries a token: after creating or regenerating. */
export type ShareableTokenResponse = {
  item: Shareable
  token: string
  /** Public path below the instance's public url, e.g. "/s/{token}.svg". */
  path: string
}
