// The physical counts API. An admin opens a count for a site (full, or a
// cycle count of one category or shelf), admins and the site's operators
// type what they count, and an admin confirms it: every difference becomes
// an adjustment movement.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from '@/lib/api'

export type CountKind = 'full' | 'cycle'
export type CountStatus = 'open' | 'confirmed' | 'cancelled'

export type CountSummary = {
  id: string
  site_id: string
  site_name: string
  kind: CountKind
  status: CountStatus
  category_name: string | null
  location_prefix: string | null
  created_at: string
  created_by_name: string
  closed_at: string | null
  line_count: number
  counted_count: number
}

export type CountLine = {
  id: string
  product_id: string
  sku: string
  product_name: string
  unit: string
  location: string | null
  expected_quantity: number
  counted_quantity: number | null
  // The stock when the line was counted, and counted - that stock.
  system_quantity: number | null
  difference: number | null
  current_quantity: number
  counted_at: string | null
  counted_by_name: string | null
  movement_id: string | null
}

export type Count = {
  id: string
  site_id: string
  site_name: string
  kind: CountKind
  status: CountStatus
  category_id: string | null
  category_name: string | null
  location_prefix: string | null
  note: string | null
  created_at: string
  created_by_name: string
  closed_at: string | null
  closed_by_name: string | null
  lines: CountLine[]
  totals: { lines: number; counted: number; with_differences: number }
}

export type NewCount = {
  site_id: string
  kind: CountKind
  category_id: string | null
  location_prefix: string | null
  note: string | null
}

export const countKeys = {
  all: ['counts'] as const,
  lists: () => [...countKeys.all, 'lists'] as const,
  detail: (id: string) => [...countKeys.all, 'detail', id] as const,
}

export function useCounts() {
  return useQuery({
    queryKey: countKeys.lists(),
    queryFn: () => api<{ counts: CountSummary[] }>('/counts').then((r) => r.counts),
  })
}

export function useCount(id: string) {
  return useQuery({ queryKey: countKeys.detail(id), queryFn: () => api<Count>(`/counts/${id}`) })
}

function useCountMutation<V>(fn: (vars: V) => Promise<Count>, touchesStock = false) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSuccess: (count) => {
      queryClient.setQueryData(countKeys.detail(count.id), count)
      queryClient.invalidateQueries({ queryKey: countKeys.lists() })
      if (touchesStock) {
        for (const key of ['products', 'movements', 'alerts']) queryClient.invalidateQueries({ queryKey: [key] })
      }
    },
  })
}

export function useCreateCount() {
  return useCountMutation((input: NewCount) => api<Count>('/counts', { method: 'POST', body: input }))
}

// openCountId reads the count that is already open from a "count_open" conflict.
export function openCountId(error: unknown): string | null {
  return error instanceof ApiError && error.code === 'count_open' ? (error.details.count_id ?? null) : null
}

export function useSetCounted(countId: string) {
  return useCountMutation(({ lineId, counted }: { lineId: string; counted: number | null }) =>
    api<Count>(`/counts/${countId}/lines/${lineId}`, { method: 'PUT', body: { counted } }),
  )
}

// useScanCount records what was counted of a product found by its code. A
// product that was not on the count is added.
export function useScanCount(countId: string) {
  return useCountMutation(({ code, counted }: { code: string; counted: number }) =>
    api<Count>(`/counts/${countId}/lines`, { method: 'POST', body: { code, counted } }),
  )
}

export function useConfirmCount(countId: string) {
  return useCountMutation(
    (uncountedAsZero: boolean) =>
      api<Count>(`/counts/${countId}/confirm`, { method: 'POST', body: { uncounted_as_zero: uncountedAsZero } }),
    true,
  )
}

export function useCancelCount(countId: string) {
  return useCountMutation(() => api<Count>(`/counts/${countId}/cancel`, { method: 'POST' }))
}

// parseQuantity reads "2,5" as 2.5, like the other forms. null for anything
// that is not a number of things (empty, text, negative).
export function parseQuantity(text: string): number | null {
  const t = text.trim().replace(',', '.')
  if (t === '') return null
  const n = Number(t)
  return Number.isNaN(n) || n < 0 ? null : n
}
