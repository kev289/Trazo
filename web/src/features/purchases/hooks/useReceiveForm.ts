import { useState } from 'react'
import type { PurchaseItem } from '@/features/purchases/api'

// The quantities that arrived, while the person marks a list as received.
// Every item starts with what was listed: if everything arrived, one press
// is enough. A quantity of 0 means it did not arrive.
export function useReceiveForm(items: PurchaseItem[]) {
  const [active, setActive] = useState(false)
  const [values, setValues] = useState<Record<string, string>>({})

  function start() {
    setValues(Object.fromEntries(items.map((item) => [item.id, String(item.quantity)])))
    setActive(true)
  }

  function stop() {
    setActive(false)
  }

  function set(itemId: string, value: string) {
    setValues((current) => ({ ...current, [itemId]: value }))
  }

  // "2,5" is accepted as 2.5, like in the movement form.
  const parsed = items.map((item) => ({ item_id: item.id, quantity: Number((values[item.id] ?? '').trim().replace(',', '.')) }))
  const invalid = new Set(
    parsed.filter((p, i) => (values[items[i].id] ?? '').trim() === '' || Number.isNaN(p.quantity) || p.quantity < 0).map((p) => p.item_id),
  )

  return { active, values, start, stop, set, invalid, payload: parsed, valid: invalid.size === 0 }
}
