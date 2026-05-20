import type { AppLocale } from '../types'
import { commonMessages } from './common'
import { pageMessages } from './pages'

type MessageValue = string | number

const zhCN = {
  ...commonMessages['zh-CN'],
  ...pageMessages['zh-CN'],
} as const

const enUS: Record<keyof typeof zhCN, string> = {
  ...commonMessages['en-US'],
  ...pageMessages['en-US'],
}

const catalogs = {
  'zh-CN': zhCN,
  'en-US': enUS,
} as const

export type MessageKey = keyof typeof zhCN

export const defaultLocale: AppLocale = 'zh-CN'

export function normalizeLocale(input?: string | null): AppLocale {
  return input === 'en-US' ? 'en-US' : defaultLocale
}

export function translate(
  locale: AppLocale,
  key: MessageKey,
  params?: Record<string, MessageValue>,
): string {
  const template = catalogs[normalizeLocale(locale)][key] ?? catalogs[defaultLocale][key]
  if (!params) {
    return template
  }

  return template.replace(/\{(\w+)\}/g, (_, token: string) => {
    const value = params[token]
    return value === undefined || value === null ? '' : String(value)
  })
}
