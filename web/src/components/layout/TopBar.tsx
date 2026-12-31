import { useTranslation } from 'react-i18next'
import { LiveStatus } from '@/features/live/components/LiveStatus'
import type { LiveStatus as Status } from '@/features/live/hooks/useLiveUpdates'
import { currentLanguage, setLanguage } from '@/i18n'
import { setTheme, useTheme } from '@/lib/theme'
import { MoonIcon, SunIcon } from '@/components/ui/Icons'
import { SiteSelector } from '@/features/sites/components/SiteSelector'
import { UserMenu } from './UserMenu'
import { ui } from '@/lib/ui'

// TopBar is a row under the dock, on the right (there is no room beside it): the live connection sign,
// the language (ES / EN), the light / dark theme, the current site and the
// user menu.
export function TopBar({ live }: { live: Status }) {
  const { t } = useTranslation()
  const theme = useTheme()
  const language = currentLanguage()
  const other = language === 'es' ? 'en' : 'es'

  return (
    <div className="relative z-10 mx-auto flex max-w-[1200px] flex-wrap items-center justify-end gap-2 px-8 pt-[96px] max-md:px-4 max-md:pt-3">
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
