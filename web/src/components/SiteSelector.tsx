import { useTranslation } from 'react-i18next'
import { useCurrentSite } from '../features/sites/currentSite'
import { usePopover } from '../lib/usePopover'
import { CheckIcon, ChevronIcon, PinIcon } from './Icons'

// SiteSelector, at the top right: which site the screens show. An admin opens
// it and picks a site or "all sites"; an operator only sees their own site.
// allowAll: false in the kiosk, which always works at one site.
export function SiteSelector({ allowAll = true }: { allowAll?: boolean }) {
  const { t } = useTranslation()
  const current = useCurrentSite()
  const menu = usePopover<HTMLDivElement>()

  const label = current.site?.name ?? (allowAll ? t('site.all') : t('site.pick'))

  if (!current.canChange) {
    return (
      <span className="site-select site-select--fixed" aria-label={t('site.current', { site: label })}>
        <PinIcon />
        <span>{label}</span>
      </span>
    )
  }

  const options: { id: string | null; name: string }[] = current.sites.map((s) => ({ id: s.id, name: s.name }))
  if (allowAll) options.push({ id: null, name: t('site.all') })

  return (
    <div className="site-select" ref={menu.root}>
      <button
        ref={menu.trigger}
        type="button"
        className="site-select__button"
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
        <div className="site-select__menu" role="menu" aria-label={t('site.label')}>
          {options.map((option) => {
            const checked = option.id === current.siteId
            return (
              <button
                key={option.id ?? 'all'}
                type="button"
                role="menuitemradio"
                aria-checked={checked}
                className="site-select__option"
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
