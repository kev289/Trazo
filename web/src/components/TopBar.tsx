import { useTranslation } from 'react-i18next'
import { LiveStatus } from '../features/live/LiveStatus'
import type { LiveStatus as Status } from '../features/live/useLiveUpdates'
import { currentLanguage, setLanguage } from '../i18n'
import { setTheme, useTheme } from '../lib/theme'
import { MoonIcon, SunIcon } from './Icons'
import { SiteSelector } from './SiteSelector'
import { UserMenu } from './UserMenu'
import { ui } from '../lib/ui'

// TopBar sits at the top right, beside the dock: the live connection sign,
// the language (ES / EN), the light / dark theme, the current site and the
// user menu.
export function TopBar({ live }: { live: Status }) {
  const { t } = useTranslation()
  const theme = useTheme()
  const language = currentLanguage()
  const other = language === 'es' ? 'en' : 'es'

  return (
    <div className="fixed right-[18px] top-[18px] z-[21] flex items-center gap-2 max-xl:static max-xl:justify-end max-xl:px-[18px] max-xl:pt-[18px] max-md:px-3 max-md:pt-3">
      <LiveStatus status={live} />
      <button
        type="button"
        className={ui.iconButton}
        lang={other}
        aria-label={t('language.switchTo', { language: t(`language.${other}`) })}
        onClick={() => setLanguage(other)}
      >
        {language.toUpperCase()}
      </button>
      <button
        type="button"
        className={ui.iconButton}
        aria-label={theme === 'dark' ? t('theme.toLight') : t('theme.toDark')}
        onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')}
      >
        {theme === 'dark' ? <SunIcon /> : <MoonIcon />}
      </button>
      <SiteSelector />
      <UserMenu />
    </div>
  )
}
