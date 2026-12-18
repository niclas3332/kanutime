import { createBrowserRouter, Navigate } from 'react-router'

import { serverConfig } from '@/lib/bootstrap'
import { Layout } from './Layout'
import { SummaryPage } from '@/pages/Summary'
import { ProjectsPage } from '@/pages/Projects'
import { ProjectDetailPage } from '@/pages/ProjectDetail'
import { LeaderboardPage } from '@/pages/Leaderboard'
import { SettingsPage } from '@/pages/Settings'
import { InsightsPage } from '@/pages/Insights'
import { WrappedPage } from '@/pages/Wrapped'
import { AiOverviewPage } from '@/pages/AiOverview'
import { GoalsPage } from '@/pages/Goals'
import { CalendarPage } from '@/pages/Calendar'
import { SessionsPage } from '@/pages/Sessions'
import { GitHubPage } from '@/pages/GitHub'
import { ShareablesPage } from '@/pages/Shareables'

export const router = createBrowserRouter(
  [
    {
      element: <Layout />,
      children: [
        { index: true, element: <Navigate to="/summary" replace /> },
        { path: 'summary', element: <SummaryPage /> },
        { path: 'projects', element: <ProjectsPage /> },
        // Covered by the server's /projects mount, which serves everything below it.
        { path: 'projects/:project', element: <ProjectDetailPage /> },
        { path: 'leaderboard', element: <LeaderboardPage /> },
        { path: 'settings', element: <SettingsPage /> },
        { path: 'insights', element: <InsightsPage /> },
        { path: 'wrapped', element: <WrappedPage /> },
        { path: 'ai', element: <AiOverviewPage /> },
        { path: 'goals', element: <GoalsPage /> },
        { path: 'calendar', element: <CalendarPage /> },
        { path: 'sessions', element: <SessionsPage /> },
        { path: 'github', element: <GitHubPage /> },
        { path: 'shareables', element: <ShareablesPage /> },
      ],
    },
  ],
  {
    // The server owns the mount point. Since the cutover it is the deployment's base
    // path itself ("" or e.g. "/wakapi"); old /app/... urls redirect on the server.
    basename: serverConfig.appBase || '/',
  },
)
