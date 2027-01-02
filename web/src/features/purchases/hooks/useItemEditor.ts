import { useState } from 'react'
import type { PurchaseItem } from '@/features/purchases/api'

// useItemEditor keeps what the person types in one row (quantity and
// supplier) and says whether it differs from what is saved, so the row
// saves only a real change.
export function useItemEditor(item: PurchaseItem) {
  const [quantity, setQuantity] = useState(String(item.quantity))
  const [supplier, setSupplier] = useState(item.supplier ?? '')

  const parsed = Number(quantity.trim().replace(',', '.'))
  const quantityError = quantity.trim() === '' || Number.isNaN(parsed) || parsed <= 0
  const cleanSupplier = supplier.trim() || null
  const changed = !quantityError && (parsed !== item.quantity || cleanSupplier !== item.supplier)

  function reset() {
    setQuantity(String(item.quantity))
    setSupplier(item.supplier ?? '')
  }

  return {
    quantity,
    supplier,
    setQuantity,
    setSupplier,
    quantityError,
    changed,
    reset,
    value: { id: item.id, quantity: parsed, supplier: cleanSupplier },
  }
}
