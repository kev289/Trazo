import { useTranslation } from 'react-i18next'
import { useCurrentSite } from '@/features/sites/currentSite'
import { usePopover } from '@/hooks/usePopover'
import { CheckIcon, ChevronIcon, PinIcon } from '@/components/ui/Icons'
import { cx } from '@/lib/ui'

// SiteSelector, at the top right: which site the screens show. An admin opens
// it and picks a site or "all sites"; an operator only sees their own site.
// allowAll: false in the kiosk, which always works at one site.
// A pill with a pin, the site's name and, for an admin, a chevron. The menu
// hangs below it, on the right.
const pill =
  'inline-flex min-h-control items-center whitespace-nowrap gap-2 rounded-full border bg-surface px-4 text-sm font-semibold text-fg [&_svg]:size-[18px]'
const menuClass =
  'absolute right-0 top-[calc(100%+8px)] z-30 grid min-w-[240px] animate-fade-in gap-0.5 rounded-lg border border-line bg-surface p-1.5 shadow-float'
const optionClass =
  'flex min-h-control w-full items-center justify-between gap-3 rounded-md px-3 text-left font-semibold text-fg hover:bg-hover [&_svg]:size-[18px]'

export function SiteSelector({ allowAll = true }: { allowAll?: boolean }) {
  const { t } = useTranslation()
  const current = useCurrentSite()
  const menu = usePopover<HTMLDivElement>()

  const label = current.site?.name ?? (allowAll ? t('site.all') : t('site.pick'))

  if (!current.canChange) {
    return (
      <span className={cx(pill, "border-line")} aria-label={t('site.current', { site: label })}>
        <PinIcon />
        <span>{label}</span>
      </span>
    )
  }

  const options: { id: string | null; name: string }[] = current.sites.map((s) => ({ id: s.id, name: s.name }))
  if (allowAll) options.push({ id: null, name: t('site.all') })

  return (
    <div className="relative" ref={menu.root}>
      <button
        ref={menu.trigger}
        type="button"
        className={cx(pill, "border-line hover:bg-hover")}
        aria-haspopup="menu"
        aria-expanded={menu.open}
        aria-label={t('site.change', { site: label })}
        onClick={menu.toggle}
      >
        <PinIcon />
        <span>{label}</span>
        <ChevronIcon />
      </button>
      {menu.open && (
        <div className={menuClass} role="menu" aria-label={t('site.label')}>
          {options.map((option) => {
            const checked = option.id === current.siteId
            return (
              <button
                key={option.id ?? 'all'}
                type="button"
                role="menuitemradio"
                aria-checked={checked}
                className={optionClass}
                onClick={() => {
                  current.setSite(option.id)
                  menu.close(true)
                }}
              >
                <span>{option.name}</span>
                {checked && <CheckIcon />}
              </button>
            )
          })}
        </div>
      )}
    </div>
  )
}
