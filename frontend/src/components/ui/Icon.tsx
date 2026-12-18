/**
 * Line icons of the KanuTime sidebar, drawn on a 24px grid with a 1.9px stroke
 * (approved mockup H). Inline so they inherit currentColor and need no request.
 */
const PATHS = {
  dashboard: <path d="M3 11l9-8 9 8v10H3z" />,
  projects: <path d="M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z" />,
  insights: <path d="M4 20V10M10 20V4M16 20v-7M22 20H2" />,
  leaderboard: <path d="M8 21h8M12 17v4M7 4h10v5a5 5 0 01-10 0z" />,
  ai: <path d="M12 2l2.5 7.5L22 12l-7.5 2.5L12 22l-2.5-7.5L2 12l7.5-2.5z" />,
  wrapped: <path d="M20 12v9H4v-9M2 7h20v5H2zM12 22V7" />,
  settings: (
    <>
      <circle cx="12" cy="12" r="3" />
      <path d="M19 12a7 7 0 00-.1-1.2l2-1.6-2-3.4-2.4 1a7 7 0 00-2-1.2L14 3h-4l-.5 2.6a7 7 0 00-2 1.2l-2.4-1-2 3.4 2 1.6A7 7 0 005 12c0 .4 0 .8.1 1.2l-2 1.6 2 3.4 2.4-1a7 7 0 002 1.2L10 21h4l.5-2.6a7 7 0 002-1.2l2.4 1 2-3.4-2-1.6c.1-.4.1-.8.1-1.2z" />
    </>
  ),
  goals: (
    <>
      <circle cx="12" cy="12" r="9" />
      <circle cx="12" cy="12" r="5" />
      <circle cx="12" cy="12" r="1" />
    </>
  ),
  calendar: <path d="M3 5h18v16H3zM3 10h18M8 2v5M16 2v5" />,
  language: <path d="M8 6l-6 6 6 6M16 6l6 6-6 6" />,
  search: (
    <>
      <circle cx="11" cy="11" r="7" />
      <path d="M21 21l-5-5" />
    </>
  ),
  sessions: <path d="M4 6h16M4 12h10M4 18h13" />,
  // A commit graph: two branches joining, not GitHub's logo.
  github: (
    <>
      <circle cx="6" cy="5" r="2" />
      <circle cx="6" cy="19" r="2" />
      <circle cx="18" cy="7" r="2" />
      <path d="M6 7v10M18 9c0 5-6 4-11.2 8.6" />
    </>
  ),
  share: (
    <>
      <circle cx="18" cy="5" r="3" />
      <circle cx="6" cy="12" r="3" />
      <circle cx="18" cy="19" r="3" />
      <path d="M8.6 13.5l6.8 4M15.4 6.5l-6.8 4" />
    </>
  ),
  setup: <path d="M9 2v6M15 2v6M6 8h12v4a6 6 0 01-12 0zM12 18v4" />,
  docs: <path d="M4 4h11l5 5v11H4zM15 4v5h5M8 13h8M8 17h5" />,
  chevronLeft: <path d="M15 4l-8 8 8 8" />,
  chevronRight: <path d="M9 4l8 8-8 8" />,
  menu: <path d="M4 6h16M4 12h16M4 18h16" />,
} as const

export type IconName = keyof typeof PATHS

export function Icon({ name, className = 'h-4 w-4' }: { name: IconName; className?: string }) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.9}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
      aria-hidden="true"
    >
      {PATHS[name]}
    </svg>
  )
}

/** The KanuTime mark: a canoe with a paddle on a wave ("waka" is Māori for canoe). */
export function CanoeLogo({ className = 'h-6 w-6' }: { className?: string }) {
  return (
    <svg viewBox="0 0 56 56" className={className} aria-hidden="true">
      <path d="M5 24h46l-8 12H13z" fill="#ffc53d" />
      <path d="M34 6l-9 28" stroke="#a98bff" strokeWidth="5" strokeLinecap="round" />
      <path d="M6 46q6-5 11 0t11 0 11 0 11 0" fill="none" stroke="#4fc3ff" strokeWidth="4" strokeLinecap="round" />
    </svg>
  )
}
