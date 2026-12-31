import { useTranslation } from 'react-i18next'
import { LiveStatus } from '../features/live/LiveStatus'
import type { LiveStatus as Status } from '../features/live/useLiveUpdates'
import { currentLanguage, setLanguage } from '../i18n'
import { setTheme, useTheme } from '../lib/theme'
import { MoonIcon, SunIcon } from './Icons'
import { SiteSelector } from './SiteSelector'

// TopBar sits at the top right, beside the dock: the live connection sign,
// the language (ES / EN), the light / dark theme and the current site.
export function TopBar({ live }: { live: Status }) {
  const { t } = useTranslation()
  const theme = useTheme()
  const language = currentLanguage()
  const other = language === 'es' ? 'en' : 'es'

  return (
    <div className="topbar">
      <LiveStatus status={live} />
      <button
        type="button"
        className="icon-btn"
        lang={other}
        aria-label={t('language.switchTo', { language: t(`language.${other}`) })}
        onClick={() => setLanguage(other)}
      >
        {language.toUpperCase()}
      </button>
      <button
        type="button"
        className="icon-btn"
        aria-label={theme === 'dark' ? t('theme.toLight') : t('theme.toDark')}
        onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')}
      >
        {theme === 'dark' ? <SunIcon /> : <MoonIcon />}
      </button>
      <SiteSelector />
    </div>
  )
}
