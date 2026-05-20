/* eslint-disable react-refresh/only-export-components */
import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useState,
  type ReactNode,
} from 'react'
import type { AppLocale } from '../types'
import {
  defaultLocale,
  normalizeLocale,
  translate,
  type MessageKey,
} from './catalog'

interface I18nContextValue {
  locale: AppLocale
  setLocale: (locale: AppLocale) => void
  t: (key: MessageKey, params?: Record<string, string | number>) => string
}

const localeStorageKey = 'discord-manager-ui-locale-v1'

const I18nContext = createContext<I18nContextValue | undefined>(undefined)

function readStoredLocale(): AppLocale {
  if (typeof window === 'undefined') {
    return defaultLocale
  }

  return normalizeLocale(window.localStorage.getItem(localeStorageKey))
}

export function I18nProvider({ children }: { children: ReactNode }) {
  const [locale, setLocaleState] = useState<AppLocale>(() => readStoredLocale())

  const setLocale = useCallback((next: AppLocale) => {
    const normalized = normalizeLocale(next)
    setLocaleState(normalized)
    if (typeof window !== 'undefined') {
      window.localStorage.setItem(localeStorageKey, normalized)
    }
  }, [])

  const value = useMemo<I18nContextValue>(
    () => ({
      locale,
      setLocale,
      t: (key, params) => translate(locale, key, params),
    }),
    [locale, setLocale],
  )

  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>
}

export function useI18n(): I18nContextValue {
  const value = useContext(I18nContext)
  if (!value) {
    throw new Error('useI18n must be used within I18nProvider.')
  }
  return value
}
