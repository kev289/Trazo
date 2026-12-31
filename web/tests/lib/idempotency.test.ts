import { describe, expect, it } from 'vitest'
import { newIdempotencyKey } from '@/lib/idempotency'

const UUID_V4 = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/

describe('newIdempotencyKey', () => {
  it('returns a different UUID v4 each time', () => {
    const a = newIdempotencyKey()
    const b = newIdempotencyKey()
    expect(a).toMatch(UUID_V4)
    expect(b).not.toBe(a)
  })

  it('still works on a page without crypto.randomUUID (plain http)', () => {
    // Simulate a browser where randomUUID does not exist at all.
    const original = crypto.randomUUID
    Object.defineProperty(crypto, 'randomUUID', { value: undefined, configurable: true })
    try {
      expect(newIdempotencyKey()).toMatch(UUID_V4)
    } finally {
      Object.defineProperty(crypto, 'randomUUID', { value: original, configurable: true })
    }
  })
})
