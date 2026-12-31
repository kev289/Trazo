// Minimum stock alerts. The server opens and resolves them by itself (a
// worker in the API); the app only lists them and acknowledges them.
//
// The list stays fresh through the WebSocket: an "alert.*" event invalidates
// alertKeys.all (see features/live/hooks/useLiveUpdates.ts). Polling every 2
// minutes is only the fallback for a socket that is down.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/lib/api'

export type Alert = {
  id: string
  product_id: string
  sku: string
  product_name: string
  unit: string
  site_id: string
  site_name: string
  quantity: number
  min_stock: number
  opened_at: string
  updated_at: string
  acknowledged_at: string | null
  acknowledged_by_name: string | null
}

export type AlertList = {
  alerts: Alert[]
  active: number
  unacknowledged: number
}

export const alertKeys = {
  all: ['alerts'] as const,
}

export const ALERTS_POLL_MS = 2 * 60_000

// useAlerts is the list for the alerts screen and the count for the dock's
// badge: both read the same cache, so only one request goes out.
export function useAlerts() {
  return useQuery({
    queryKey: alertKeys.all,
    queryFn: () => api<AlertList>('/alerts'),
    refetchInterval: ALERTS_POLL_MS,
  })
}

export function useAcknowledgeAlert() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api(`/alerts/${id}/acknowledge`, { method: 'POST' }),
    onSettled: () => queryClient.invalidateQueries({ queryKey: alertKeys.all }),
  })
}
