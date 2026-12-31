import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { stockStatus, useProduct } from './api'
import { MovementHistory } from '../movements/MovementHistory'
import { ErrorWithRetry, Loading } from '../../components/Status'
import { isApiError } from '../../lib/api'
import { formatNumber } from '../../lib/format'

export function ProductDetailPage() {
  const { t } = useTranslation()
  // useParams reads the :id of the route /products/:id
  const { id = '' } = useParams()
  const query = useProduct(id)

  if (query.isPending) return <Loading text={t('products.loadingOne')} />
  if (query.isError) {
    if (isApiError(query.error, 404)) {
      return (
        <div className="state">
          <p>{t('products.notFoundOrOtherCompany')}</p>
          <Link to="/products">{t('products.backToProducts')}</Link>
        </div>
      )
    }
    return <ErrorWithRetry error={query.error} onRetry={() => query.refetch()} />
  }

  const p = query.data
  const total = p.stock_levels.reduce((sum, level) => sum + level.quantity, 0)
  const attributes = Object.entries(p.attributes)

  // Worst status across all sites, for the notice at the top.
  const statuses = p.stock_levels.map((level) => stockStatus(level.quantity, p.min_stock))
  const alert = statuses.includes('out') ? 'out' : statuses.includes('low') ? 'low' : null

  return (
    <>
      <Link to="/products" className="back-link">
        {t('products.backToList')}
      </Link>

      <header className="page-header">
        <div>
          <p className="mono text-muted">{p.sku}</p>
          <h1>{p.name}</h1>
        </div>
        <div className="page-header__actions">
          <Link to={`/products/${p.id}/edit`} className="btn">
            {t('common.edit')}
          </Link>
          <Link to={`/labels?product=${p.id}`} className="btn">
            {t('products.detail.printLabel')}
          </Link>
          <Link to={`/movements?product=${p.id}`} className="btn btn--primary">
            {t('products.detail.recordMovement')}
          </Link>
        </div>
      </header>

      {alert && (
        <p className={`notice notice--${alert === 'out' ? 'error' : 'warning'}`} role="status">
          {alert === 'out' ? t('products.detail.outAlert') : t('products.detail.lowAlert')}
        </p>
      )}

      <div className="grid">
        <section className="card">
          <h2>{t('products.detail.data')}</h2>
          <dl className="data">
            <dt>{t('products.fields.unit')}</dt>
            <dd>{p.unit}</dd>
            <dt>{t('products.fields.minStock')}</dt>
            <dd>{formatNumber(p.min_stock)}</dd>
            <dt>{t('products.fields.supplier')}</dt>
            <dd>{p.supplier ?? t('common.none')}</dd>
            <dt>{t('products.fields.barcode')}</dt>
            <dd className="mono">{p.barcode ?? t('common.none')}</dd>
            {/* Attribute names come from the category's schema (data, not UI
                text), so they are shown as they are. */}
            {attributes.map(([key, value]) => (
              <Row key={key} name={key} value={String(value)} />
            ))}
          </dl>
        </section>

        <section className="card card--table">
          <h2>{t('products.detail.stockBySite')}</h2>
          {p.stock_levels.length === 0 ? (
            <p className="state">{t('products.detail.noStock')}</p>
          ) : (
            <table className="table">
              <thead>
                <tr>
                  <th>{t('products.detail.site')}</th>
                  <th className="hide-mobile">{t('products.detail.location')}</th>
                  <th className="num">{t('products.detail.quantity')}</th>
                  <th>{t('products.detail.status')}</th>
                </tr>
              </thead>
              <tbody>
                {p.stock_levels.map((level) => {
                  const status = stockStatus(level.quantity, p.min_stock)
                  return (
                    <tr key={level.site_id}>
                      <td>{level.site_name}</td>
                      <td className="hide-mobile">{level.location ?? t('common.none')}</td>
                      <td className="num">
                        {formatNumber(level.quantity)} {p.unit}
                      </td>
                      <td>
                        <span className={`badge badge--${status}`}>{t(`products.stockStatus.${status}`)}</span>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
              <tfoot>
                <tr>
                  <td>{t('products.detail.total')}</td>
                  <td className="hide-mobile" />
                  <td className="num">
                    {formatNumber(total)} {p.unit}
                  </td>
                  <td />
                </tr>
              </tfoot>
            </table>
          )}
        </section>
      </div>

      <div className="section-gap">
        <MovementHistory productId={p.id} />
      </div>
    </>
  )
}

// Row returns <dt> and <dd> together inside a Fragment (<>...</>), without a
// div in between, because a div inside <dl> would break the list.
function Row({ name, value }: { name: string; value: string }) {
  return (
    <>
      <dt>{name.replaceAll('_', ' ')}</dt>
      <dd>{value}</dd>
    </>
  )
}
