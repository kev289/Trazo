// Everything the frontend knows about the movements API: types, cache keys and
// TanStack Query hooks.
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/lib/api'
import { productKeys } from '@/features/products/api'

export type MovementType = 'in' | 'out' | 'adjustment' | 'transfer'

// One row of the history. quantity carries its sign: + came in, - went out.
export type Movement = {
  id: string
  product_id: string
  site_id: string
  user_id: string
  type: MovementType
  quantity: number
  note: string | null
  transfer_id: string | null
  created_at: string
}

export type HistoryItem = Movement & {
  product_sku: string
  product_name: string
  product_unit: string
  site_name: string
  user_name: string
  counterpart_site_name: string | null // the other site of a transfer
}

export type History = { movements: HistoryItem[]; page: number; limit: number; has_more: boolean }

// Body of POST /movements. For "in" and "out" quantity is always positive;
// for "adjustment" it carries its sign.
export type MovementInput = {
  product_id: string
  site_id: string | null
  type: Exclude<MovementType, 'transfer'>
  quantity: number
  note: string | null
  idempotency_key: string
}

export type TransferInput = {
  product_id: string
  from_site_id: string | null
  to_site_id: string
  quantity: number
  note: string | null
  idempotency_key: string
}

export type MovementResult = { movement: Movement; stock: number; replayed: boolean }

export type TransferResult = {
  transfer_id: string
  out: Movement
  in: Movement
  from_stock: number
  to_stock: number
  replayed: boolean
}

export type HistoryFilter = {
  productId?: string
  siteId?: string
  from?: string // RFC 3339
  to?: string // RFC 3339, exclusive
  page: number
  limit?: number // HISTORY_PAGE_SIZE if not given; the API allows up to 100
}

export const HISTORY_PAGE_SIZE = 20

export const movementKeys = {
  all: ['movements'] as const,
  history: (filter: HistoryFilter) => ['movements', 'history', filter] as const,
}

export function useHistory(filter: HistoryFilter, { enabled = true } = {}) {
  return useQuery({
    queryKey: movementKeys.history(filter),
    queryFn: () => {
      const params = new URLSearchParams({ page: String(filter.page), limit: String(filter.limit ?? HISTORY_PAGE_SIZE) })
      if (filter.productId) params.set('product_id', filter.productId)
      if (filter.siteId) params.set('site_id', filter.siteId)
      if (filter.from) params.set('from', filter.from)
      if (filter.to) params.set('to', filter.to)
      return api<History>(`/movements?${params}`)
    },
    placeholderData: keepPreviousData,
    enabled,
  })
}

// After a movement, two things are out of date in the cache: the history and
// the stock that the product screens show. Invalidating both makes every
// screen that shows them ask again.
function useInvalidateAfterMovement() {
  const queryClient = useQueryClient()
  return () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: movementKeys.all }),
      queryClient.invalidateQueries({ queryKey: productKeys.all }),
    ])
}

export function useRecordMovement() {
  const invalidate = useInvalidateAfterMovement()
  return useMutation({
    mutationFn: (input: MovementInput) => api<MovementResult>('/movements', { method: 'POST', body: input }),
    onSuccess: invalidate,
  })
}

export function useTransfer() {
  const invalidate = useInvalidateAfterMovement()
  return useMutation({
    mutationFn: (input: TransferInput) => api<TransferResult>('/transfers', { method: 'POST', body: input }),
    onSuccess: invalidate,
  })
}

// dayRange turns the days picked in <input type="date"> (YYYY-MM-DD) into
// times in the person's own time zone: from the start of "from" to the end
// of "to". The API gets exact times and never has to guess a time zone.
export function dayRange(fromDay: string, toDay: string): { from?: string; to?: string } {
  const range: { from?: string; to?: string } = {}
  if (fromDay) range.from = startOfDay(fromDay).toISOString()
  if (toDay) {
    const end = startOfDay(toDay)
    end.setDate(end.getDate() + 1) // "to" is exclusive: the next day at 00:00
    range.to = end.toISOString()
  }
  return range
}

function startOfDay(day: string) {
  const [y, m, d] = day.split('-').map(Number)
  return new Date(y, m - 1, d) // local time, 00:00
}
