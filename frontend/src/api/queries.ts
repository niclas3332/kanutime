import { useQuery } from '@tanstack/react-query'

import { ApiError, request } from './client'
import { normalizeSummaryResponse } from './normalize'
import type {
  AIFilesResponse,
  AIOverviewResponse,
  BlocksResponse,
  CalendarResponse,
  Goal,
  BootstrapResponse,
  GitHubRemoteRepo,
  GitHubState,
  GitHubStats,
  HourlyResponse,
  InsightsResponse,
  LeaderboardResponse,
  Paged,
  ProjectItem,
  SessionsResponse,
  SeriesResponse,
  ShareablesResponse,
  SummaryResponse,
  TimelineResponse,
  WrappedResponse,
} from './types'

/**
 * The signed-in user changes rarely; settings mutations invalidate this key.
 * `null` means a guest: only the public leaderboard is served to guests, every other
 * page is redirected to the login page by the server before the app loads.
 */
export function useBootstrap() {
  return useQuery({
    queryKey: ['bootstrap'],
    queryFn: async (): Promise<BootstrapResponse | null> => {
      try {
        return await request<BootstrapResponse>('/bootstrap', { redirectOnUnauthorized: false })
      } catch (error) {
        if (error instanceof ApiError && error.status === 401) return null
        throw error
      }
    },
    staleTime: Infinity,
  })
}

export function useSummary(params: Record<string, string>, enabled = true) {
  return useQuery({
    queryKey: ['summary', params],
    enabled,
    queryFn: async ({ signal }) =>
      normalizeSummaryResponse(await request<SummaryResponse>('/summary', { params, signal })),
  })
}

export function useTimeline(params: Record<string, string>) {
  return useQuery({
    queryKey: ['timeline', params],
    queryFn: async ({ signal }) => {
      const data = await request<TimelineResponse>('/summary/timeline', { params, signal })
      return { ...data, items: data.items ?? [] }
    },
  })
}

export function useHourly(params: Record<string, string>, enabled = true) {
  return useQuery({
    queryKey: ['hourly', params],
    enabled,
    queryFn: async ({ signal }) => {
      const data = await request<HourlyResponse>('/summary/hourly', { params, signal })
      return { ...data, items: (data.items ?? []).map((p) => ({ ...p, items: p.items ?? [] })) }
    },
  })
}

export function useBlocks(params: Record<string, string>, enabled = true) {
  return useQuery({
    queryKey: ['blocks', params],
    enabled,
    queryFn: async ({ signal }) => {
      const data = await request<BlocksResponse>('/summary/blocks', { params, signal })
      return { ...data, blocks: data.blocks ?? [] }
    },
  })
}

export function useSeries(params: Record<string, string>, enabled = true) {
  return useQuery({
    queryKey: ['series', params],
    enabled,
    queryFn: async ({ signal }) => {
      const data = await request<SeriesResponse>('/summary/series', { params, signal })
      return { ...data, buckets: data.buckets ?? [], projects: data.projects ?? [] }
    },
  })
}

export function useProjects(page: number, pageSize: number, query: string) {
  return useQuery({
    queryKey: ['projects', page, pageSize, query],
    queryFn: ({ signal }) =>
      request<Paged<ProjectItem>>('/projects', {
        // page and page_size must travel together: the server only honours a page
        // size when a page number is present too.
        params: { page: String(page), page_size: String(pageSize), ...(query ? { q: query } : {}) },
        signal,
      }),
    placeholderData: (previous) => previous,
  })
}

export function useInsights(params: Record<string, string>, enabled = true) {
  return useQuery({
    queryKey: ['insights', params],
    enabled,
    queryFn: async ({ signal }) => {
      const data = await request<InsightsResponse>('/insights', { params, signal })
      // Go marshals a nil slice as null, and an empty range has nothing in any of these.
      return {
        ...data,
        daily: data.daily ?? [],
        weekdays: data.weekdays ?? [],
        projects: data.projects ?? [],
        languages: data.languages ?? [],
        editors: data.editors ?? [],
        operating_systems: data.operating_systems ?? [],
        machines: data.machines ?? [],
        categories: data.categories ?? [],
      }
    },
  })
}

export function useWrappedYears() {
  return useQuery({
    queryKey: ['wrapped-years'],
    queryFn: async () => {
      const data = await request<{ years: number[] }>('/wrapped/years')
      return data.years ?? []
    },
    staleTime: 60 * 60 * 1000,
  })
}

export function useWrapped(year: number | undefined) {
  return useQuery({
    queryKey: ['wrapped', year],
    queryFn: async ({ signal }) => {
      const data = await request<WrappedResponse>(`/wrapped/${year}`, { signal })
      return { ...data, daily: data.daily ?? [], weekdays: data.weekdays ?? [] }
    },
    enabled: year !== undefined,
  })
}

