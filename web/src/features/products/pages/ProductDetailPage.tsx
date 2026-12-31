import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { stockStatus, useProduct } from '@/features/products/api'
import { formatAttribute } from '@/features/products/attributes'
import { useCategories } from '@/features/categories/api'
import { MovementHistory } from '@/features/movements/components/MovementHistory'
import { useMovementPanel } from '@/features/movements/components/MovementPanel'
import { SiteMinStockForm } from '@/features/products/components/SiteMinStockForm'
import { useIsAdmin } from '@/features/auth/components/AdminOnly'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'
import { isApiError } from '@/lib/api'
import { formatNumber } from '@/lib/format'
import { ui } from '@/lib/ui'

export function ProductDetailPage() {
  const { t } = useTranslation()
  // useParams reads the :id of the route /products/:id
  const { id = '' } = useParams()
  const query = useProduct(id)
  const categories = useCategories()
  const isAdmin = useIsAdmin()
  const panel = useMovementPanel()

  if (query.isPending) return <Loading text={t('products.loadingOne')} />
  if (query.isError) {
    if (isApiError(query.error, 404)) {
      return (
        <div className={ui.state}>
          <p>{t('products.notFoundOrOtherCompany')}</p>
          <Link to="/products">{t('products.backToProducts')}</Link>
        </div>
      )
    }
    return <ErrorWithRetry error={query.error} onRetry={() => query.refetch()} />
  }

  const p = query.data
  const total = p.stock_levels.reduce((sum, level) => sum + level.quantity, 0)
  const category = categories.data?.find((c) => c.id === p.category_id)
  // Attributes in the order of the template, with its labels and units. A
  // value whose key the template does not have (it should not happen) is
  // shown with its key.
  const schema = category?.attribute_schema ?? []
  const attributes = [
    ...schema.filter((f) => p.attributes[f.key] !== undefined).map((f) => [f.label, formatAttribute(f, p.attributes[f.key])]),
    ...Object.entries(p.attributes)
      .filter(([key]) => !schema.some((f) => f.key === key))
      .map(([key, value]) => [key, String(value)]),
  ]

  // Worst status across all sites, for the notice at the top.
  // Each site uses its own minimum (or the product's): level.min_stock.
  const statuses = p.stock_levels.map((level) => stockStatus(level.quantity, level.min_stock))
  const alert = statuses.includes('out') ? 'out' : statuses.includes('low') ? 'low' : null

  return (
    <>
      <Link to="/products" className={ui.backLink}>
        {t('products.backToList')}
      </Link>

      <header className={ui.pageHeader}>
        <div>
          <p className="font-mono text-muted">{p.sku}</p>
          <h1>{p.name}</h1>
        </div>
        <div className={ui.pageHeaderActions}>
          <Link to={`/products/${p.id}/edit`} className={ui.button()}>
            {t('common.edit')}
          </Link>
          <Link to={`/labels?product=${p.id}`} className={ui.button()}>
            {t('products.detail.printLabel')}
          </Link>
          <button type="button" className={ui.button('primary')} onClick={() => panel.open({ productId: p.id })}>
            {t('products.detail.recordMovement')}
          </button>
        </div>
      </header>

      {alert && (
        <p className={ui.notice(alert === 'out' ? 'error' : 'warning')} role="status">
          {alert === 'out' ? t('products.detail.outAlert') : t('products.detail.lowAlert')}
        </p>
      )}

      <div className="grid grid-cols-[minmax(260px,1fr)_2fr] items-start gap-5 max-lg:grid-cols-1">
        <section className={ui.card}>
          <h2>{t('products.detail.data')}</h2>
          <dl className={ui.data}>
            <dt>{t('products.fields.category')}</dt>
            <dd>{category?.name ?? t('common.none')}</dd>
            <dt>{t('products.fields.unit')}</dt>
            <dd>{p.unit}</dd>
            <dt>{t('products.fields.minStock')}</dt>
            <dd>{formatNumber(p.min_stock)}</dd>
            <dt>{t('products.fields.supplier')}</dt>
            <dd>{p.supplier ?? t('common.none')}</dd>
            <dt>{t('products.fields.barcode')}</dt>
            <dd className="font-mono">{p.barcode ?? t('common.none')}</dd>
            {/* Attribute labels come from the category's template (data, not
                UI text), so they are shown as they are. */}
            {attributes.map(([name, value]) => (
              <Row key={name} name={name} value={value} />
            ))}
          </dl>
        </section>

        <section className={ui.cardTable}>
          <h2>{t('products.detail.stockBySite')}</h2>
          {p.stock_levels.length === 0 ? (
            <p className={ui.state}>{t('products.detail.noStock')}</p>
          ) : (
            <table className={ui.table}>
              <thead>
                <tr>
                  <th>{t('products.detail.site')}</th>
                  <th className="max-md:hidden">{t('products.detail.location')}</th>
                  <th className={ui.numHead}>{t('products.detail.quantity')}</th>
                  <th className={ui.numHead}>{t('products.detail.minStock')}</th>
                  <th>{t('products.detail.status')}</th>
                </tr>
              </thead>
              <tbody>
                {p.stock_levels.map((level) => {
                  const status = stockStatus(level.quantity, level.min_stock)
                  return (
                    <tr key={level.site_id}>
                      <td>{level.site_name}</td>
                      <td className="max-md:hidden">{level.location ?? t('common.none')}</td>
                      <td className={ui.numCell}>
                        {formatNumber(level.quantity)} {p.unit}
                      </td>
                      <td className={ui.numCell}>
                        {formatNumber(level.min_stock)}
                        {level.site_min_stock !== null && (
                          <span className="text-muted"> ({t('products.detail.siteMinTag')})</span>
                        )}
                      </td>
                      <td>
                        <span className={ui.badge(status === 'ok' ? 'default' : status)}>{t(`products.stockStatus.${status}`)}</span>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
              <tfoot>
                <tr>
                  <td>{t('products.detail.total')}</td>
                  <td className="max-md:hidden" />
                  <td className={ui.numCell}>
                    {formatNumber(total)} {p.unit}
                  </td>
                  <td />
                  <td />
                </tr>
              </tfoot>
            </table>
          )}
        </section>
      </div>

      {isAdmin && (
        <div className="mt-5">
          <SiteMinStockForm product={p} />
        </div>
      )}

      <div className="mt-5">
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
