import { useId } from 'react'
import { useTranslation } from 'react-i18next'
import { ChevronIcon, UserIcon } from '@/components/ui/Icons'
import { useUserMenu } from './useUserMenu'
import { ui } from '@/lib/ui'

// UserMenu, in the top bar: who is signed in (name and role) and sign out.
// On a phone, and on a screen with little room beside the dock, the button
// keeps only the icon; the menu still shows who it is.
export function UserMenu() {
  const { t } = useTranslation()
  const { user, popover, signOut, pending } = useUserMenu()
  const panelId = useId()

  if (!user) return null

  const who = `${user.name} · ${t(`settings.roles.${user.role}`)}`

  return (
    <div className="relative" ref={popover.root}>
      <button
        ref={popover.trigger}
        type="button"
        className="inline-flex min-h-control min-w-control items-center justify-center gap-2 rounded-full border border-line bg-surface px-4 text-sm font-semibold text-fg hover:bg-hover max-md:px-0 xl:max-[80rem]:px-0 [&_svg]:size-[18px] [&_svg]:shrink-0"
        aria-expanded={popover.open}
        aria-controls={popover.open ? panelId : undefined}
        aria-label={t('userMenu.label', { who })}
        onClick={popover.toggle}
      >
        <UserIcon />
        <span className="max-w-[180px] truncate max-md:hidden xl:max-[80rem]:hidden min-[90rem]:max-w-[260px]">{who}</span>
        <span className="grid max-md:hidden xl:max-[80rem]:hidden">
          <ChevronIcon />
        </span>
      </button>
      {popover.open && (
        <div
          id={panelId}
          className="absolute right-0 top-[calc(100%+8px)] z-30 grid w-max min-w-[240px] max-w-[min(320px,calc(100vw-1.5rem))] animate-fade-in gap-3 rounded-lg border border-line bg-surface p-3 shadow-float"
        >
          <p className="m-0 break-words text-sm font-semibold">{who}</p>
          <button type="button" className={ui.button('default', 'normal', true)} onClick={signOut} disabled={pending}>
            {pending ? t('settings.loggingOut') : t('settings.logout')}
          </button>
        </div>
      )}
    </div>
  )
}
