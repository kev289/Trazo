import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import { useAlerts } from '../alerts/api'
import { useSession } from '../auth/api'
import { useHistory } from '../movements/api'
import { useMovementPanel } from '../movements/MovementPanel'
import { useCurrentSite } from '../sites/currentSite'
import { findByCode } from '../products/api'
import { KioskIcon, PlusIcon } from '../../components/Icons'
import { ErrorWithRetry, Loading } from '../../components/Status'
import { isApiError } from '../../lib/api'
import { errorMessage } from '../../lib/errors'
import { formatDateTime, formatNumber } from '../../lib/format'
import { useFullscreen } from '../../lib/useFullscreen'

// How many rows each list on the home screen shows before "See all".
const SHOWN = 5

// /home: the working table. The search is the main tool (a barcode scanner
// types the code and presses Enter); below it, what needs attention and the
// latest movements.
export function HomePage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const session = useSession()
  const alerts = useAlerts()
  const current = useCurrentSite()
  const panel = useMovementPanel()
  const fullscreen = useFullscreen()
  const history = useHistory({ page: 1, siteId: current.siteId ?? undefined })
  const [text, setText] = useState('')
  const [notice, setNotice] = useState('')

  const profile = session.data
  // The title is the site on screen; with every site, the company.
  const place = current.site?.name ?? profile?.organization.name ?? ''
  const active = alerts.data?.active ?? 0

  // Same as the products search: an exact SKU or barcode opens the product;
  // anything else opens the product list already filtered.
  async function onSearch(e: FormEvent) {
    e.preventDefault()
    const code = text.trim()
    if (!code) return
    setNotice('')
    try {
      const product = await findByCode(code)
      navigate(`/products/${product.id}`)
    } catch (error) {
      if (isApiError(error, 404)) navigate(`/products?q=${encodeURIComponent(code)}`)
      else setNotice(errorMessage(error))
    }
  }

  return (
    <>
      <header className="page-header">
        <div>
          <h1>{place || t('nav.home')}</h1>
          {alerts.data && (
            <p className="page-header__sub">{active ? t('home.toReview', { count: active }) : t('home.allClear')}</p>
          )}
        </div>
      </header>

      <form className="home-search" role="search" onSubmit={onSearch}>
        <label htmlFor="home-search" className="sr-only">
          {t('home.search')}
        </label>
        <input
          id="home-search"
          type="search"
          autoComplete="off"
          placeholder={t('home.search')}
          value={text}
          onChange={(e) => setText(e.target.value)}
        />
      </form>
      <p className="field__hint home-search__hint">{t('home.searchHint')}</p>
      {notice && (
        <p className="notice notice--error" role="alert">
          {notice}
        </p>
      )}

      <div className="home-actions">
        <button type="button" className="btn btn--primary" onClick={() => panel.open()}>
          <PlusIcon />
          {t('home.record')}
        </button>
        {/* Full screen is asked for on the press itself: the browser only
            allows it right after a gesture. */}
        <Link to="/kiosk" className="btn" onClick={() => void fullscreen.enter()}>
          <KioskIcon />
          {t('home.openKiosk')}
        </Link>
      </div>

      <div className="home-grid">
        <section aria-labelledby="home-review">
          <div className="section-head">
            <h2 id="home-review">{t('home.review')}</h2>
            <Link to="/alerts">{t('home.seeAlerts')}</Link>
          </div>
          {alerts.isPending ? (
            <Loading />
          ) : alerts.isError ? (
            <ErrorWithRetry error={alerts.error} onRetry={() => alerts.refetch()} />
          ) : alerts.data.alerts.length === 0 ? (
            <p className="list-empty">{t('home.nothingToReview')}</p>
          ) : (
            <ul className="list">
              {alerts.data.alerts.slice(0, SHOWN).map((alert) => (
                <li key={alert.id}>
                  <Link to={`/products/${alert.product_id}`} className="list__row">
                    <span>
                      <b>{alert.product_name}</b>
                      <small>
                        {alert.sku} · {alert.site_name} ·{' '}
                        {t('home.left', { quantity: formatNumber(alert.quantity), minimum: formatNumber(alert.min_stock) })}
                      </small>
                    </span>
                    <span className={`badge badge--${alert.quantity <= 0 ? 'out' : 'low'}`}>
                      {t(alert.quantity <= 0 ? 'products.stockStatus.out' : 'products.stockStatus.low')}
                    </span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </section>

        <section aria-labelledby="home-recent">
          <div className="section-head">
            <h2 id="home-recent">{t('home.recent')}</h2>
            <Link to="/movements">{t('home.seeAll')}</Link>
          </div>
          {history.isPending ? (
            <Loading />
          ) : history.isError ? (
            <ErrorWithRetry error={history.error} onRetry={() => history.refetch()} />
          ) : history.data.movements.length === 0 ? (
            <p className="list-empty">{t('home.noMovements')}</p>
          ) : (
            <ul className="list">
              {history.data.movements.slice(0, SHOWN).map((m) => (
                <li key={m.id} className="list__row">
                  <span>
                    <b>{m.product_name}</b>
                    <small>
                      {t(`movements.types.${m.type}`)} · {m.site_name} · {formatDateTime(m.created_at)}
                    </small>
                  </span>
                  <span className="list__qty">
                    {m.quantity > 0 ? '+' : '−'}
                    {formatNumber(Math.abs(m.quantity))}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>
    </>
  )
}
