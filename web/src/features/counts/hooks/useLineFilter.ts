import { useState } from 'react'
import type { CountLine } from '@/features/counts/api'

export type LineFilter = 'all' | 'pending' | 'differences'

// Which lines the counting screen shows: every one, the ones nobody has
// counted yet, or the ones whose count differs from the stock.
export function useLineFilter(lines: CountLine[]) {
  const [filter, setFilter] = useState<LineFilter>('all')
  const visible = lines.filter((l) =>
    filter === 'pending' ? l.counted_quantity === null : filter === 'differences' ? (l.difference ?? 0) !== 0 : true,
  )
  return { filter, setFilter, visible }
}
