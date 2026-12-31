import { useEffect, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import { findByCode, PAGE_SIZE, useProducts, type ProductListItem } from './api'
import { useProductFilters } from './useProductFilters'
import { useCategories } from '../categories/api'
import { useMovementPanel } from '../movements/MovementPanel'
import { useCurrentSite } from '../sites/currentSite'
import { PlusIcon, SearchIcon } from '../../components/Icons'
import { ErrorWithRetry, Loading } from '../../components/Status'
import { isApiError } from '../../lib/api'
import { errorMessage } from '../../lib/errors'
import { formatNumber } from '../../lib/format'
import { useDebounce } from '../../lib/useDebounce'

// /products: the inventory list with its filters.
//
// The search, the category, the stock state and the page live in the URL
// (useProductFilters). The site is the current site of the site selector:
// with one site, "Stock" is the stock there; with every site, the total, and
// a "By site" column shows each one.
export function ProductsPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const filters = useProductFilters()
  const current = useCurrentSite()
  const categories = useCategories()
  const panel = useMovementPanel()

  // What is typed in the search box. It goes to the URL with a small delay.
  const [text, setText] = useState(filters.q)
  const delayedText = useDebounce(text.trim(), 300)
  const [notice, setNotice] = useState('')

  useEffect(() => {
    if (delayedText !== filters.q) filters.setQ(delayedText)
    // It only depends on what is typed: q is read as it is in this render.
  }, [delayedText])

  const query = useProducts(filters.q, filters.page, {
    siteId: current.siteId ?? undefined,
    categoryId: filters.categoryId || undefined,
    stock: filters.stock === 'all' ? undefined : filters.stock,
  })

  // Enter in the search box: if what is typed is exactly a SKU or barcode, it
  // opens that product. That is what happens with a barcode scanner, which
  // "types" the code and presses Enter by itself.
  async function onEnter(e: FormEvent) {
    e.preventDefault()
    const code = text.trim()
    if (!code) return
    setNotice('')
    try {
      const product = await findByCode(code)
      navigate(`/products/${product.id}`)
    } catch (error) {
      if (isApiError(error, 404)) {
        setNotice(t('products.noExactCode', { code }))
        filters.setQ(code) // search now, without waiting for the delay
      } else {
        setNotice(errorMessage(error))
      }
    }
  }

  function clearFilters() {
    setText('')
    setNotice('')
    filters.clear()
  }

  const products = query.data?.products ?? []
  // The API does not say how many there are in total. If a full page arrived,
  // there is probably another one; if it came short, it is the last one.
  const hasNext = products.length === PAGE_SIZE
  const allSites = current.siteId === null
  const categoryName = (id: string | null) =>
    (id && categories.data?.find((c) => c.id === id)?.name) || t('common.none')

  return (
    <>
      <header className="page-header">
        <div>
          <h1>{t('products.title')}</h1>
          <p className="page-header__sub">{current.site?.name ?? t('site.all')}</p>
        </div>
        <div className="page-header__actions">
          <Link to="/labels" className="btn">
            {t('products.printLabels')}
          </Link>
          <Link to="/products/new" className="btn">
            {t('products.new')}
          </Link>
          <button type="button" className="btn btn--primary" onClick={() => panel.open()}>
            <PlusIcon />
            {t('movements.form.title')}
          </button>
        </div>
      </header>

      <div className="toolbar">
        <form onSubmit={onEnter} className="toolbar__search" role="search">
          <SearchIcon />
          <label htmlFor="search" className="sr-only">
            {t('products.searchLabel')}
          </label>
          <input
            id="search"
            type="search"
            autoFocus
            autoComplete="off"
            placeholder={t('products.searchPlaceholder')}
            value={text}
            onChange={(e) => {
              setText(e.target.value)
              setNotice('')
            }}
          />
          {query.isFetching && !query.isPending && <span className="spinner" aria-label={t('products.searching')} />}
        </form>
        <div className="toolbar__field">
          <label htmlFor="filter-category" className="sr-only">
            {t('products.filters.category')}
          </label>
          <select id="filter-category" value={filters.categoryId} onChange={(e) => filters.setCategory(e.target.value)}>
            <option value="">{t('products.filters.allCategories')}</option>
            {categories.data?.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </select>
        </div>
      </div>

      <div className="chips" role="group" aria-label={t('products.filters.stock')}>
        {filters.stockOptions.map((option) => (
          <button
            key={option}
            type="button"
            className="chip"
            aria-pressed={filters.stock === option}
            onClick={() => filters.setStock(option)}
          >
            {t(`products.filters.stockOptions.${option}`)}
          </button>
        ))}
      </div>

      {notice && (
        <p className="notice" role="status">
          {notice}
        </p>
      )}

      {query.isPending ? (
        <Loading text={t('products.loadingList')} />
      ) : query.isError ? (
        <ErrorWithRetry error={query.error} onRetry={() => query.refetch()} />
      ) : products.length === 0 ? (
        <NoResults q={filters.q} page={filters.page} filtered={filters.active} onClear={clearFilters} />
      ) : (
        <>
          <div className="card card--table">
            <table className="table">
              <thead>
                <tr>
                  <th>{t('products.fields.sku')}</th>
                  <th>{t('products.fields.name')}</th>
                  <th className="hide-mobile">{t('products.fields.category')}</th>
                  <th className="num">{allSites ? t('products.list.totalStock') : t('products.list.stock')}</th>
                  {allSites && <th className="hide-mobile">{t('products.list.bySite')}</th>}
                  <th>{t('products.detail.status')}</th>
                </tr>
              </thead>
              <tbody>
                {products.map((p) => (
                  // key helps React know which row is which between renders.
                  <tr key={p.id} onClick={() => navigate(`/products/${p.id}`)} className="row-link">
                    <td className="mono">{p.sku}</td>
                    <td>
                      <Link to={`/products/${p.id}`} onClick={(e) => e.stopPropagation()}>
                        {p.name}
                      </Link>
                    </td>
                    <td className="hide-mobile text-muted">{categoryName(p.category_id)}</td>
                    <td className="num list-stock">
                      {formatNumber(p.stock)} <span className="text-muted">{p.unit}</span>
                    </td>
                    {allSites && (
                      <td className="hide-mobile">
                        <BySite item={p} />
                      </td>
                    )}
                    <td>
                      <StockBadge state={p.stock_state} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <nav className="pagination" aria-label={t('products.pages')}>
            <button
              type="button"
              className="btn"
              disabled={filters.page <= 1}
              onClick={() => filters.setPage(filters.page - 1)}
            >
              {t('products.previous')}
            </button>
            <span>{t('products.page', { page: filters.page })}</span>
            <button type="button" className="btn" disabled={!hasNext} onClick={() => filters.setPage(filters.page + 1)}>
              {t('products.next')}
            </button>
          </nav>
        </>
      )}
    </>
  )
}

export function StockBadge({ state }: { state: ProductListItem['stock_state'] }) {
  const { t } = useTranslation()
  return (
    <span className={state === 'ok' ? 'badge' : `badge badge--${state}`}>{t(`products.stockStatus.${state}`)}</span>
  )
}

function BySite({ item }: { item: ProductListItem }) {
  const { t } = useTranslation()
  if (item.stock_by_site.length === 0) return <span className="text-muted">{t('common.none')}</span>
  return (
    <ul className="by-site">
      {item.stock_by_site.map((s) => (
        <li key={s.site_id}>
          {s.site_name} · {formatNumber(s.quantity)}
        </li>
      ))}
    </ul>
  )
}

function NoResults({
  q,
  page,
  filtered,
  onClear,
}: {
  q: string
  page: number
  filtered: boolean
  onClear: () => void
}) {
  const { t } = useTranslation()
  if (page > 1) {
    return <p className="state">{t('products.noMorePages')}</p>
  }
  if (filtered) {
    return (
      <div className="state">
        <p>{q ? t('products.noMatches', { q }) : t('products.filters.noMatches')}</p>
        <button type="button" className="btn" onClick={onClear}>
          {t('products.filters.clear')}
        </button>
      </div>
    )
  }
  return (
    <div className="state">
      <p>{t('products.empty')}</p>
      <Link to="/products/new" className="btn btn--primary">
        {t('products.createFirst')}
      </Link>
    </div>
  )
}
