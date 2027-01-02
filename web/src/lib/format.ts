import { currentLanguage } from '@/i18n'

// Number format for each language: 1500.5 is "1.500,5" in Colombia and
// "1,500.5" in English.
const LOCALES = { es: 'es-CO', en: 'en-US' } as const

// formatNumber shows a number in the format of the active language.
export function formatNumber(n: number) {
  return n.toLocaleString(LOCALES[currentLanguage()], { maximumFractionDigits: 3 })
}

// formatMoney shows an amount in its currency ("$ 23.800" for COP in Spanish).
// A currency code the browser does not know is shown after the number.
export function formatMoney(amount: number, currency: string) {
  try {
    return amount.toLocaleString(LOCALES[currentLanguage()], { style: 'currency', currency, maximumFractionDigits: 2 })
  } catch {
    return `${formatNumber(amount)} ${currency}`
  }
}

// formatDate shows a calendar date ("15 dic 2026"). The API sends it as
// midnight UTC, so it is read in UTC to never move to the day before.
export function formatDate(iso: string) {
  return new Date(iso).toLocaleDateString(LOCALES[currentLanguage()], { dateStyle: 'medium', timeZone: 'UTC' })
}

// formatDateTime shows a date and time ("31 dic 2026, 10:20 a. m.") in the
// active language and the browser's time zone.
export function formatDateTime(iso: string) {
  return new Date(iso).toLocaleString(LOCALES[currentLanguage()], { dateStyle: 'medium', timeStyle: 'short' })
}
