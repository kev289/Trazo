import { useTranslation } from 'react-i18next'
import { currentLanguage, setLanguage } from '@/i18n'
import { setTheme, useTheme } from '@/lib/theme'
import { MoonIcon, SunIcon } from '@/components/ui/Icons'
import { SiteSelector } from '@/features/sites/components/SiteSelector'
import { UserMenu } from './UserMenu'
import { cx, ui } from '@/lib/ui'

// TopBar holds the current site on the left, and the language (ES / EN), the
// light / dark theme and the user menu on the right. On a wide screen they sit
// in the top corners, at both sides of the dock. Where they do not fit beside
// it, they are one row: under the dock, or first on a phone.
const corner = 'flex items-center gap-2 xl:fixed xl:top-[23px] xl:z-10'

export function TopBar() {
  const { t } = useTranslation()
  const theme = useTheme()
  const language = currentLanguage()
  const other = language === 'es' ? 'en' : 'es'

  return (
    <div className="relative z-10 mx-auto flex max-w-[1200px] items-center justify-between gap-2 px-8 pt-[96px] max-md:px-4 max-md:pt-3 xl:contents">
      <div className={cx(corner, 'min-w-0 xl:left-[18px]')}>
        <SiteSelector align="left" />
      </div>
      <div className={cx(corner, 'shrink-0 xl:right-[18px]')}>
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
        <UserMenu />
      </div>
    </div>
  )
}
