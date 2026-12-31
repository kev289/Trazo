// i18n setup: every text the user sees goes through here.
//
// Components use the useTranslation hook from react-i18next:
//
//	const { t } = useTranslation()
//	<h1>{t('products.title')}</h1>
//
// Spanish is the default language (the first customers speak Spanish). The
// user's choice is saved in localStorage so it survives a reload.
import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import { en } from '@/i18n/locales/en'
import { es } from '@/i18n/locales/es'

export const LANGUAGES = ['es', 'en'] as const
export type Language = (typeof LANGUAGES)[number]

const DEFAULT_LANGUAGE: Language = 'es'
const STORAGE_KEY = 'trazo.language'

function isLanguage(value: unknown): value is Language {
  return LANGUAGES.includes(value as Language)
}

// savedLanguage reads the choice from an earlier visit, if there is one.
function savedLanguage(): Language {
  try {
    const saved = localStorage.getItem(STORAGE_KEY)
    return isLanguage(saved) ? saved : DEFAULT_LANGUAGE
  } catch {
    return DEFAULT_LANGUAGE // without localStorage (strict private mode)
  }
}

i18n.use(initReactI18next).init({
  resources: {
    es: { translation: es },
    en: { translation: en },
  },
  lng: savedLanguage(),
  fallbackLng: DEFAULT_LANGUAGE,
  // React already escapes what it renders, so i18next does not need to.
  interpolation: { escapeValue: false },
})

// Keep <html lang="..."> in step with the language, for screen readers and
// the browser's spell checker.
document.documentElement.lang = i18n.language
i18n.on('languageChanged', (lng) => {
  document.documentElement.lang = lng
})

// setLanguage changes the language of the whole app and remembers it.
export function setLanguage(lng: Language) {
  void i18n.changeLanguage(lng)
  try {
    localStorage.setItem(STORAGE_KEY, lng)
  } catch {
    // without localStorage the choice lasts until the page reloads
  }
}

// currentLanguage is the active language, always one of LANGUAGES.
export function currentLanguage(): Language {
  return isLanguage(i18n.resolvedLanguage) ? i18n.resolvedLanguage : DEFAULT_LANGUAGE
}

export default i18n
