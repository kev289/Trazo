import { describe, expect, it } from 'vitest'
import { exportUrl, groupBySupplier, openListId, type PurchaseItem } from '@/features/purchases/api'
import { ApiError } from '@/lib/api'

const item = (id: string, supplier: string | null): PurchaseItem => ({
  id,
  product_id: id,
  sku: id,
  product_name: id,
  unit: 'und',
  supplier,
  quantity: 1,
  received_quantity: null,
  movement_id: null,
  stock: 0,
  min_stock: 1,
  target_stock: 2,
})

describe('purchases api helpers', () => {
  it('groups the items where the supplier changes', () => {
    const groups = groupBySupplier([item('a', 'Norte'), item('b', 'Norte'), item('c', 'Sur'), item('d', null)])
    expect(groups.map((g) => [g.supplier, g.items.length])).toEqual([
      ['Norte', 2],
      ['Sur', 1],
      [null, 1],
    ])
  })

  it('builds the export address with the language and, if asked, one supplier', () => {
    const all = new URL(exportUrl('l1', 'xlsx'), 'http://localhost')
    expect(all.pathname).toBe('/api/purchase-lists/l1/export')
    expect(all.searchParams.get('format')).toBe('xlsx')
    expect(all.searchParams.get('lang')).toBe('es')
    expect(all.searchParams.has('supplier')).toBe(false)

    const none = new URL(exportUrl('l1', 'pdf', ''), 'http://localhost')
    expect(none.searchParams.has('supplier')).toBe(true)
    expect(none.searchParams.get('supplier')).toBe('')
  })

  it('reads the open list from a conflict', () => {
    const conflict = new ApiError(409, { code: 'purchase_list_open', details: { list_id: 'l9' } })
    expect(openListId(conflict)).toBe('l9')
    expect(openListId(new ApiError(409, { code: 'other' }))).toBeNull()
  })
})
