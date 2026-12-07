import { useSyncExternalStore } from 'react'

import { de } from './de'
import { en, type MessageKey, type Messages } from './en'

export type Language = 'en' | 'de'
export type { MessageKey }

export const LANGUAGES: { value: Language; label: string }[] = [
  { value: 'en', label: 'English' },
  { value: 'de', label: 'Deutsch' },
]

const CATALOGUES: Record<Language, Messages> = { en, de }

/** Per browser on purpose: the server has no language field on the user (yet). */
const STORAGE_KEY = 'kanutime_language'

function browserLanguage(): Language {
  return navigator.languages?.some((tag) => tag.toLowerCase().startsWith('de')) ||
    navigator.language?.toLowerCase().startsWith('de')
    ? 'de'
    : 'en'
}

export function storedLanguage(): Language | null {
  const value = localStorage.getItem(STORAGE_KEY)
  return value === 'en' || value === 'de' ? value : null
}

let current: Language = storedLanguage() ?? browserLanguage()
const listeners = new Set<() => void>()
document.documentElement.lang = current

/** null goes back to the browser's language. */
export function setLanguage(language: Language | null): void {
  if (language) localStorage.setItem(STORAGE_KEY, language)
  else localStorage.removeItem(STORAGE_KEY)
  current = language ?? browserLanguage()
  document.documentElement.lang = current
  listeners.forEach((listener) => listener())
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

export function useLanguage(): Language {
  return useSyncExternalStore(subscribe, () => current)
}

export type Translate = (key: MessageKey, vars?: Record<string, string | number>) => string

/** `t('key', { n: 3 })` replaces `{n}` in the message. */
export function useT(): Translate {
  const language = useLanguage()
  return (key, vars) => {
    let message = CATALOGUES[language][key] ?? en[key]
    if (vars) {
      for (const [name, value] of Object.entries(vars)) message = message.replaceAll(`{${name}}`, String(value))
    }
    return message
  }
}
