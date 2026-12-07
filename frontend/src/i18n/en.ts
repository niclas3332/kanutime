/**
 * English messages. This file is the source of truth for the keys: de.ts must
 * provide every key, which the type checker enforces.
 */
export const en = {
  'nav.group.general': 'General',
  'nav.group.ai': 'AI',
  'nav.group.account': 'Account',
  'nav.dashboard': 'Dashboard',
  'nav.projects': 'Projects',
  'nav.insights': 'Insights',
  'nav.leaderboard': 'Leaderboard',
  'nav.ai': 'AI Overview',
  'nav.wrapped': 'Wrapped',
  'nav.settings': 'Settings',
  'nav.setup': 'Connect an editor',
  'nav.apiDocs': 'API docs',
  'nav.menu': 'Menu',
  'header.logout': 'Log out',

  'range.today': 'Today',
  'range.yesterday': 'Yesterday',
  'range.week': 'This Week',
  'range.month': 'This Month',
  'range.year': 'This Year',
  'range.last_7_days': 'Past 7 Days',
  'range.last_30_days': 'Past 30 Days',
  'range.last_6_months': 'Past 6 Months',
  'range.last_12_months': 'Past 12 Months',
  'range.any': 'All Time',
  'range.start': 'Start',
  'range.end': 'End',
  'range.apply': 'Apply range',
  'range.previous': 'Previous period',
  'range.next': 'Next period',

  'settings.language': 'Language',
  'settings.languageHint': 'Only changes this browser. Without a choice the browser language is used.',
  'settings.languageAuto': 'Browser default',
} as const

export type MessageKey = keyof typeof en
export type Messages = Record<MessageKey, string>
