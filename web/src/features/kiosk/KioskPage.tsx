import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { useKiosk } from './useKiosk'
import { useCategories } from '../categories/api'
import { LiveStatus } from '../live/LiveStatus'
import { useLiveUpdates } from '../live/useLiveUpdates'
import { useMovementPanel } from '../movements/MovementPanel'
import { useCurrentSite } from '../sites/currentSite'
import { Logo } from '../../components/Logo'
import { MinusIcon, MoonIcon, PlusIcon, ScanIcon, SunIcon, CloseIcon } from '../../components/Icons'
import { SiteSelector } from '../../components/SiteSelector'
import { errorMessage } from '../../lib/errors'
import { formatNumber } from '../../lib/format'
import { setTheme, useTheme } from '../../lib/theme'
import { useFullscreen } from '../../lib/useFullscreen'

// /kiosk: a screen for a shared device at the warehouse window.
//
// No dock: only the scan field, the product found with its stock at this
// site in very large numbers, and two big buttons, Entry and Exit, that open
// the movement panel. After every movement the focus goes back to the scan
// field, so the next person only has to scan. "Exit kiosk" leaves full
// screen and goes back to the app.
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
    <div className="kiosk">
      <header className="kiosk__head">
        <div className="kiosk__title">
          <Logo variant="icon" />
          <h1>{current.site ? t('kiosk.title', { site: current.site.name }) : t('kiosk.titleNoSite')}</h1>
        </div>
        <div className="kiosk__controls">
          <button
            type="button"
            className="icon-btn"
            aria-label={theme === 'dark' ? t('theme.toLight') : t('theme.toDark')}
            onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')}
          >
            {theme === 'dark' ? <SunIcon /> : <MoonIcon />}
          </button>
          <SiteSelector allowAll={false} />
          {fullscreen.supported && !fullscreen.active && (
            <button type="button" className="btn btn--small" onClick={() => void fullscreen.enter()}>
              {t('kiosk.fullscreen')}
            </button>
          )}
          <button type="button" className="btn btn--small" onClick={() => void exit()}>
            <CloseIcon />
            {t('kiosk.exit')}
          </button>
        </div>
      </header>

      <main className="kiosk__body">
        {current.ready && !current.siteId ? (
          // An admin on "all sites": a kiosk always counts one site.
          <div className="state kiosk__state">
            <h2>{t('kiosk.pickSite')}</h2>
            <p>{t('kiosk.pickSiteHint')}</p>
          </div>
        ) : (
          <>
            <form className="kiosk__scan" role="search" onSubmit={onSubmit}>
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
              />
              <ScanIcon />
            </form>
            <KioskMessage state={kiosk.state} />

            {product ? (
              <section className="kiosk__product" aria-labelledby="kiosk-product-name">
                <div className="kiosk__product-head">
                  <div>
                    <p className="kiosk__meta">
                      <span className="mono">{product.sku}</span>
                      {category && ` · ${category}`}
                    </p>
                    <h2 id="kiosk-product-name">{product.name}</h2>
                  </div>
                  <div className="kiosk__stock">
                    <span className="kiosk__number num">{formatNumber(kiosk.stock)}</span>
                    <span className="kiosk__caption">{t('kiosk.available', { unit: product.unit })}</span>
                  </div>
                </div>
                <div className="kiosk__actions">
                  <button
                    type="button"
                    className="kiosk__action kiosk__action--in"
                    onClick={() => panel.open({ productId: product.id, type: 'in' })}
                  >
                    <PlusIcon />
                    {t('movements.types.in')}
                  </button>
                  <button
                    type="button"
                    className="kiosk__action kiosk__action--out"
                    onClick={() => panel.open({ productId: product.id, type: 'out' })}
                  >
                    <MinusIcon />
                    {t('movements.types.out')}
                  </button>
                </div>
              </section>
            ) : kiosk.productMissing ? (
              <div className="state kiosk__state" role="alert">
                <h2>{t('kiosk.unknownLabel')}</h2>
              </div>
            ) : (
              <div className="state kiosk__state">
                <h2>{t('kiosk.waiting')}</h2>
                <p>{t('kiosk.waitingHint')}</p>
              </div>
            )}
          </>
        )}
      </main>

      <footer className="kiosk__foot">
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
    <p id="kiosk-message" className={strong ? 'kiosk__message kiosk__message--strong' : 'kiosk__message'} role="status" aria-live="polite">
      {text || t('kiosk.scanHint')}
    </p>
  )
}
