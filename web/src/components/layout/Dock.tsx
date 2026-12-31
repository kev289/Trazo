import { useEffect, useRef, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, NavLink } from 'react-router'
import { Logo } from '@/components/ui/Logo'
import { AlertsIcon, HomeIcon, LabelsIcon, MovementsIcon, ProductsIcon, ScanIcon, SettingsIcon } from '@/components/ui/Icons'
import { useAlerts } from '@/features/alerts/api'
import { cx } from '@/lib/ui'

// Navigation dock, like the macOS Dock but on top and floating.
//
// The magnify effect: when the mouse moves over the dock, each icon measures
// how far it is from the mouse and grows from 42 to 68 px along a cosine curve
// (closer = bigger). Since its real width changes, its neighbors move aside on
// their own. It only happens with a mouse; touch screens get no effect.

const BASE = 42
const MAX = 68
const RADIUS = 120 // at this distance (px) from the mouse the icon stops growing

// badge: a count shown on the icon (the alerts nobody has seen yet).
type Item = { path: string; label: string; icon: ReactNode; badge?: number; ariaLabel?: string }

// sizeFor gives an icon's size according to its distance from the mouse.
//   distance 0      -> 68 px
//   distance 120+   -> 42 px
//   in between      -> cosine curve, which starts and ends smoothly
function sizeFor(distance: number) {
  if (distance >= RADIUS) return BASE
  const factor = (1 + Math.cos((Math.PI * distance) / RADIUS)) / 2
  return BASE + (MAX - BASE) * factor
}

// It floats at the top center. The bar always has the same size; when an icon
// grows, it sticks out below the bar (like the macOS Dock, but downward
// because this one sits on top). On phones it moves to the bottom and does
// not grow.
const dockClass = cx(
  'fixed left-1/2 top-3.5 z-20 flex h-[66px] -translate-x-1/2 items-start gap-1.5 rounded-xl border border-line bg-surface px-2.5 py-2 shadow-float',
  'max-md:inset-x-2 max-md:top-auto max-md:bottom-[calc(10px+env(safe-area-inset-bottom,0px))] max-md:h-[62px] max-md:translate-x-0 max-md:justify-around max-md:gap-0.5 max-md:px-1 max-md:py-1.5',
)
const divider = 'mx-[3px] mt-1.5 h-9 w-px flex-none bg-line max-md:hidden'
// --size is changed by the magnify effect below. The current section
// (aria-current, set by NavLink) gets a teal dot under it.
const itemClass = cx(
  'group relative grid size-(--size) flex-none place-items-center rounded-[14px] bg-transparent text-fg no-underline [--size:48px]',
  'transition-[width,height] duration-[120ms] ease-out hover:bg-hover hover:text-fg',
  "aria-[current=page]:after:absolute aria-[current=page]:after:-bottom-1.5 aria-[current=page]:after:left-1/2 aria-[current=page]:after:-ml-[3px] aria-[current=page]:after:size-1.5 aria-[current=page]:after:rounded-full aria-[current=page]:after:bg-accent aria-[current=page]:after:content-['']",
  'max-md:w-auto max-md:min-w-11 max-md:max-w-14 max-md:flex-[1_1_0] max-md:[--size:44px]!',
)
// Count on an icon (alerts nobody has seen yet).
const badgeClass =
  'absolute -right-1 -top-1 h-[22px] min-w-[22px] rounded-full border-2 border-surface bg-fg px-[5px] text-center text-[0.75rem] font-bold leading-[18px] text-bg'
// Section name: it shows on mouse hover or with keyboard focus.
const labelClass = cx(
  'pointer-events-none absolute left-1/2 top-[calc(100%+14px)] -translate-x-1/2 whitespace-nowrap rounded-sm bg-fg px-2.5 py-1 text-xs font-semibold text-bg opacity-0',
  'transition-opacity duration-150 group-hover:opacity-100 group-focus-visible:opacity-100 max-md:hidden',
)

export function Dock() {
  const { t } = useTranslation()
  const dock = useRef<HTMLElement>(null)
  const frame = useRef(0)
  const unseen = useAlerts().data?.unacknowledged ?? 0

  // The labels come from i18n, so the list is built on each render: when the
  // language changes, the dock shows the new names.
  const main: Item[] = [
    { path: '/home', label: t('nav.home'), icon: <HomeIcon /> },
    { path: '/products', label: t('nav.products'), icon: <ProductsIcon /> },
    { path: '/movements', label: t('nav.movements'), icon: <MovementsIcon /> },
    { path: '/scan', label: t('nav.scan'), icon: <ScanIcon /> },
    { path: '/labels', label: t('nav.labels'), icon: <LabelsIcon /> },
    {
      path: '/alerts',
      label: t('nav.alerts'),
      icon: <AlertsIcon />,
      badge: unseen,
      ariaLabel: unseen > 0 ? t('nav.alertsWithCount', { count: unseen }) : undefined,
    },
  ]
  const settings: Item = { path: '/settings', label: t('nav.settings'), icon: <SettingsIcon /> }

  useEffect(() => {
    const el = dock.current
    if (!el) return
    // Only with a real mouse (not on a phone or touch tablet).
    const hasMouse = window.matchMedia('(hover: hover) and (pointer: fine)')
    const reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)')

    function update(x: number | null) {
      // The size is changed straight in the DOM (CSS variable --size) instead
      // of keeping React state: that way the component is not re-rendered on
      // every mouse move.
      for (const item of el!.querySelectorAll<HTMLElement>('[data-magnify]')) {
        if (x === null) {
          item.style.removeProperty('--size')
          continue
        }
        const box = item.getBoundingClientRect()
        const center = box.left + box.width / 2
        item.style.setProperty('--size', `${sizeFor(Math.abs(x - center))}px`)
      }
    }

    function onMove(e: MouseEvent) {
      if (!hasMouse.matches || reduceMotion.matches) return
      cancelAnimationFrame(frame.current)
      // requestAnimationFrame: at most one calculation per screen frame.
      frame.current = requestAnimationFrame(() => update(e.clientX))
    }
    function onLeave() {
      cancelAnimationFrame(frame.current)
      update(null)
    }

    el.addEventListener('mousemove', onMove)
    el.addEventListener('mouseleave', onLeave)
    return () => {
      el.removeEventListener('mousemove', onMove)
      el.removeEventListener('mouseleave', onLeave)
      cancelAnimationFrame(frame.current)
    }
  }, [])

  return (
    <nav ref={dock} className={dockClass} aria-label={t('nav.label')}>
      {/* The logo does not grow: it is the brand, not one more button. */}
      <Link to="/home" className="size-12 flex-none rounded-md max-md:hidden [&_svg]:block [&_svg]:size-full" aria-label={t('nav.logoHome')}>
        <Logo variant="icon" />
      </Link>
      <span className={divider} aria-hidden="true" />
      {main.map((item) => (
        <DockItem key={item.path} item={item} />
      ))}
      <span className={divider} aria-hidden="true" />
      <DockItem item={settings} />
    </nav>
  )
}

function DockItem({ item }: { item: Item }) {
  return (
    // NavLink puts the "active" class on the current section (teal dot).
    <NavLink to={item.path} className={itemClass} data-magnify aria-label={item.ariaLabel ?? item.label}>
      <span className="grid [&_svg]:size-[calc(var(--size)*0.52)]">{item.icon}</span>
      {item.badge ? (
        <span className={badgeClass} aria-hidden="true">
          {item.badge > 99 ? '99+' : item.badge}
        </span>
      ) : null}
      <span className={labelClass} aria-hidden="true">
        {item.label}
      </span>
    </NavLink>
  )
}
