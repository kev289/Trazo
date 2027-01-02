import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { CloseIcon } from '@/components/ui/Icons'
import { useItemEditor } from '@/features/purchases/hooks/useItemEditor'
import type { PurchaseItem } from '@/features/purchases/api'
import { formatNumber } from '@/lib/format'
import { cx, ui } from '@/lib/ui'

// One product on a list. What the row shows depends on the list:
//   edit     the quantity and the supplier can be changed (saved on leaving
//            the field or with Enter), and the product can be removed.
//   receive  one input: how much arrived.
//   closed   read only, with what arrived.
type Props =
  | { mode: 'edit'; item: PurchaseItem; busy: boolean; onSave: (v: { id: string; quantity: number; supplier: string | null }) => void; onRemove: () => void }
  | { mode: 'receive'; item: PurchaseItem; value: string; invalid: boolean; onChange: (value: string) => void }
  | { mode: 'closed'; item: PurchaseItem }

const inputClass = 'h-10 w-24 text-right font-display font-semibold tabular-nums'

export function PurchaseItemRow(props: Props) {
  const { t } = useTranslation()
  const { item } = props

  return (
    <tr>
      <td>
        <Link to={`/products/${item.product_id}`}>{item.product_name}</Link>
        <div className="font-mono text-sm text-muted">{item.sku}</div>
      </td>
      <td className={cx(ui.numCell, 'max-md:hidden')}>
        {formatNumber(item.stock)}
        <div className="text-sm font-normal text-muted">
          {t('purchases.item.minTarget', { min: formatNumber(item.min_stock), target: formatNumber(item.target_stock) })}
        </div>
      </td>
      {props.mode === 'edit' && <EditCells {...props} />}
      {props.mode === 'receive' && (
        <>
          <td className={ui.numCell}>
            {formatNumber(item.quantity)} {item.unit}
          </td>
          <td className={ui.numCell}>
            <input
              className={inputClass}
              inputMode="decimal"
              aria-label={t('purchases.receive.arrivedLabel', { product: item.product_name })}
              aria-invalid={props.invalid ? true : undefined}
              value={props.value}
              onChange={(e) => props.onChange(e.target.value)}
            />
          </td>
        </>
      )}
      {props.mode === 'closed' && (
        <>
          <td className={ui.numCell}>
            {formatNumber(item.quantity)} {item.unit}
          </td>
          <td className={ui.numCell}>{item.received_quantity === null ? '—' : formatNumber(item.received_quantity)}</td>
        </>
      )}
    </tr>
  )
}

function EditCells({ item, busy, onSave, onRemove }: Extract<Props, { mode: 'edit' }>) {
  const { t } = useTranslation()
  const editor = useItemEditor(item)

  function save() {
    if (editor.changed) onSave(editor.value)
  }

  return (
    <>
      <td className={ui.numCell}>
        <input
          className={inputClass}
          inputMode="decimal"
          aria-label={t('purchases.item.quantityLabel', { product: item.product_name })}
          aria-invalid={editor.quantityError ? true : undefined}
          value={editor.quantity}
          disabled={busy}
          onChange={(e) => editor.setQuantity(e.target.value)}
          onBlur={save}
          onKeyDown={(e) => {
            if (e.key === 'Enter') save()
            if (e.key === 'Escape') editor.reset()
          }}
        />
        <div className="mt-1 text-sm font-normal text-muted">{item.unit}</div>
      </td>
      <td>
        <div className="flex items-center gap-2">
          <input
            className="h-10 min-w-0 flex-1"
            aria-label={t('purchases.item.supplierLabel', { product: item.product_name })}
            placeholder={t('purchases.noSupplier')}
            value={editor.supplier}
            disabled={busy}
            maxLength={120}
            onChange={(e) => editor.setSupplier(e.target.value)}
            onBlur={save}
            onKeyDown={(e) => {
              if (e.key === 'Enter') save()
              if (e.key === 'Escape') editor.reset()
            }}
          />
          <button
            type="button"
            className={ui.iconButtonSmall}
            aria-label={t('purchases.item.remove', { product: item.product_name })}
            disabled={busy}
            onClick={onRemove}
          >
            <CloseIcon />
          </button>
        </div>
      </td>
    </>
  )
}
