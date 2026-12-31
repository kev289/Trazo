import { currentLanguage } from '../i18n'

// Number format for each language: 1500.5 is "1.500,5" in Colombia and
// "1,500.5" in English.
const LOCALES = { es: 'es-CO', en: 'en-US' } as const

// formatNumber shows a number in the format of the active language.
export function formatNumber(n: number) {
  return n.toLocaleString(LOCALES[currentLanguage()], { maximumFractionDigits: 3 })
}
