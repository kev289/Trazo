import { useEffect, useRef, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, NavLink } from 'react-router'
import { Logo } from './Logo'
import { AlertsIcon, HomeIcon, LabelsIcon, MovementsIcon, ProductsIcon, ScanIcon, SettingsIcon } from './Icons'
import { useAlerts } from '../features/alerts/api'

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
    <nav ref={dock} className="dock" aria-label={t('nav.label')}>
      {/* The logo does not grow: it is the brand, not one more button. */}
      <Link to="/home" className="dock__logo" aria-label={t('nav.logoHome')}>
        <Logo variant="icon" />
      </Link>
      <span className="dock__divider dock__divider--logo" aria-hidden="true" />
      {main.map((item) => (
        <DockItem key={item.path} item={item} />
      ))}
      <span className="dock__divider" aria-hidden="true" />
      <DockItem item={settings} />
    </nav>
  )
}

function DockItem({ item }: { item: Item }) {
  return (
    // NavLink puts the "active" class on the current section (teal dot).
    <NavLink to={item.path} className="dock__item" data-magnify aria-label={item.ariaLabel ?? item.label}>
      <span className="dock__icon">{item.icon}</span>
      {item.badge ? (
        <span className="dock__badge" aria-hidden="true">
          {item.badge > 99 ? '99+' : item.badge}
        </span>
      ) : null}
      <span className="dock__label" aria-hidden="true">
        {item.label}
      </span>
    </NavLink>
  )
}
