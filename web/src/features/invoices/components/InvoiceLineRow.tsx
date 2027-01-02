import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { parseQuantity } from '@/features/counts/api'
import type { InvoiceLine } from '@/features/invoices/api'
import { useProductPicker } from '@/features/invoices/hooks/useProductPicker'
import { formatMoney, formatNumber } from '@/lib/format'
import { cx, ui } from '@/lib/ui'

// One line of an invoice: what the supplier billed, which product of the
// catalog it is and how many of its units entered (a box of 100 is 1 on the
// invoice and 100 in the stock). While the invoice is a draft both can change.
export function InvoiceLineRow({
  line,
  currency,
  draft,
  busy,
  onChange,
}: {
  line: InvoiceLine
  currency: string
  draft: boolean
  busy: boolean
  onChange: (productId: string | null, entryQuantity: number | null) => void
}) {
  const { t } = useTranslation()
  const picker = useProductPicker(line.description)
  const saved = line.entry_quantity === null ? '' : String(line.entry_quantity)
  const [text, setText] = useState(saved)
  const invalid = text.trim() !== '' && parseQuantity(text) === null

  function saveQuantity() {
    if (invalid || text.trim() === saved) return
    onChange(line.product_id, parseQuantity(text))
  }

  const codes = [line.seller_code, line.standard_code].filter(Boolean).join(' · ')
  return (
    <tr>
      <td>
        <div>{line.description}</div>
        <div className="text-sm text-muted">
          {codes && <span className="font-mono">{codes} · </span>}
          {t('invoices.line.billed', { quantity: formatNumber(line.quantity), price: formatMoney(line.unit_price, currency) })}
        </div>
      </td>
      <td className={cx(ui.numCell, 'max-md:hidden')}>
        {formatMoney(line.line_total, currency)}
        <div className="text-sm text-muted">{t('invoices.line.tax', { percent: formatNumber(line.tax_percent), amount: formatMoney(line.tax_amount, currency) })}</div>
      </td>
      <td>
        {line.product_id ? (
          <>
            <Link to={`/products/${line.product_id}`}>{line.product_name}</Link>
            <div className="font-mono text-sm text-muted">{line.product_sku}</div>
          </>
        ) : (
          <span className="text-muted">{t('invoices.line.noProduct')}</span>
        )}
        {draft && !picker.open && (
          <div className="mt-1 flex flex-wrap gap-2">
            <button type="button" className={ui.button('default', 'small')} disabled={busy} onClick={picker.start}
              aria-label={t('invoices.line.chooseLabel', { line: line.description })}>
              {line.product_id ? t('invoices.line.change') : t('invoices.line.choose')}
            </button>
            {line.product_id && (
              <button type="button" className={ui.button('default', 'small')} disabled={busy} onClick={() => onChange(null, line.entry_quantity)}
                aria-label={t('invoices.line.clearLabel', { line: line.description })}>
                {t('invoices.line.clear')}
              </button>
            )}
          </div>
        )}
        {draft && picker.open && (
          <div className="mt-2">
            <input
              type="search"
              autoFocus
              autoComplete="off"
              aria-label={t('invoices.line.searchLabel', { line: line.description })}
              placeholder={t('invoices.line.searchPlaceholder')}
              value={picker.q}
              onChange={(e) => picker.setQ(e.target.value)}
              onKeyDown={(e) => e.key === 'Escape' && picker.close()}
            />
            <ul className="m-0 mt-1 grid list-none gap-1 p-0">
              {picker.found.map((p) => (
                <li key={p.id}>
                  <button
                    type="button"
                    className="w-full py-1.5 text-left"
                    disabled={busy}
                    onClick={() => {
                      onChange(p.id, line.entry_quantity ?? line.quantity)
                      picker.close()
                    }}
                  >
                    <span className="font-mono text-muted">{p.sku}</span> {p.name}
                  </button>
                </li>
              ))}
            </ul>
            {picker.searched && picker.found.length === 0 && <p className={ui.fieldHint}>{t('invoices.line.noResults')}</p>}
            <button type="button" className={ui.button('default', 'small')} onClick={picker.close}>
              {t('common.cancel')}
            </button>
          </div>
        )}
      </td>
      <td className={ui.numCell}>
        {draft && line.product_id ? (
          <input
            className="h-10 w-24 text-right font-display font-semibold tabular-nums"
            inputMode="decimal"
            aria-label={t('invoices.line.entryLabel', { product: line.product_name })}
            aria-invalid={invalid ? true : undefined}
            value={text}
            disabled={busy}
            onChange={(e) => setText(e.target.value)}
            onBlur={saveQuantity}
            onKeyDown={(e) => {
              if (e.key === 'Enter') saveQuantity()
              if (e.key === 'Escape') setText(saved)
            }}
          />
        ) : line.product_id && line.entry_quantity !== null ? (
          <>
            {formatNumber(line.entry_quantity)} {line.product_unit}
          </>
        ) : (
          '—'
        )}
        {line.unit_cost !== null && line.product_id && (
          <div className="text-sm text-muted">{t('invoices.line.unitCost', { cost: formatMoney(line.unit_cost, currency) })}</div>
        )}
      </td>
    </tr>
  )
}
