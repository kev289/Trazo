import { useId } from 'react'
import { useTranslation } from 'react-i18next'
import { CloseIcon, KioskIcon, MoonIcon, MoreIcon, SunIcon } from '@/components/ui/Icons'
import { useMenu } from '@/hooks/useMenu'
import { useFullscreen } from '@/hooks/useFullscreen'
import { setTheme, useTheme } from '@/lib/theme'
import { ui } from '@/lib/ui'

const itemClass =
  'flex min-h-control w-full items-center gap-3 rounded-md px-3 text-left text-lg font-semibold text-fg hover:bg-hover focus-visible:bg-hover [&_svg]:size-6 [&_svg]:shrink-0'

// KioskMenu holds what is used now and then (theme, full screen, leaving the
// kiosk), behind a three-dot button, so only the site selector is in sight.
// After theme or full screen it calls onDone: the kiosk puts the focus back in
// the scan field, ready for the scanner.
export function KioskMenu({ onDone, onExit }: { onDone: () => void; onExit: () => void }) {
  const { t } = useTranslation()
  const menu = useMenu()
  const theme = useTheme()
  const fullscreen = useFullscreen()
  const menuId = useId()

  function run(action: () => void) {
    menu.close(true) // the button keeps the focus if there is no scan field
    action()
    onDone()
  }

  return (
    <div className="relative" ref={menu.root}>
      <button
        ref={menu.trigger}
        type="button"
        className={ui.iconButton}
        aria-haspopup="menu"
        aria-expanded={menu.open}
        aria-controls={menu.open ? menuId : undefined}
        aria-label={t('kiosk.options')}
        onClick={menu.toggle}
        onKeyDown={menu.onTriggerKeyDown}
      >
        <MoreIcon />
      </button>
      {menu.open && (
        <div
          ref={menu.list}
          id={menuId}
          role="menu"
          aria-label={t('kiosk.options')}
          className="absolute right-0 top-[calc(100%+8px)] z-30 grid w-max min-w-[260px] animate-fade-in gap-0.5 rounded-lg border border-line bg-surface p-1.5 shadow-float"
          onKeyDown={menu.onMenuKeyDown}
        >
          <button
            type="button"
            role="menuitem"
            tabIndex={-1}
            className={itemClass}
            onClick={() => run(() => setTheme(theme === 'dark' ? 'light' : 'dark'))}
          >
            {theme === 'dark' ? <SunIcon /> : <MoonIcon />}
            {theme === 'dark' ? t('theme.toLight') : t('theme.toDark')}
          </button>
          {fullscreen.supported && !fullscreen.active && (
            <button type="button" role="menuitem" tabIndex={-1} className={itemClass} onClick={() => run(() => void fullscreen.enter())}>
              <KioskIcon />
              {t('kiosk.fullscreen')}
            </button>
          )}
          <button type="button" role="menuitem" tabIndex={-1} className={itemClass} onClick={onExit}>
            <CloseIcon />
            {t('kiosk.exit')}
          </button>
        </div>
      )}
    </div>
  )
}
