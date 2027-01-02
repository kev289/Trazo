import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useProducts } from '@/features/products/api'
import type { PurchaseItem } from '@/features/purchases/api'
import { useDebounce } from '@/hooks/useDebounce'
import { ui } from '@/lib/ui'

// A search to add a product that is not on the list (one without an alert,
// or one removed by mistake). It is added with quantity 1, to edit in its row.
export function AddPurchaseItem({
  items,
  busy,
  onAdd,
}: {
  items: PurchaseItem[]
  busy: boolean
  onAdd: (productId: string) => void
}) {
  const { t } = useTranslation()
  const [q, setQ] = useState('')
  const search = useDebounce(q.trim(), 250)
  const results = useProducts(search, 1)
  const onList = new Set(items.map((i) => i.product_id))
  const found = search ? (results.data?.products ?? []).filter((p) => !onList.has(p.id)).slice(0, 6) : []

  return (
    <div className="mt-6">
      <div className={ui.field}>
        <label htmlFor="purchase-add">{t('purchases.add.label')}</label>
        <input
          id="purchase-add"
          type="search"
          autoComplete="off"
          placeholder={t('purchases.add.placeholder')}
          value={q}
          onChange={(e) => setQ(e.target.value)}
        />
      </div>
      {found.length > 0 && (
        <ul className="m-0 grid list-none gap-1 p-0" aria-label={t('purchases.add.results')}>
          {found.map((p) => (
            <li key={p.id} className="flex items-center justify-between gap-3 border-b border-line py-2">
              <span>
                <span className="font-mono text-muted">{p.sku}</span> {p.name}
              </span>
              <button
                type="button"
                className={ui.button('default', 'small')}
                disabled={busy}
                aria-label={t('purchases.add.addLabel', { product: p.name })}
                onClick={() => {
                  onAdd(p.id)
                  setQ('')
                }}
              >
                {t('purchases.add.add')}
              </button>
            </li>
          ))}
        </ul>
      )}
      {search && results.isSuccess && found.length === 0 && <p className={ui.fieldHint}>{t('purchases.add.none')}</p>}
    </div>
  )
}
