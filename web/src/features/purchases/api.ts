// The purchase lists API: one open list per site, built from its stock
// alerts, edited, exported and received. Admin only.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from '@/lib/api'
import { currentLanguage } from '@/i18n'

export type PurchaseStatus = 'open' | 'received' | 'cancelled'

export type PurchaseSummary = {
  id: string
  site_id: string
  site_name: string
  status: PurchaseStatus
  created_at: string
  created_by_name: string
  closed_at: string | null
  item_count: number
}

export type PurchaseItem = {
  id: string
  product_id: string
  sku: string
  product_name: string
  unit: string
  supplier: string | null
  quantity: number
  received_quantity: number | null
  movement_id: string | null
  // The product's numbers at the list's site right now.
  stock: number
  min_stock: number
  target_stock: number
}

export type PurchaseList = Omit<PurchaseSummary, 'item_count'> & {
  closed_by_name: string | null
  items: PurchaseItem[]
}

export type ExportFormat = 'xlsx' | 'csv' | 'pdf'

export const purchaseKeys = {
  all: ['purchases'] as const,
  lists: () => [...purchaseKeys.all, 'lists'] as const,
  detail: (id: string) => [...purchaseKeys.all, 'detail', id] as const,
}

export function usePurchaseLists() {
  return useQuery({
    queryKey: purchaseKeys.lists(),
    queryFn: () => api<{ lists: PurchaseSummary[] }>('/purchase-lists').then((r) => r.lists),
  })
}

export function usePurchaseList(id: string) {
  return useQuery({
    queryKey: purchaseKeys.detail(id),
    queryFn: () => api<PurchaseList>(`/purchase-lists/${id}`),
  })
}

// Every change answers with the whole list, which goes straight into its
// cache; the summaries are refetched for their counts.
function useListMutation<V>(fn: (vars: V) => Promise<PurchaseList>) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSuccess: (list) => {
      queryClient.setQueryData(purchaseKeys.detail(list.id), list)
      queryClient.invalidateQueries({ queryKey: purchaseKeys.lists() })
    },
  })
}

export function useCreatePurchaseList() {
  return useListMutation((siteId: string) =>
    api<PurchaseList>('/purchase-lists', { method: 'POST', body: { site_id: siteId } }),
  )
}

// openListId reads the list that is already open from a "purchase_list_open"
// conflict, so the screen can go there.
export function openListId(error: unknown): string | null {
  return error instanceof ApiError && error.code === 'purchase_list_open' ? (error.details.list_id ?? null) : null
}

export function useAddPurchaseItem(listId: string) {
  return useListMutation((item: { product_id: string; quantity: number }) =>
    api<PurchaseList>(`/purchase-lists/${listId}/items`, { method: 'POST', body: item }),
  )
}

export function useUpdatePurchaseItem(listId: string) {
  return useListMutation(({ id, quantity, supplier }: { id: string; quantity: number; supplier: string | null }) =>
    api<PurchaseList>(`/purchase-lists/${listId}/items/${id}`, { method: 'PUT', body: { quantity, supplier } }),
  )
}

export function useDeletePurchaseItem(listId: string) {
  return useListMutation((itemId: string) =>
    api<PurchaseList>(`/purchase-lists/${listId}/items/${itemId}`, { method: 'DELETE' }),
  )
}

// Receiving adds stock, so the products and the history are refetched too.
export function useReceivePurchaseList(listId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (items: { item_id: string; quantity: number }[]) =>
      api<PurchaseList>(`/purchase-lists/${listId}/receive`, { method: 'POST', body: { items } }),
    onSuccess: (list) => {
      queryClient.setQueryData(purchaseKeys.detail(list.id), list)
      queryClient.invalidateQueries({ queryKey: purchaseKeys.lists() })
      queryClient.invalidateQueries({ queryKey: ['products'] })
      queryClient.invalidateQueries({ queryKey: ['movements'] })
      queryClient.invalidateQueries({ queryKey: ['alerts'] })
    },
  })
}

export function useCancelPurchaseList(listId: string) {
  return useListMutation(() => api<PurchaseList>(`/purchase-lists/${listId}/cancel`, { method: 'POST' }))
}

// exportUrl is the address of a file export. The browser downloads it by
// itself (Content-Disposition: attachment), with the session cookie.
// supplier: undefined = every item, '' = the items without a supplier.
export function exportUrl(listId: string, format: ExportFormat, supplier?: string) {
  const params = new URLSearchParams({ format, lang: currentLanguage() })
  const tz = Intl.DateTimeFormat().resolvedOptions().timeZone
  if (tz) params.set('tz', tz)
  if (supplier !== undefined) params.set('supplier', supplier)
  return `/api/purchase-lists/${listId}/export?${params.toString()}`
}

// groupBySupplier keeps the API's order (by supplier, none last) and splits
// the items where the supplier changes.
export function groupBySupplier(items: PurchaseItem[]) {
  const groups: { supplier: string | null; items: PurchaseItem[] }[] = []
  for (const item of items) {
    const last = groups[groups.length - 1]
    if (last && last.supplier === item.supplier) last.items.push(item)
    else groups.push({ supplier: item.supplier, items: [item] })
  }
  return groups
}
