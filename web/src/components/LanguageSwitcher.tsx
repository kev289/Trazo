import { useTranslation } from 'react-i18next'
import { LANGUAGES, currentLanguage, setLanguage, type Language } from '../i18n'
import { cx, ui } from '../lib/ui'

// LanguageSwitcher lets the person pick the app's language. It shows on the
// sign-in screens and in Settings.
//
// Each language is written in its own language ("Español", "English"), so
// someone who does not understand the current one can still find theirs.
export function LanguageSwitcher({ className }: { className?: string }) {
  const { t } = useTranslation()
  const active = currentLanguage()

  return (
    <div className={cx('flex gap-2', className)} role="group" aria-label={t('language.label')}>
      {LANGUAGES.map((lng: Language) => (
        <button
          key={lng}
          type="button"
          lang={lng}
          className={ui.chip}
          aria-pressed={lng === active}
          onClick={() => setLanguage(lng)}
        >
          {t(`language.${lng}`)}
        </button>
      ))}
    </div>
  )
}
