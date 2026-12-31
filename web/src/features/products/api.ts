// Everything the frontend knows about the products API: types, cache keys and
// TanStack Query hooks.
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '../../lib/api'

export type Product = {
  id: string
  category_id: string | null
  sku: string
  name: string
  unit: string
  attributes: Record<string, unknown>
  min_stock: number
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
  supplier: string | null
  barcode: string | null
}

type ProductList = { products: Product[]; page: number; limit: number }

export const PAGE_SIZE = 25

// Cache keys. They all start with "products", so invalidating ['products']
// refreshes lists and details at once.
export const productKeys = {
  all: ['products'] as const,
  list: (q: string, page: number) => ['products', 'list', { q, page }] as const,
  detail: (id: string) => ['products', 'detail', id] as const,
}

// useProducts fetches one page of the list. With q it uses the API's
// typo-tolerant search (pg_trgm: "scew" finds "Screw").
export function useProducts(q: string, page: number) {
  return useQuery({
    queryKey: productKeys.list(q, page),
    queryFn: () => {
      // URLSearchParams builds "?q=...&page=..." and escapes odd characters.
      const params = new URLSearchParams({ page: String(page), limit: String(PAGE_SIZE) })
      if (q) params.set('q', q)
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

// stockStatus says how a stock level compares with the minimum stock.
export type StockStatus = 'out' | 'low' | 'ok'

export function stockStatus(quantity: number, min: number): StockStatus {
  if (quantity <= 0) return 'out'
  if (quantity < min) return 'low'
  return 'ok'
}
