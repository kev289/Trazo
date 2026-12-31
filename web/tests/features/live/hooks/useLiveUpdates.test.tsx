import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, renderHook } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { FLUSH_MS, useLiveUpdates } from '@/features/live/hooks/useLiveUpdates'

// A fake WebSocket the test drives by hand: open it, send it a message, drop it.
class FakeSocket {
  static all: FakeSocket[] = []
  url: string
  closedWith: number | undefined
  onopen: (() => void) | null = null
  onmessage: ((m: { data: unknown }) => void) | null = null
  onclose: (() => void) | null = null

  constructor(url: string) {
    this.url = url
    FakeSocket.all.push(this)
  }
  close(code?: number) {
    this.closedWith = code
  }
  // What the server does:
  open() {
    act(() => this.onopen?.())
  }
  send(event: unknown) {
    act(() => this.onmessage?.({ data: typeof event === 'string' ? event : JSON.stringify(event) }))
  }
  drop() {
    act(() => this.onclose?.())
  }
}

const latest = () => FakeSocket.all[FakeSocket.all.length - 1]

function stockChanged(productId: string) {
  return { type: 'stock.changed', data: { product_id: productId, type: 'out', levels: [{ site_id: 's1', quantity: 3 }] } }
}

function setup() {
  const queryClient = new QueryClient()
  const invalidate = vi.spyOn(queryClient, 'invalidateQueries').mockResolvedValue()
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  )
  const hook = renderHook(() => useLiveUpdates('ws://test/api/ws'), { wrapper })
  const keys = () => invalidate.mock.calls.map(([filters]) => filters?.queryKey)
  return { ...hook, invalidate, keys }
}

describe('useLiveUpdates', () => {
  beforeEach(() => {
    FakeSocket.all = []
    vi.stubGlobal('WebSocket', FakeSocket)
    vi.useFakeTimers()
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  it('connects and says when it is live', () => {
    const { result } = setup()
    expect(latest().url).toBe('ws://test/api/ws')
    expect(result.current).toBe('connecting')
    latest().open()
    expect(result.current).toBe('live')
  })

  it('refreshes the product and the history when its stock changes', () => {
    const { keys } = setup()
    latest().open()
    latest().send(stockChanged('p1'))
    expect(keys()).toEqual([]) // waits a moment to group events

    act(() => vi.advanceTimersByTime(FLUSH_MS))
    expect(keys()).toEqual([['products', 'detail', 'p1'], ['movements']])
  })

  it('groups a burst of events into one refresh per product', () => {
    const { keys } = setup()
    latest().open()
    latest().send(stockChanged('p1'))
    latest().send(stockChanged('p1'))
    latest().send(stockChanged('p2'))
    act(() => vi.advanceTimersByTime(FLUSH_MS))

    expect(keys()).toEqual([['products', 'detail', 'p1'], ['products', 'detail', 'p2'], ['movements']])
  })

  it('refreshes the alerts list when an alert opens, changes or resolves', () => {
    const { keys } = setup()
    latest().open()
    latest().send({ type: 'alert.opened', data: { alert_id: 'a1', product_id: 'p1', site_id: 's1', quantity: 3, min_stock: 5 } })
    latest().send({ type: 'alert.resolved', data: { alert_id: 'a2', product_id: 'p2', site_id: 's1', quantity: 9, min_stock: 5 } })
    act(() => vi.advanceTimersByTime(FLUSH_MS))
    expect(keys()).toEqual([['alerts']])
  })

  it('ignores events it does not know and messages that are not JSON', () => {
    const { keys } = setup()
    latest().open()
    latest().send({ type: 'comment.created', data: { id: 'c1' } })
    latest().send('not json')
    latest().send({ type: 'stock.changed', data: {} })
    act(() => vi.advanceTimersByTime(FLUSH_MS * 2))
    expect(keys()).toEqual([])
  })

  it('reconnects with a growing wait and refreshes everything when it is back', () => {
    vi.spyOn(Math, 'random').mockReturnValue(1) // no jitter: 1 s, 2 s, 4 s...
    const { result, keys } = setup()
    latest().open()

    latest().drop()
    expect(result.current).toBe('reconnecting')
    act(() => vi.advanceTimersByTime(999))
    expect(FakeSocket.all).toHaveLength(1)
    act(() => vi.advanceTimersByTime(1))
    expect(FakeSocket.all).toHaveLength(2)

    // The second try fails before opening: the wait doubles.
    latest().drop()
    act(() => vi.advanceTimersByTime(1999))
    expect(FakeSocket.all).toHaveLength(2)
    act(() => vi.advanceTimersByTime(1))
    expect(FakeSocket.all).toHaveLength(3)

    latest().open()
    expect(result.current).toBe('live')
    // Whatever changed while it was down is fetched again.
    expect(keys()).toEqual([['products'], ['movements'], ['alerts']])

    // Once it was open again, the next drop starts from 1 s.
    latest().drop()
    act(() => vi.advanceTimersByTime(1000))
    expect(FakeSocket.all).toHaveLength(4)
  })

  it('does not refresh everything on the first connection', () => {
    const { keys } = setup()
    latest().open()
    expect(keys()).toEqual([])
  })

  it('reconnects at once when the network comes back', () => {
    setup()
    latest().open()
    latest().drop()
    act(() => {
      window.dispatchEvent(new Event('online'))
    })
    expect(FakeSocket.all).toHaveLength(2)
  })

  it('closes the socket and stops reconnecting when the app leaves', () => {
    const { unmount } = setup()
    const socket = latest()
    socket.open()
    unmount()
    expect(socket.closedWith).toBe(1000)

    socket.drop()
    act(() => vi.advanceTimersByTime(60_000))
    expect(FakeSocket.all).toHaveLength(1)
  })
})
