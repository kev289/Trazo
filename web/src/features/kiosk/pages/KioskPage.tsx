import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { useKiosk } from '@/features/kiosk/hooks/useKiosk'
import { useCategories } from '@/features/categories/api'
import { LiveStatus } from '@/features/live/components/LiveStatus'
import { useLiveUpdates } from '@/features/live/hooks/useLiveUpdates'
import { useMovementPanel } from '@/features/movements/components/MovementPanel'
import { useCurrentSite } from '@/features/sites/currentSite'
import { Logo } from '@/components/ui/Logo'
import { MinusIcon, MoonIcon, PlusIcon, ScanIcon, SunIcon, CloseIcon } from '@/components/ui/Icons'
import { SiteSelector } from '@/features/sites/components/SiteSelector'
import { errorMessage } from '@/lib/errors'
import { formatNumber } from '@/lib/format'
import { setTheme, useTheme } from '@/lib/theme'
import { useFullscreen } from '@/hooks/useFullscreen'
import { cx, ui } from '@/lib/ui'

// /kiosk: a screen for a shared device at the warehouse window.
//
// No dock: only the scan field, the product found with its stock at this
// site in very large numbers, and two big buttons, Entry and Exit, that open
// the movement panel. After every movement the focus goes back to the scan
// field, so the next person only has to scan. "Exit kiosk" leaves full
// screen and goes back to the app.
// The Entry and Exit buttons: 128 px tall, big type, an icon. Entry is the
// main action (teal); Exit has a strong border.
const action =
  'flex min-h-kiosk items-center justify-center gap-4 rounded-lg border-2 font-display text-[clamp(1.75rem,3vw,2.25rem)] font-semibold [&_svg]:size-9 [&_svg]:stroke-[2.2]'

