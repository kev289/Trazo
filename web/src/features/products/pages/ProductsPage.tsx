import { useEffect, useState, type FormEvent } from 'react'
import { Select } from '@/components/ui/Select'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import { findByCode, PAGE_SIZE, useProducts, type ProductListItem } from '@/features/products/api'
import { useProductFilters } from '@/features/products/hooks/useProductFilters'
import { useCategories } from '@/features/categories/api'
import { useMovementPanel } from '@/features/movements/components/MovementPanel'
import { useCurrentSite } from '@/features/sites/currentSite'
import { PlusIcon, SearchIcon } from '@/components/ui/Icons'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'
import { isApiError } from '@/lib/api'
import { errorMessage } from '@/lib/errors'
import { formatNumber } from '@/lib/format'
import { useDebounce } from '@/hooks/useDebounce'
import { cx, ui } from '@/lib/ui'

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
      <header className={ui.pageHeader}>
        <div>
          <h1>{t('products.title')}</h1>
          <p className={ui.pageHeaderSub}>{current.site?.name ?? t('site.all')}</p>
        </div>
        <div className={ui.pageHeaderActions}>
          <Link to="/labels" className={ui.button()}>
            {t('products.printLabels')}
          </Link>
          <Link to="/products/new" className={ui.button()}>
            {t('products.new')}
          </Link>
          <button type="button" className={ui.button('primary')} onClick={() => panel.open()}>
            <PlusIcon />
            {t('movements.form.title')}
          </button>
        </div>
      </header>

      <div className="mb-4 flex flex-wrap items-center gap-3">
        <form onSubmit={onEnter} className="relative flex min-h-field flex-[1_1_320px] items-center gap-3 rounded-md border border-line-strong bg-surface px-4 focus-within:shadow-ring [&>svg]:size-5 [&>svg]:shrink-0 [&>svg]:text-muted [&_input]:min-h-0 [&_input]:flex-1 [&_input]:border-0 [&_input]:bg-transparent [&_input]:p-0 [&_input]:shadow-none" role="search">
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
          {query.isFetching && !query.isPending && <span className={ui.spinner} aria-label={t('products.searching')} />}
        </form>
        <div className="flex-[0_1_260px] max-md:flex-[1_1_100%]">
          <label htmlFor="filter-category" className="sr-only">
            {t('products.filters.category')}
          </label>
          <Select
            id="filter-category"
            value={filters.categoryId}
            onChange={filters.setCategory}
            options={[
              { value: '', label: t('products.filters.allCategories') },
              ...(categories.data ?? []).map((c) => ({ value: c.id, label: c.name })),
            ]}
          />
        </div>
      </div>

      <div className="mb-5 flex flex-wrap gap-2" role="group" aria-label={t('products.filters.stock')}>
        {filters.stockOptions.map((option) => (
          <button
            key={option}
            type="button"
            className={ui.chip}
            aria-pressed={filters.stock === option}
            onClick={() => filters.setStock(option)}
          >
            {t(`products.filters.stockOptions.${option}`)}
          </button>
        ))}
      </div>

      {notice && (
        <p className={ui.notice()} role="status">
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
          <div className={ui.cardTable}>
            <table className={ui.table}>
              <thead>
                <tr>
                  <th>{t('products.fields.sku')}</th>
                  <th>{t('products.fields.name')}</th>
                  <th className="max-md:hidden">{t('products.fields.category')}</th>
                  <th className={ui.numHead}>{allSites ? t('products.list.totalStock') : t('products.list.stock')}</th>
                  {allSites && <th className="max-md:hidden">{t('products.list.bySite')}</th>}
                  <th>{t('products.detail.status')}</th>
                </tr>
              </thead>
              <tbody>
                {products.map((p) => (
                  // key helps React know which row is which between renders.
                  <tr key={p.id} onClick={() => navigate(`/products/${p.id}`)} className={ui.rowLink}>
                    <td className="font-mono">{p.sku}</td>
                    <td>
                      <Link to={`/products/${p.id}`} onClick={(e) => e.stopPropagation()}>
                        {p.name}
                      </Link>
                    </td>
                    <td className="text-muted max-md:hidden">{categoryName(p.category_id)}</td>
                    <td className={cx(ui.numCell, 'text-xl')}>
                      {formatNumber(p.stock)} <span className="text-muted">{p.unit}</span>
                    </td>
                    {allSites && (
                      <td className="max-md:hidden">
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

          <nav className="mt-4 flex items-center justify-end gap-4" aria-label={t('products.pages')}>
            <button
              type="button"
              className={ui.button()}
              disabled={filters.page <= 1}
              onClick={() => filters.setPage(filters.page - 1)}
            >
              {t('products.previous')}
            </button>
            <span>{t('products.page', { page: filters.page })}</span>
            <button type="button" className={ui.button()} disabled={!hasNext} onClick={() => filters.setPage(filters.page + 1)}>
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
    <span className={ui.badge(state === 'ok' ? 'default' : state)}>{t(`products.stockStatus.${state}`)}</span>
  )
}

function BySite({ item }: { item: ProductListItem }) {
  const { t } = useTranslation()
  if (item.stock_by_site.length === 0) return <span className="text-muted">{t('common.none')}</span>
  return (
    <ul className="m-0 list-none p-0 text-sm leading-snug whitespace-nowrap [&>li+li]:text-muted">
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
    return <p className={ui.state}>{t('products.noMorePages')}</p>
  }
  if (filtered) {
    return (
      <div className={ui.state}>
        <p>{q ? t('products.noMatches', { q }) : t('products.filters.noMatches')}</p>
        <button type="button" className={ui.button()} onClick={onClear}>
          {t('products.filters.clear')}
        </button>
      </div>
    )
  }
  return (
    <div className={ui.state}>
      <p>{t('products.empty')}</p>
      <Link to="/products/new" className={ui.button('primary')}>
        {t('products.createFirst')}
      </Link>
    </div>
  )
}
