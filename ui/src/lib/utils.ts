import { clsx, type ClassValue } from 'clsx'
import { twMerge } from 'tailwind-merge'
import { locale, t } from './i18n'

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

const units: [Intl.RelativeTimeFormatUnit, number][] = [
  ['year', 365 * 24 * 3600],
  ['month', 30 * 24 * 3600],
  ['week', 7 * 24 * 3600],
  ['day', 24 * 3600],
  ['hour', 3600],
  ['minute', 60],
]
const rtf = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' })

/** "3 weeks ago". Weeks are kept up to two years, as the portal does. */
export function timeAgo(iso?: string): string {
  if (!iso) return '—'
  const secs = (Date.parse(iso) - Date.now()) / 1000
  const abs = Math.abs(secs)
  for (const [unit, size] of units) {
    if (unit === 'year' || unit === 'month') {
      if (abs < 2 * 365 * 24 * 3600) continue
    }
    if (abs >= size) return rtf.format(Math.round(secs / size), unit)
  }
  return t('time.justNow')
}

export function fullDate(iso?: string): string {
  if (!iso) return ''
  return new Date(iso).toLocaleString(locale, { dateStyle: 'medium', timeStyle: 'medium' })
}

export function formatNumber(n?: string | number): string {
  return Number(n ?? 0).toLocaleString(locale)
}

export function formatBytes(n?: string | number): string {
  const v = Number(n ?? 0)
  if (!v) return '0 B'
  const k = 1000
  const sizes = ['B', 'KB', 'MB', 'GB', 'TB']
  const i = Math.min(Math.floor(Math.log(v) / Math.log(k)), sizes.length - 1)
  return `${(v / k ** i).toLocaleString(locale, { maximumFractionDigits: 2 })} ${sizes[i]}`
}
