// useLiveUpdates keeps a WebSocket open with the API while the person is
// signed in, and refreshes the screens when the stock changes somewhere else
// (another operator, a kiosk, another tab).
//
// What it does with each "stock.changed" event: it invalidates the cached
// data that shows that stock (the product's detail and the movement history),
// and TanStack Query asks for it again only if a screen is showing it. It does
// not write the numbers of the event straight into the cache: two movements
// committed at almost the same time can arrive in either order, and a refetch
// always ends with what the database has.
//
// An "alert.opened", "alert.updated" or "alert.resolved" event invalidates the
// alerts list (the alerts page and the badge on the dock).
//
// Events that arrive close together are grouped (FLUSH_MS), so a burst of
// scans at a kiosk causes one refetch per product, not one per scan.
//
// While the socket is down nothing arrives, so when it comes back everything
// stock-related is invalidated: whatever changed meanwhile is fetched again.
import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { alertKeys } from '@/features/alerts/api'
import { movementKeys } from '@/features/movements/api'
import { productKeys } from '@/features/products/api'
import { liveUrl, parseEvent, reconnectDelay } from '@/features/live/socket'

export type LiveStatus = 'connecting' | 'live' | 'reconnecting'

export const FLUSH_MS = 300

export function useLiveUpdates(url: string = liveUrl()): LiveStatus {
  const queryClient = useQueryClient()
  const [status, setStatus] = useState<LiveStatus>('connecting')

  useEffect(() => {
    let socket: WebSocket | null = null
    let attempt = 0
    let hasBeenOpen = false
    let stopped = false
    let retryTimer: ReturnType<typeof setTimeout> | undefined
    let flushTimer: ReturnType<typeof setTimeout> | undefined
    const pendingProducts = new Set<string>()
    let pendingAlerts = false

    function flush() {
      flushTimer = undefined
      for (const id of pendingProducts) {
        queryClient.invalidateQueries({ queryKey: productKeys.detail(id) })
      }
      if (pendingProducts.size > 0) {
        pendingProducts.clear()
        queryClient.invalidateQueries({ queryKey: movementKeys.all })
      }
      if (pendingAlerts) {
        pendingAlerts = false
        queryClient.invalidateQueries({ queryKey: alertKeys.all })
      }
    }

    function connect() {
      retryTimer = undefined
      socket = new WebSocket(url)

      socket.onopen = () => {
        if (hasBeenOpen) {
          // Back after a drop: refetch what may have changed meanwhile.
          queryClient.invalidateQueries({ queryKey: productKeys.all })
          queryClient.invalidateQueries({ queryKey: movementKeys.all })
          queryClient.invalidateQueries({ queryKey: alertKeys.all })
        }
        hasBeenOpen = true
        attempt = 0
        setStatus('live')
      }

      socket.onmessage = (message: MessageEvent) => {
        const event = parseEvent(message.data)
        if (event?.type.startsWith('alert.')) {
          pendingAlerts = true
          flushTimer ??= setTimeout(flush, FLUSH_MS)
          return
        }
        if (event?.type !== 'stock.changed') return
        const { product_id } = (event as { data: { product_id?: unknown } }).data ?? {}
        if (typeof product_id !== 'string') return
        pendingProducts.add(product_id)
        flushTimer ??= setTimeout(flush, FLUSH_MS)
      }

      // onclose comes after onerror too, so reconnecting only here is enough.
      socket.onclose = () => {
        socket = null
        if (stopped) return
        setStatus('reconnecting')
        retryTimer = setTimeout(connect, reconnectDelay(attempt++))
      }
    }

    // When the network comes back, there is no point waiting for the timer.
    function onOnline() {
      if (socket || stopped) return
      clearTimeout(retryTimer)
      connect()
    }

    connect()
    window.addEventListener('online', onOnline)

    return () => {
      stopped = true
      window.removeEventListener('online', onOnline)
      clearTimeout(retryTimer)
      clearTimeout(flushTimer)
      socket?.close(1000)
    }
  }, [queryClient, url])

  return status
}
