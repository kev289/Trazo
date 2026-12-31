// useProductFilters keeps the products list's filters in the URL
// (/products?q=screw&category=...&stock=low&page=2), so a reload, a shared
// link or the back button keep them. The site is not here: it is the current
// site of the site selector, the same on every screen.
import { useSearchParams } from 'react-router'
import type { ProductFilter } from '@/features/products/api'

export type StockFilter = NonNullable<ProductFilter['stock']> | 'all'

// Marks the history entries these filters write (see useSearchBox).
export const OWN_CHANGE = { productFilters: true }

const STOCK_FILTERS: StockFilter[] = ['all', 'low', 'out']

export function useProductFilters() {
  const [params, setParams] = useSearchParams()

  const q = params.get('q') ?? ''
  const categoryId = params.get('category') ?? ''
  const rawStock = params.get('stock') as StockFilter | null
  const stock: StockFilter = rawStock && STOCK_FILTERS.includes(rawStock) ? rawStock : 'all'
  const page = Math.max(1, Number(params.get('page')) || 1)

  // update changes some values and, unless the page itself changes, goes
  // back to page 1: a new filter starts the list over. replace: true for the
  // search, so typing does not fill the history with one entry per letter.
  function update(changes: Record<string, string>, { replace = false } = {}) {
    setParams(
      (current) => {
        const next = new URLSearchParams(current)
        for (const [key, value] of Object.entries(changes)) {
          if (value) next.set(key, value)
          else next.delete(key)
        }
        if (!('page' in changes)) next.delete('page')
        return next
      },
      { replace, state: OWN_CHANGE },
    )
  }

  return {
    q,
    categoryId,
    stock,
    page,
    stockOptions: STOCK_FILTERS,
    active: q !== '' || categoryId !== '' || stock !== 'all',
    setQ: (value: string) => update({ q: value }, { replace: true }),
    setCategory: (id: string) => update({ category: id }),
    setStock: (value: StockFilter) => update({ stock: value === 'all' ? '' : value }),
    setPage: (n: number) => update({ page: n > 1 ? String(n) : '' }),
    // A new filter already goes back to page 1; this is for a change that is
    // not in the URL (the site).
    resetPage: () => {
      if (page > 1) update({ page: '' }, { replace: true })
    },
    clear: () => setParams({}, { state: OWN_CHANGE }),
  }
}
