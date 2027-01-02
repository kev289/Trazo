import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { parseQuantity, type CountLine } from '@/features/counts/api'
import { formatNumber } from '@/lib/format'
import { cx, ui } from '@/lib/ui'

// One product of a count. While the count is open, the counted quantity is
// typed here and saved on leaving the field or with Enter; an empty field
// takes the line back to "not counted".
export function CountLineRow({
  line,
  open,
  busy,
  onCount,
}: {
  line: CountLine
  open: boolean
  busy: boolean
  onCount: (counted: number | null) => void
}) {
  const { t } = useTranslation()
  const saved = line.counted_quantity === null ? '' : String(line.counted_quantity)
  const [text, setText] = useState(saved)
  const invalid = text.trim() !== '' && parseQuantity(text) === null

  function save() {
    if (invalid || text.trim() === saved) return
    onCount(parseQuantity(text))
  }

  const diff = line.difference
  return (
    <tr>
      <td>
        <Link to={`/products/${line.product_id}`}>{line.product_name}</Link>
        <div className="font-mono text-sm text-muted">
          {line.sku}
          {line.location && ` · ${line.location}`}
        </div>
      </td>
      <td className={cx(ui.numCell, 'max-md:hidden')}>
        {formatNumber(line.system_quantity ?? line.current_quantity)} {line.unit}
      </td>
      <td className={ui.numCell}>
        {open ? (
          <input
            className="h-10 w-24 text-right font-display font-semibold tabular-nums"
            inputMode="decimal"
            aria-label={t('counts.line.countedLabel', { product: line.product_name })}
            aria-invalid={invalid ? true : undefined}
            value={text}
            disabled={busy}
            onChange={(e) => setText(e.target.value)}
            onBlur={save}
            onKeyDown={(e) => {
              if (e.key === 'Enter') save()
              if (e.key === 'Escape') setText(saved)
            }}
          />
        ) : line.counted_quantity === null ? (
          '—'
        ) : (
          formatNumber(line.counted_quantity)
        )}
      </td>
      <td className={ui.numCell}>
        {diff === null ? (
          <span className="text-muted">{t('counts.line.pending')}</span>
        ) : diff === 0 ? (
          <span className="text-muted">{t('counts.line.match')}</span>
        ) : (
          <span className={ui.badge(diff < 0 ? 'low' : 'default')}>
            {diff > 0 ? '+' : ''}
            {formatNumber(diff)}
          </span>
        )}
      </td>
    </tr>
  )
}
