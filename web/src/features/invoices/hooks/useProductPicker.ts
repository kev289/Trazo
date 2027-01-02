import { useState } from 'react'
import { useProducts } from '@/features/products/api'
import { useDebounce } from '@/hooks/useDebounce'

// useProductPicker is the search to say which product an invoice line is.
// It starts with the line's own description, which is usually enough.
export function useProductPicker(initial: string) {
  const [open, setOpen] = useState(false)
  const [q, setQ] = useState(initial)
  const search = useDebounce(q.trim(), 250)
  const results = useProducts(open ? search : '', 1)
  const found = open && search ? (results.data?.products ?? []).slice(0, 6) : []
  return {
    open,
    start: () => {
      setQ(initial)
      setOpen(true)
    },
    close: () => setOpen(false),
    q,
    setQ,
    found,
    searched: open && search !== '' && results.isSuccess,
  }
}
