// Idempotency keys for movements.
//
// Each movement travels with a random key. If the network fails after the API
// saved it and the browser sends it again, the API sees the same key and does
// not count it twice (see api/internal/movements/repo.go).

// newIdempotencyKey returns a random UUID v4.
//
// crypto.randomUUID only exists on secure pages (https or localhost). An
// industrial terminal that opens Trazo over plain http on the plant's network
// would not have it, so there is a fallback with crypto.getRandomValues, which
// works everywhere.
export function newIdempotencyKey(): string {
  if (typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  bytes[6] = (bytes[6] & 0x0f) | 0x40 // version 4
  bytes[8] = (bytes[8] & 0x3f) | 0x80 // RFC 4122 variant
  const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
}
