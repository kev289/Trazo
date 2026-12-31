// useTodayMovements gives the kiosk the movements recorded today at its site,
// newest first. The kiosk's live connection (useLiveUpdates) invalidates the
// history when the stock changes anywhere, so this list keeps itself up to date.
import { useEffect, useState } from 'react'
import { dayRange, useHistory } from '@/features/movements/api'

export const TODAY_LIMIT = 50

// today is the day on this device, as YYYY-MM-DD.
function today() {
  const now = new Date()
  const two = (n: number) => String(n).padStart(2, '0')
  return `${now.getFullYear()}-${two(now.getMonth() + 1)}-${two(now.getDate())}`
}

// useToday changes by itself after midnight: a kiosk stays open for days. It
// looks at the clock every so often, which also works after the device sleeps.
function useToday() {
  const [day, setDay] = useState(today)
  useEffect(() => {
    const timer = setInterval(() => setDay(today()), 30_000)
    return () => clearInterval(timer)
  }, [])
  return day
}

export function useTodayMovements(siteId: string) {
  const day = useToday()
  const query = useHistory({ siteId, ...dayRange(day, day), page: 1, limit: TODAY_LIMIT })
  // The rows of the previous site or day, kept while the new ones load, must
  // not pass for these.
  const stale = query.isPlaceholderData

  return {
    movements: stale ? [] : (query.data?.movements ?? []),
    hasMore: !stale && (query.data?.has_more ?? false),
    pending: query.isPending || stale,
    error: query.isError ? query.error : null,
    retry: () => void query.refetch(),
  }
}
