import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams } from 'react-router'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'
import { InvoiceLineRow } from '@/features/invoices/components/InvoiceLineRow'
import { InvoiceStatusBadge } from '@/features/invoices/pages/InvoicesPage'
import {
  invoiceFileUrl,
  useDeleteInvoice,
  useInvoice,
  useReceiveInvoice,
  useSetInvoiceLine,
  willEnter,
  type Invoice,
} from '@/features/invoices/api'
import { errorMessage } from '@/lib/errors'
import { formatDate, formatDateTime, formatMoney } from '@/lib/format'
import { cx, ui } from '@/lib/ui'

export function InvoicePage() {
  const { t } = useTranslation()
  const { id = '' } = useParams()
  const query = useInvoice(id)
  return (
    <>
      <Link to="/invoices" className={ui.backLink}>
        ← {t('invoices.title')}
      </Link>
      {query.isPending ? (
        <Loading text={t('invoices.loading')} />
      ) : query.isError ? (
        <ErrorWithRetry error={query.error} onRetry={() => query.refetch()} />
      ) : (
        <InvoiceView invoice={query.data} />
      )}
    </>
  )
}

function InvoiceView({ invoice }: { invoice: Invoice }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const setLine = useSetInvoiceLine(invoice.id)
  const receive = useReceiveInvoice(invoice.id)
  const remove = useDeleteInvoice(invoice.id)
  const [confirming, setConfirming] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)

  const draft = invoice.status === 'draft'
  const entering = invoice.lines.filter(willEnter).length
  const failed = [setLine, receive, remove].find((m) => m.isError)?.error
  const money = (n: number) => formatMoney(n, invoice.currency)

  return (
    <>
      <header className={ui.pageHeader}>
        <div>
          <h1>{invoice.supplier_name}</h1>
          <p className={ui.pageHeaderSub}>
            <InvoiceStatusBadge status={invoice.status} /> {t('invoices.detail.number', { number: invoice.number })}
            {invoice.issue_date && ` · ${formatDate(invoice.issue_date)}`}
            {' · '}
            {t('invoices.detail.nit', { nit: invoice.supplier_nit })}
          </p>
          <p className="text-muted">
            {t('invoices.detail.site', { site: invoice.site_name })} ·{' '}
            {t('invoices.detail.uploadedBy', { name: invoice.created_by_name, date: formatDateTime(invoice.created_at) })}
            {invoice.received_at &&
              invoice.received_by_name &&
              ` · ${t('invoices.detail.receivedBy', { name: invoice.received_by_name, date: formatDateTime(invoice.received_at) })}`}
          </p>
        </div>
        <div className={ui.pageHeaderActions}>
          <a className={ui.button()} href={invoiceFileUrl(invoice.id)} download>
            {t('invoices.detail.download')}
          </a>
        </div>
      </header>

      <section className="mb-5 grid grid-cols-3 gap-3 max-md:grid-cols-1" aria-label={t('invoices.totals.label')}>
        <Total label={t('invoices.totals.subtotal')} value={money(invoice.subtotal)} />
        <Total label={t('invoices.totals.tax')} value={money(invoice.tax_total)} />
        <Total label={t('invoices.totals.total')} value={money(invoice.total)} />
      </section>
      <p className="mb-5 break-all font-mono text-sm text-muted">{t('invoices.detail.cufe', { cufe: invoice.cufe })}</p>

      {failed && (
        <p className={ui.notice('error')} role="alert">
          {errorMessage(failed)}
        </p>
      )}
      {receive.isSuccess && (
        <p className={ui.notice('ok')} role="status">
          {t('invoices.receive.done')}
        </p>
      )}
      {draft && <p className={ui.fieldHint}>{t('invoices.detail.draftHint')}</p>}

      <section className={ui.cardTable}>
        <table className={ui.table}>
          <thead>
            <tr>
              <th>{t('invoices.columns.line')}</th>
              <th className={cx(ui.numHead, 'max-md:hidden')}>{t('invoices.columns.amount')}</th>
              <th>{t('invoices.columns.product')}</th>
              <th className={ui.numHead}>{t('invoices.columns.entry')}</th>
            </tr>
          </thead>
          <tbody>
            {invoice.lines.map((line) => (
              <InvoiceLineRow
                key={`${line.id}-${line.product_id}-${line.entry_quantity}`}
                line={line}
                currency={invoice.currency}
                draft={draft}
                busy={setLine.isPending}
                onChange={(productId, entryQuantity) => setLine.mutate({ lineId: line.id, productId, entryQuantity })}
              />
            ))}
          </tbody>
        </table>
      </section>

      {draft && (
        <div className="mt-8 grid gap-4 border-t border-line pt-5">
          {confirming ? (
            <div className={ui.card}>
              <p className="mt-0">{t('invoices.receive.question', { count: entering, site: invoice.site_name })}</p>
              <div className="flex flex-wrap gap-3">
                <button type="button" className={ui.button('primary')} disabled={receive.isPending} onClick={() => receive.mutate(undefined, { onSettled: () => setConfirming(false) })}>
                  {receive.isPending ? t('invoices.receive.saving') : t('invoices.receive.yes')}
                </button>
                <button type="button" className={ui.button()} onClick={() => setConfirming(false)}>
                  {t('common.cancel')}
                </button>
              </div>
            </div>
          ) : (
            <div className="flex flex-wrap gap-3">
              <button type="button" className={ui.button('primary')} disabled={entering === 0} onClick={() => setConfirming(true)}>
                {t('invoices.receive.start')}
              </button>
              {confirmDelete ? (
                <>
                  <button
                    type="button"
                    className={ui.button('danger', 'small')}
                    disabled={remove.isPending}
                    onClick={() => remove.mutate(undefined, { onSuccess: () => navigate('/invoices') })}
                  >
                    {t('invoices.delete.confirm')}
                  </button>
                  <button type="button" className={ui.button('default', 'small')} onClick={() => setConfirmDelete(false)}>
                    {t('invoices.delete.keep')}
                  </button>
                </>
              ) : (
                <button type="button" className={ui.button()} onClick={() => setConfirmDelete(true)}>
                  {t('invoices.delete.start')}
                </button>
              )}
            </div>
          )}
          {entering === 0 && <p className={ui.fieldHint}>{t('invoices.receive.nothing')}</p>}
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