export function KioskPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const live = useLiveUpdates()
  const current = useCurrentSite()
  const kiosk = useKiosk(current.siteId)
  const panel = useMovementPanel()
  const categories = useCategories()
  const fullscreen = useFullscreen()
  const theme = useTheme()
  const [code, setCode] = useState('')
  const input = useRef<HTMLInputElement>(null)

  // When the panel closes (saved or cancelled), the scan field gets the focus
  // back for the next scan.
  useEffect(() => {
    if (!panel.isOpen) input.current?.focus()
  }, [panel.isOpen])

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    const value = code
    setCode('')
    void kiosk.submit(value)
  }

  async function exit() {
    await fullscreen.exit()
    navigate('/home')
  }

  const product = kiosk.product
  const category = product?.category_id
    ? categories.data?.find((c) => c.id === product.category_id)?.name
    : undefined

  return (
    <div className="mx-auto flex min-h-screen max-w-[1180px] flex-col px-[max(20px,3vw)] pb-7 pt-5">
      <header className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-center gap-4 [&>svg]:size-[34px] [&>h1]:text-xl">
          <Logo variant="icon" />
          <h1>{current.site ? t('kiosk.title', { site: current.site.name }) : t('kiosk.titleNoSite')}</h1>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            className={ui.iconButton}
            aria-label={theme === 'dark' ? t('theme.toLight') : t('theme.toDark')}
            onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')}
          >
            {theme === 'dark' ? <SunIcon /> : <MoonIcon />}
          </button>
          <SiteSelector allowAll={false} />
          {fullscreen.supported && !fullscreen.active && (
            <button type="button" className={ui.button('default', 'small')} onClick={() => void fullscreen.enter()}>
              {t('kiosk.fullscreen')}
            </button>
          )}
          <button type="button" className={ui.button('default', 'small')} onClick={() => void exit()}>
            <CloseIcon />
            {t('kiosk.exit')}
          </button>
        </div>
      </header>

      <main className="m-auto w-full max-w-[780px] py-8">
        {current.ready && !current.siteId ? (
          // An admin on "all sites": a kiosk always counts one site.
          <div className={cx(ui.state, "min-h-[280px] justify-center [&>h2]:text-fg")}>
            <h2>{t('kiosk.pickSite')}</h2>
            <p>{t('kiosk.pickSiteHint')}</p>
          </div>
        ) : (
          <>
            <form className="relative [&>svg]:absolute [&>svg]:right-[26px] [&>svg]:top-1/2 [&>svg]:size-8 [&>svg]:-translate-y-1/2" role="search" onSubmit={onSubmit}>
              <label htmlFor="kiosk-code" className="sr-only">
                {t('kiosk.scan')}
              </label>
              <input
                id="kiosk-code"
                ref={input}
                autoFocus
                autoComplete="off"
                autoCapitalize="off"
                spellCheck={false}
                placeholder={t('kiosk.scan')}
                value={code}
                onChange={(e) => setCode(e.target.value)}
                aria-describedby="kiosk-message"
                className="min-h-kiosk-input rounded-lg border-2 border-fg pl-7 pr-[76px] text-[1.5rem]"
              />
              <ScanIcon />
            </form>
            <KioskMessage state={kiosk.state} />

            {product ? (
              <section className="mt-9 border-t border-line pt-7" aria-labelledby="kiosk-product-name">
                <div className="grid grid-cols-[minmax(0,1fr)_auto] items-end gap-4 [&_h2]:text-kiosk">
                  <div>
                    <p className="text-xs font-semibold text-muted">
                      <span className="font-mono">{product.sku}</span>
                      {category && ` · ${category}`}
                    </p>
                    <h2 id="kiosk-product-name">{product.name}</h2>
                  </div>
                  <div className="text-right">
                    <span className="block font-display text-num leading-[0.95] font-semibold tracking-[-0.04em] tabular-nums">{formatNumber(kiosk.stock)}</span>
                    <span className="block font-semibold text-muted">{t('kiosk.available', { unit: product.unit })}</span>
                  </div>
                </div>
                <div className="mt-7 grid grid-cols-2 gap-4 max-md:grid-cols-1">
                  <button
                    type="button"
                    className={cx(action, "border-accent bg-accent text-on-accent hover:bg-accent-hover")}
                    onClick={() => panel.open({ productId: product.id, type: 'in' })}
                  >
                    <PlusIcon />
                    {t('movements.types.in')}
                  </button>
                  <button
                    type="button"
                    className={cx(action, "border-fg bg-surface text-fg hover:bg-hover")}
                    onClick={() => panel.open({ productId: product.id, type: 'out' })}
                  >
                    <MinusIcon />
                    {t('movements.types.out')}
                  </button>
                </div>
              </section>
            ) : kiosk.productMissing ? (
              <div className={cx(ui.state, "min-h-[280px] justify-center [&>h2]:text-fg")} role="alert">
                <h2>{t('kiosk.unknownLabel')}</h2>
              </div>
            ) : (
              <div className={cx(ui.state, "min-h-[280px] justify-center [&>h2]:text-fg")}>
                <h2>{t('kiosk.waiting')}</h2>
                <p>{t('kiosk.waitingHint')}</p>
              </div>
            )}
          </>
        )}
      </main>

      <footer className="flex flex-wrap justify-between gap-3 border-t border-line pt-4 text-sm text-muted">
        <span>{t('kiosk.hint')}</span>
        <LiveStatus status={live} />
      </footer>
    </div>
  )
}

function KioskMessage({ state }: { state: ReturnType<typeof useKiosk>['state'] }) {
  const { t } = useTranslation()
  let text = ''
  let strong = false
  switch (state.status) {
    case 'looking':
      text = t('kiosk.looking', { code: state.text })
      break
    case 'not_found':
      text = t('kiosk.notFound', { code: state.text })
      strong = true
      break
    case 'foreign':
      text = t('scanner.foreign')
      strong = true
      break
    case 'error':
      text = errorMessage(state.error)
      strong = true
      break
  }
  return (
    <p id="kiosk-message" className={cx('mt-2.5 text-sm', strong ? 'font-semibold text-fg' : 'text-muted')} role="status" aria-live="polite">
      {text || t('kiosk.scanHint')}
    </p>
  )
}
