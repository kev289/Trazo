import { useEffect, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { findByCode, PAGE_SIZE, useProducts } from './api'
import { ErrorWithRetry, Loading } from '../../components/Status'
import { isApiError } from '../../lib/api'
import { errorMessage } from '../../lib/errors'
import { formatNumber } from '../../lib/format'
import { useDebounce } from '../../lib/useDebounce'

export function ProductsPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()

  // The search and the page live in the URL (/products?q=screw&page=2).
  // That way the page can be reloaded, the link shared or the back button used
  // without losing them.
  const [params, setParams] = useSearchParams()
  const q = params.get('q') ?? ''
  const page = Math.max(1, Number(params.get('page')) || 1)

  // What is typed in the search box. It goes to the URL with a small delay.
  const [text, setText] = useState(q)
  const delayedText = useDebounce(text.trim(), 300)
  const [notice, setNotice] = useState('')

  useEffect(() => {
    if (delayedText !== q) {
      // replace: do not fill the history with one entry per search.
      setParams(delayedText ? { q: delayedText } : {}, { replace: true })
    }
    // It only depends on what is typed: q is read as it is in this render.
  }, [delayedText])

  const query = useProducts(q, page)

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
        setParams({ q: code }, { replace: true }) // search now, without waiting for the delay
      } else {
        setNotice(errorMessage(error))
      }
    }
  }

  function goToPage(n: number) {
    setParams(q ? { q, page: String(n) } : { page: String(n) })
  }

  const products = query.data?.products ?? []
  // The API does not say how many there are in total. If a full page arrived,
  // there is probably another one; if it came short, it is the last one.
  const hasNext = products.length === PAGE_SIZE

  return (
    <>
      <header className="page-header">
        <h1>{t('products.title')}</h1>
        <div className="page-header__actions">
          <Link to="/labels" className="btn">
            {t('products.printLabels')}
          </Link>
          <Link to="/products/new" className="btn btn--primary">
            {t('products.new')}
          </Link>
        </div>
      </header>

      <form onSubmit={onEnter} className="search" role="search">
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
        <NoResults q={q} page={page} />
      ) : (
        <>
          <div className="card card--table">
            <table className="table">
              <thead>
                <tr>
                  <th>{t('products.fields.sku')}</th>
                  <th>{t('products.fields.name')}</th>
                  <th>{t('products.fields.unit')}</th>
                  <th className="num">{t('products.fields.minStock')}</th>
                  <th className="hide-mobile">{t('products.fields.supplier')}</th>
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
                    <td>{p.unit}</td>
                    <td className="num">{formatNumber(p.min_stock)}</td>
                    <td className="hide-mobile">{p.supplier ?? t('common.none')}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <nav className="pagination" aria-label={t('products.pages')}>
            <button type="button" className="btn" disabled={page <= 1} onClick={() => goToPage(page - 1)}>
              {t('products.previous')}
            </button>
            <span>{t('products.page', { page })}</span>
            <button type="button" className="btn" disabled={!hasNext} onClick={() => goToPage(page + 1)}>
              {t('products.next')}
            </button>
          </nav>
        </>
      )}
    </>
  )
}

function NoResults({ q, page }: { q: string; page: number }) {
  const { t } = useTranslation()
  if (q) {
    return <p className="state">{t('products.noMatches', { q })}</p>
  }
  if (page > 1) {
    return <p className="state">{t('products.noMorePages')}</p>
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
