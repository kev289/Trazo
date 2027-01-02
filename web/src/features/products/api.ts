// Everything the frontend knows about the products API: types, cache keys and
// TanStack Query hooks.
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/lib/api'

export type Product = {
  id: string
  category_id: string | null
  sku: string
  name: string
  unit: string
  attributes: Record<string, unknown>
  min_stock: number
  // How much a site should have after a purchase; null = twice the minimum.
  target_stock: number | null
  supplier: string | null
  barcode: string | null
  created_at: string
}

export type StockLevel = {
  site_id: string
  site_name: string
  quantity: number
  location: string | null
  updated_at: string
  // The minimum set for this site (null = none) and the one that applies:
  // the site's, or else the product's min_stock.
  site_min_stock: number | null
  min_stock: number
}

// GET /products/{id} returns the product with its stock per site.
export type ProductDetail = Product & { stock_levels: StockLevel[] }

// What is sent when creating or editing (POST and PUT take the same).
export type ProductInput = {
  category_id: string | null
  sku: string
  name: string
  unit: string
  attributes: Record<string, unknown>
  min_stock: number
  target_stock: number | null
  supplier: string | null
  barcode: string | null
}

// The stock state of a product in the list's scope (see GET /products).
export type StockState = 'ok' | 'low' | 'out'

// A row of the list: the product, its stock in the scope of the filter (one
// site or all the active ones), its state and its stock at each active site.
export type ProductListItem = Product & {
  stock: number
  stock_state: StockState
  stock_by_site: { site_id: string; site_name: string; quantity: number }[]
}

// The list's filters. Every field is optional.
export type ProductFilter = {
  siteId?: string
  categoryId?: string
  stock?: Exclude<StockState, 'ok'>
}

type ProductList = { products: ProductListItem[]; page: number; limit: number }

export const PAGE_SIZE = 25

// Cache keys. They all start with "products", so invalidating ['products']
// refreshes lists and details at once.
export const productKeys = {
  all: ['products'] as const,
  list: (q: string, page: number, filter: ProductFilter = {}) => ['products', 'list', { q, page, ...filter }] as const,
  detail: (id: string) => ['products', 'detail', id] as const,
}

// useProducts fetches one page of the list. With q it uses the API's
// typo-tolerant search (pg_trgm: "scew" finds "Screw"). The filters narrow it
// by site, category and stock state, on the API side so pages stay right.
export function useProducts(q: string, page: number, filter: ProductFilter = {}) {
  return useQuery({
    queryKey: productKeys.list(q, page, filter),
    queryFn: () => {
      // URLSearchParams builds "?q=...&page=..." and escapes odd characters.
      const params = new URLSearchParams({ page: String(page), limit: String(PAGE_SIZE) })
      if (q) params.set('q', q)
      if (filter.siteId) params.set('site_id', filter.siteId)
      if (filter.categoryId) params.set('category_id', filter.categoryId)
      if (filter.stock) params.set('stock', filter.stock)
      return api<ProductList>(`/products?${params}`)
    },
    // While the new page arrives, keep showing the previous one instead of a
    // "Loading…" that makes the table jump.
    placeholderData: keepPreviousData,
  })
}

// With an empty id the query waits (enabled: false): the movements form uses
// it before a product has been scanned.
export function useProduct(id: string) {
  return useQuery({
    queryKey: productKeys.detail(id),
    queryFn: () => api<ProductDetail>(`/products/${id}`),
    enabled: id !== '',
  })
}

// findByCode asks for the product with that exact SKU or barcode.
// It is not a hook because it is used once, when Enter is pressed in the search box.
export function findByCode(code: string) {
  return api<Product>(`/products/code/${encodeURIComponent(code)}`)
}

export function useCreateProduct() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: ProductInput) => api<Product>('/products', { method: 'POST', body: input }),
    // There is a new product: the cached lists are out of date.
    onSuccess: () => queryClient.invalidateQueries({ queryKey: productKeys.all }),
  })
}

export function useUpdateProduct(id: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: ProductInput) => api<Product>(`/products/${id}`, { method: 'PUT', body: input }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: productKeys.all }),
  })
}

// useSetSiteMinStock sets the minimum of the product at one site, or clears
// it (min_stock null) so the site uses the product's. Admin only.
export function useSetSiteMinStock(productId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ siteId, minStock }: { siteId: string; minStock: number | null }) =>
      api<ProductDetail>(`/products/${productId}/sites/${siteId}/min-stock`, {
        method: 'PUT',
        body: { min_stock: minStock },
      }),
    onSuccess: (detail) => {
      queryClient.setQueryData(productKeys.detail(productId), detail)
      // A new minimum can open or close an alert. The API checks it in the
      // background a moment later; the alerts list also refreshes on its poll.
      queryClient.invalidateQueries({ queryKey: ['alerts'] })
    },
  })
}

// stockStatus says how a stock level compares with the minimum stock. It is
// the same rule the API uses for alerts: at the minimum or below is low, and
// a minimum of 0 means "no minimum".
export type StockStatus = 'out' | 'low' | 'ok'

export function stockStatus(quantity: number, min: number): StockStatus {
  if (quantity <= 0) return 'out'
  if (min > 0 && quantity <= min) return 'low'
  return 'ok'
}
