import { useRef, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'
import { useIsAdmin } from '@/features/auth/components/AdminOnly'
import { CountLineRow } from '@/features/counts/components/CountLineRow'
import { useLineFilter, type LineFilter } from '@/features/counts/hooks/useLineFilter'
import { CountScope, CountStatusBadge } from '@/features/counts/pages/CountsPage'
import {
  parseQuantity,
  useCancelCount,
  useConfirmCount,
  useCount,
  useScanCount,
  useSetCounted,
  type Count,
} from '@/features/counts/api'
import { isApiError } from '@/lib/api'
import { errorMessage } from '@/lib/errors'
import { formatDateTime } from '@/lib/format'
import { cx, ui } from '@/lib/ui'

export function CountPage() {
  const { t } = useTranslation()
  const { id = '' } = useParams()
  const query = useCount(id)
  return (
    <>
      <Link to="/counts" className={ui.backLink}>
        ← {t('counts.back')}
      </Link>
      {query.isPending ? (
        <Loading text={t('counts.loading')} />
      ) : query.isError ? (
        <ErrorWithRetry error={query.error} onRetry={() => query.refetch()} />
      ) : (
        <CountView count={query.data} />
      )}
    </>
  )
}

function CountView({ count }: { count: Count }) {
  const { t } = useTranslation()
  const isAdmin = useIsAdmin()
  const setCounted = useSetCounted(count.id)
  const confirm = useConfirmCount(count.id)
  const cancel = useCancelCount(count.id)
  const lines = useLineFilter(count.lines)
  const [uncountedAsZero, setUncountedAsZero] = useState(count.kind === 'full')
  const [confirming, setConfirming] = useState(false)
  const [confirmCancel, setConfirmCancel] = useState(false)

  const open = count.status === 'open'
  const failed = [setCounted, confirm, cancel].find((m) => m.isError)?.error
  const pending = count.totals.lines - count.totals.counted

  return (
    <>
      <header className={ui.pageHeader}>
        <div>
          <h1>{t('counts.detailTitle', { site: count.site_name })}</h1>
          <p className={ui.pageHeaderSub}>
            <CountStatusBadge status={count.status} /> <CountScope kind={count.kind} category={count.category_name} prefix={count.location_prefix} />
            {' · '}
            {t('counts.openedBy', { name: count.created_by_name, date: formatDateTime(count.created_at) })}
          </p>
          {count.note && <p className="text-muted">{count.note}</p>}
        </div>
      </header>

      <section className="mb-5 grid grid-cols-3 gap-3 max-md:grid-cols-1" aria-label={t('counts.totals.label')}>
        <Total label={t('counts.totals.counted')} value={`${count.totals.counted} / ${count.totals.lines}`} />
        <Total label={t('counts.totals.pending')} value={String(pending)} />
        <Total label={t('counts.totals.differences')} value={String(count.totals.with_differences)} />
      </section>

      {failed && (
        <p className={ui.notice('error')} role="alert">
          {errorMessage(failed)}
        </p>
      )}
      {confirm.isSuccess && (
        <p className={ui.notice('ok')} role="status">
          {t('counts.confirm.done')}
        </p>
      )}

      {open && <ScanBox countId={count.id} />}

      <div className={cx(ui.segmented, 'mb-4')} role="radiogroup" aria-label={t('counts.filter.label')}>
        {(['all', 'pending', 'differences'] as LineFilter[]).map((f) => (
          <label key={f} className={ui.segmentedOption}>
            <input type="radio" name="count-filter" checked={lines.filter === f} onChange={() => lines.setFilter(f)} />
            <span>{t(`counts.filter.${f}`)}</span>
          </label>
        ))}
      </div>

      {lines.visible.length === 0 ? (
        <p className={ui.state}>{t(`counts.emptyFilter.${lines.filter}`)}</p>
      ) : (
        <section className={ui.cardTable}>
          <table className={ui.table}>
            <thead>
              <tr>
                <th>{t('counts.columns.product')}</th>
                <th className={cx(ui.numHead, 'max-md:hidden')}>{t('counts.columns.system')}</th>
                <th className={ui.numHead}>{t('counts.columns.counted')}</th>
                <th className={ui.numHead}>{t('counts.columns.difference')}</th>
              </tr>
            </thead>
            <tbody>
              {lines.visible.map((line) => (
                <CountLineRow
                  key={`${line.id}-${line.counted_quantity}`}
                  line={line}
                  open={open}
                  busy={setCounted.isPending}
                  onCount={(counted) => setCounted.mutate({ lineId: line.id, counted })}
                />
              ))}
            </tbody>
          </table>
        </section>
      )}

      {open && isAdmin && (
        <div className="mt-8 grid gap-4 border-t border-line pt-5">
          {confirming ? (
            <div className={ui.card}>
              <p className="mt-0">{t('counts.confirm.question', { count: count.totals.with_differences })}</p>
              {pending > 0 && (
                <label className="mb-4 flex items-center gap-2">
                  <input type="checkbox" checked={uncountedAsZero} onChange={(e) => setUncountedAsZero(e.target.checked)} />
                  {t('counts.confirm.uncountedAsZero', { count: pending })}
                </label>
              )}
              <div className="flex flex-wrap gap-3">
                <button type="button" className={ui.button('primary')} disabled={confirm.isPending} onClick={() => confirm.mutate(uncountedAsZero)}>
                  {confirm.isPending ? t('counts.confirm.saving') : t('counts.confirm.yes')}
                </button>
                <button type="button" className={ui.button()} onClick={() => setConfirming(false)}>
                  {t('common.cancel')}
                </button>
              </div>
            </div>
          ) : (
            <div className="flex flex-wrap gap-3">
              <button type="button" className={ui.button('primary')} onClick={() => setConfirming(true)}>
                {t('counts.confirm.start')}
              </button>
              {confirmCancel ? (
                <>
                  <button type="button" className={ui.button('danger', 'small')} disabled={cancel.isPending} onClick={() => cancel.mutate()}>
                    {t('counts.cancel.confirm')}
                  </button>
                  <button type="button" className={ui.button('default', 'small')} onClick={() => setConfirmCancel(false)}>
                    {t('counts.cancel.keep')}
                  </button>
                </>
              ) : (
                <button type="button" className={ui.button()} onClick={() => setConfirmCancel(true)}>
                  {t('counts.cancel.start')}
                </button>
              )}
            </div>
          )}
        </div>
      )}
    </>
  )
}

function Total({ label, value }: { label: string; value: string }) {
  return (
    <div className={ui.card}>
      <div className="text-sm text-muted">{label}</div>
      <div className="font-display text-2xl font-semibold tabular-nums">{value}</div>
    </div>
  )
}

// ScanBox: scan or type a code, then the quantity, then Enter. Made for a
// scanner: the code field keeps the focus after each product.
function ScanBox({ countId }: { countId: string }) {
  const { t } = useTranslation()
  const scan = useScanCount(countId)
  const [code, setCode] = useState('')
  const [quantity, setQuantity] = useState('')
  const [notice, setNotice] = useState('')
  const codeInput = useRef<HTMLInputElement>(null)
  const quantityInput = useRef<HTMLInputElement>(null)
  const counted = parseQuantity(quantity)

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!code.trim() || counted === null) return
    scan.mutate(
      { code: code.trim(), counted },
      {
        onSuccess: () => {
          setNotice(t('counts.scan.saved', { code: code.trim(), quantity: counted }))
          setCode('')
          setQuantity('')
          codeInput.current?.focus()
        },
      },
    )
  }

  return (
    <form className={cx(ui.card, 'mb-5')} onSubmit={submit} aria-label={t('counts.scan.title')}>
      <div className="flex flex-wrap items-end gap-3 [&>div]:mb-0">
        <div className={cx(ui.field, 'min-w-[200px] flex-[2_1_0]')}>
          <label htmlFor="count-code">{t('counts.scan.code')}</label>
          <input
            id="count-code"
            ref={codeInput}
            autoComplete="off"
            value={code}
            onChange={(e) => setCode(e.target.value)}
            onKeyDown={(e) => {
              // The scanner presses Enter after the code: go to the quantity.
              if (e.key === 'Enter') {
                e.preventDefault()
                if (code.trim()) quantityInput.current?.focus()
              }
            }}
          />
        </div>
        <div className={cx(ui.field, 'min-w-[120px] flex-[1_1_0]')}>
          <label htmlFor="count-quantity">{t('counts.scan.quantity')}</label>
          <input id="count-quantity" ref={quantityInput} inputMode="decimal" autoComplete="off" value={quantity} onChange={(e) => setQuantity(e.target.value)} />
        </div>
        <button type="submit" className={ui.button()} disabled={!code.trim() || counted === null || scan.isPending}>
          {t('counts.scan.save')}
        </button>
      </div>
      <p className={cx(scan.isError ? ui.fieldError : ui.fieldHint, 'mb-0 mt-3')} aria-live="polite">
        {scan.isError
          ? isApiError(scan.error, 404)
            ? t('counts.scan.notFound', { code: code.trim() })
            : errorMessage(scan.error)
          : notice || t('counts.scan.hint')}
      </p>
    </form>
  )
}
