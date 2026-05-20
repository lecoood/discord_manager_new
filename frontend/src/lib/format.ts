import type { AppLocale } from '../types'

function safeLocale(locale?: AppLocale): AppLocale {
  return locale === 'en-US' ? 'en-US' : 'zh-CN'
}

function dateTimeFormatter(locale?: AppLocale) {
  return new Intl.DateTimeFormat(safeLocale(locale), {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  })
}

export function formatNumber(value?: number | null, locale?: AppLocale): string {
  if (value === undefined || value === null || Number.isNaN(value)) {
    return '--'
  }

  return new Intl.NumberFormat(safeLocale(locale)).format(value)
}

export function formatDateTime(value?: string, locale?: AppLocale): string {
  if (!value) {
    return '--'
  }

  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }

  return dateTimeFormatter(locale).format(date)
}

export function formatFullDateTime(value?: string, locale?: AppLocale): string {
  if (!value) {
    return '--'
  }

  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }

  return date.toLocaleString(safeLocale(locale), {
    hour12: false,
  })
}

export function formatDurationFromMs(value?: number, locale?: AppLocale): string {
  if (!value || value <= 0) {
    return '--'
  }

  const totalSeconds = Math.floor(value / 1000)
  const minutes = Math.floor(totalSeconds / 60)
  const seconds = totalSeconds % 60

  if (minutes <= 0) {
    return safeLocale(locale) === 'zh-CN' ? `${seconds}秒` : `${seconds}s`
  }

  const hours = Math.floor(minutes / 60)
  const restMinutes = minutes % 60

  if (hours <= 0) {
    return safeLocale(locale) === 'zh-CN'
      ? `${minutes}分 ${seconds}秒`
      : `${minutes}m ${seconds}s`
  }

  return safeLocale(locale) === 'zh-CN'
    ? `${hours}小时 ${restMinutes}分`
    : `${hours}h ${restMinutes}m`
}

export function formatDurationBetween(
  startedAt?: string,
  endedAt?: string,
  locale?: AppLocale,
): string {
  if (!startedAt) {
    return '--'
  }

  const start = new Date(startedAt)
  const end = endedAt ? new Date(endedAt) : new Date()
  if (Number.isNaN(start.getTime()) || Number.isNaN(end.getTime())) {
    return '--'
  }

  return formatDurationFromMs(end.getTime() - start.getTime(), locale)
}

export function maskEmail(value?: string): string {
  if (!value || !value.includes('@')) {
    return '--'
  }

  const [name, domain] = value.split('@')
  if (name.length <= 2) {
    return `${name[0] ?? '*'}*@${domain}`
  }

  return `${name.slice(0, 2)}***@${domain}`
}

export function maskPhone(value?: string): string {
  if (!value) {
    return '--'
  }

  if (value.length <= 4) {
    return value
  }

  return `${value.slice(0, 3)}****${value.slice(-2)}`
}

export function formatRanges(value: Array<{ start: number; end: number }>): string {
  if (value.length === 0) {
    return '--'
  }

  return value.map((item) => `[${item.start}, ${item.end}]`).join(', ')
}

export function titleFromPhase(value?: string): string {
  if (!value) {
    return 'Not Started'
  }

  return value
    .split('_')
    .filter(Boolean)
    .map((part) => {
      if (/^\d+$/.test(part)) {
        return part
      }

      return part[0].toUpperCase() + part.slice(1)
    })
    .join(' ')
}
