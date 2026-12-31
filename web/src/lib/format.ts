import { currentLanguage } from '@/i18n'

// Number format for each language: 1500.5 is "1.500,5" in Colombia and
// "1,500.5" in English.
const LOCALES = { es: 'es-CO', en: 'en-US' } as const

// formatNumber shows a number in the format of the active language.
export function formatNumber(n: number) {
  return n.toLocaleString(LOCALES[currentLanguage()], { maximumFractionDigits: 3 })
}

// formatDateTime shows a date and time ("31 dic 2026, 10:20 a. m.") in the
// active language and the browser's time zone.
export function formatDateTime(iso: string) {
  return new Date(iso).toLocaleString(LOCALES[currentLanguage()], { dateStyle: 'medium', timeStyle: 'short' })
}

// formatTime shows only the time ("10:20 a. m.").
export function formatTime(iso: string) {
  return new Date(iso).toLocaleTimeString(LOCALES[currentLanguage()], { timeStyle: 'short' })
}
