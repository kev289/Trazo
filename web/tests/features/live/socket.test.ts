import { describe, expect, it } from 'vitest'
import { MAX_DELAY_MS, liveUrl, parseEvent, reconnectDelay } from '@/features/live/socket'

describe('liveUrl', () => {
  it('uses wss on https and ws on http, through /api', () => {
    expect(liveUrl({ protocol: 'https:', host: 'app.trazo.io' })).toBe('wss://app.trazo.io/api/ws')
    expect(liveUrl({ protocol: 'http:', host: 'localhost:5173' })).toBe('ws://localhost:5173/api/ws')
  })
})

describe('reconnectDelay', () => {
  it('doubles from 1 s up to 30 s', () => {
    const top = () => 1
    expect([0, 1, 2, 3, 4, 5, 10].map((n) => reconnectDelay(n, top))).toEqual([
      1000, 2000, 4000, 8000, 16000, 30000, MAX_DELAY_MS,
    ])
  })

  it('waits between half and all of it, so screens do not come back all at once', () => {
    expect(reconnectDelay(2, () => 0)).toBe(2000)
    expect(reconnectDelay(2, () => 0.5)).toBe(3000)
  })
})

describe('parseEvent', () => {
  it('reads an event and ignores anything else', () => {
    expect(parseEvent('{"type":"stock.changed","data":{}}')).toEqual({ type: 'stock.changed', data: {} })
    expect(parseEvent('nope')).toBeNull()
    expect(parseEvent('{"data":1}')).toBeNull()
    expect(parseEvent('null')).toBeNull()
    expect(parseEvent(new ArrayBuffer(2))).toBeNull()
  })
})