export function useAIOverview(params: Record<string, string>, enabled = true) {
  return useQuery({
    queryKey: ['ai-overview', params],
    enabled,
    queryFn: async ({ signal }) => {
      const data = await request<AIOverviewResponse>('/ai/overview', { params, signal })
      return {
        ...data,
        by_model: data.by_model ?? [],
        by_day: data.by_day ?? [],
        by_project: data.by_project ?? [],
      }
    },
  })
}

export function useAIFiles(params: Record<string, string>, kind: 'ai' | 'human') {
  return useQuery({
    queryKey: ['ai-files', params, kind],
    queryFn: async ({ signal }) => {
      const data = await request<AIFilesResponse>('/ai/files', {
        params: { ...params, kind },
        signal,
      })
      return { ...data, items: data.items ?? [] }
    },
  })
}

export function useLeaderboard(by: string, key: string) {
  return useQuery({
    queryKey: ['leaderboard', by, key],
    queryFn: async ({ signal }) => {
      const data = await request<LeaderboardResponse>('/leaderboard', {
        params: { page: '1', page_size: '100', ...(by ? { by } : {}), ...(key ? { key } : {}) },
        signal,
      })
      // top_keys is nil unless an aggregation is active, and Go marshals nil as null.
      return { ...data, items: data.items ?? [], top_keys: data.top_keys ?? [] }
    },
  })
}

/** One month of the calendar: `from` and `to` are YYYY-MM-DD days, `to` exclusive. */
export function useCalendar(from: string, to: string) {
  return useQuery({
    queryKey: ['calendar', from, to],
    queryFn: async ({ signal }) => {
      const data = await request<CalendarResponse>('/calendar', { params: { from, to }, signal })
      return {
        ...data,
        goals: data.goals ?? [],
        days: (data.days ?? []).map((day) => ({ ...day, projects: day.projects ?? [], goals: day.goals ?? [] })),
      }
    },
    placeholderData: (previous) => previous,
  })
}

export function useSessions(params: Record<string, string>, page: number, pageSize: number) {
  return useQuery({
    queryKey: ['sessions', params, page, pageSize],
    queryFn: async ({ signal }) => {
      const data = await request<SessionsResponse>('/sessions', {
        // page and page_size travel together, see useProjects.
        params: { ...params, page: String(page), page_size: String(pageSize) },
        signal,
      })
      return {
        ...data,
        items: data.items ?? [],
        longest: data.longest ?? [],
        days: data.days ?? [],
        heatmap: data.heatmap ?? [],
      }
    },
    // Paging keeps the aggregates on screen instead of flashing the whole page.
    placeholderData: (previous, previousQuery) =>
      previousQuery && JSON.stringify(previousQuery.queryKey[1]) === JSON.stringify(params) ? previous : undefined,
  })
}

export function useGoals() {
  return useQuery({
    queryKey: ['goals'],
    queryFn: async ({ signal }) => {
      const data = await request<{ goals: Goal[] | null }>('/goals', { signal })
      return (data.goals ?? []).map((goal) => ({
        ...goal,
        progress: { ...goal.progress, history: goal.progress.history ?? [] },
      }))
    },
  })
}

export function useGitHub() {
  return useQuery({
    queryKey: ['github'],
    queryFn: async ({ signal }) => {
      const data = await request<GitHubState>('/github', { signal })
      return { ...data, repos: data.repos ?? [] }
    },
  })
}

/** Commits, pull requests and coding time of a range; only asks when GitHub is connected. */
export function useGitHubStats(params: Record<string, string>, enabled = true) {
  return useQuery({
    queryKey: ['github-stats', params],
    enabled,
    queryFn: async ({ signal }) => {
      const data = await request<GitHubStats>('/github/stats', { params, signal })
      return {
        ...data,
        daily: data.daily ?? [],
        commits: data.commits ?? [],
        pull_requests: data.pull_requests ?? [],
        uncommitted: data.uncommitted ?? [],
        unlinked: data.unlinked ?? [],
      }
    },
  })
}

/** The repos the connected token can see. Each call asks GitHub, so it is not refetched on focus. */
export function useGitHubAvailableRepos(enabled: boolean) {
  return useQuery({
    queryKey: ['github-available'],
    enabled,
    staleTime: 5 * 60 * 1000,
    refetchOnWindowFocus: false,
    retry: false,
    queryFn: async ({ signal }) => {
      const data = await request<{ repos: GitHubRemoteRepo[] | null }>('/github/available', { signal })
      return data.repos ?? []
    },
  })
}

export function useShareables() {
  return useQuery({
    queryKey: ['shareables'],
    queryFn: async ({ signal }) => {
      const data = await request<ShareablesResponse>('/shareables', { signal })
      return {
        ...data,
        items: (data.items ?? []).map((item) => ({
          ...item,
          config: {
            ...item.config,
            projects: item.config.projects ?? [],
            languages: item.config.languages ?? [],
            ai_figures: item.config.ai_figures ?? [],
          },
        })),
      }
    },
  })
}
