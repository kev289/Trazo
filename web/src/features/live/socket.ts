// Small pure helpers of the live connection, kept apart so they are easy to test.

// liveUrl is the address of the API's WebSocket. It goes through the same
// /api as every request, so the session cookie travels with it (in
// development Vite forwards it to the Go API; see vite.config.ts).
export function liveUrl(location: Pick<Location, 'protocol' | 'host'> = window.location): string {
  const scheme = location.protocol === 'https:' ? 'wss:' : 'ws:'
  return `${scheme}//${location.host}/api/ws`
}

export const MIN_DELAY_MS = 1_000
export const MAX_DELAY_MS = 30_000

// reconnectDelay says how long to wait before reconnecting attempt number n
// (0 = the first retry): 1 s, 2 s, 4 s ... up to 30 s, each one a random
// value between half and all of it ("jitter"). When the server restarts, every
// open screen loses its socket at the same moment; without the jitter they
// would all come back at the same moment too.
export function reconnectDelay(attempt: number, random: () => number = Math.random): number {
  const ceiling = Math.min(MAX_DELAY_MS, MIN_DELAY_MS * 2 ** attempt)
  return Math.round(ceiling / 2 + (ceiling / 2) * random())
}

// The events the API sends. Types the frontend does not know are ignored, so
// a newer API never breaks an older screen.
export type StockChangedEvent = {
  type: 'stock.changed'
  data: {
    product_id: string
    type: 'in' | 'out' | 'adjustment' | 'transfer'
    levels: { site_id: string; quantity: number }[]
  }
}

export type LiveEvent = StockChangedEvent | { type: string; data?: unknown }

// parseEvent reads a message; null if it is not an event.
export function parseEvent(raw: unknown): LiveEvent | null {
  if (typeof raw !== 'string') return null
  try {
    const value: unknown = JSON.parse(raw)
    if (value && typeof value === 'object' && typeof (value as { type?: unknown }).type === 'string') {
      return value as LiveEvent
    }
  } catch {
    // Not JSON: ignored.
  }
  return null
}
