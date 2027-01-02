import { useRef, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import { Select } from '@/components/ui/Select'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'
import { uploadedInvoiceId, useInvoices, useUploadInvoice, type InvoiceStatus } from '@/features/invoices/api'
import { useCurrentSite } from '@/features/sites/currentSite'
import { errorMessage } from '@/lib/errors'
import { formatDate, formatMoney } from '@/lib/format'
import { cx, ui } from '@/lib/ui'

// The supplier invoices: upload the electronic invoice the supplier mailed
// (the .zip, or the .xml inside) and see the ones already uploaded.
export function InvoicesPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const invoices = useInvoices()

  return (
    <>
      <Link to="/purchases" className={ui.backLink}>
        ← {t('invoices.back')}
      </Link>
      <header className={ui.pageHeader}>
        <div>
          <h1>{t('invoices.title')}</h1>
          <p className={ui.pageHeaderSub}>{t('invoices.subtitle')}</p>
        </div>
      </header>

      <UploadForm />

      {invoices.isPending ? (
        <Loading text={t('invoices.loading')} />
      ) : invoices.isError ? (
        <ErrorWithRetry error={invoices.error} onRetry={() => invoices.refetch()} />
      ) : invoices.data.length === 0 ? (
        <p className={ui.state}>{t('invoices.empty')}</p>
      ) : (
        <section className={ui.cardTable}>
          <table className={ui.table}>
            <thead>
              <tr>
                <th>{t('invoices.columns.invoice')}</th>
                <th className="max-md:hidden">{t('invoices.columns.site')}</th>
                <th>{t('invoices.columns.status')}</th>
                <th className={cx(ui.numHead, 'max-md:hidden')}>{t('invoices.columns.matched')}</th>
                <th className={ui.numHead}>{t('invoices.columns.total')}</th>
              </tr>
            </thead>
            <tbody>
              {invoices.data.map((i) => (
                <tr key={i.id} className={ui.rowLink} onClick={() => navigate(`/invoices/${i.id}`)}>
                  <td>
                    <Link to={`/invoices/${i.id}`} onClick={(e) => e.stopPropagation()}>
                      {i.supplier_name}
                    </Link>
                    <div className="text-sm text-muted">
                      {i.issue_date ? `${i.number} · ${formatDate(i.issue_date)}` : i.number}
                    </div>
                  </td>
                  <td className="max-md:hidden">{i.site_name}</td>
                  <td>
                    <InvoiceStatusBadge status={i.status} />
                  </td>
                  <td className={cx(ui.numCell, 'max-md:hidden')}>
                    {i.matched_count} / {i.line_count}
                  </td>
                  <td className={ui.numCell}>{formatMoney(i.total, i.currency)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}
    </>
  )
}

export function InvoiceStatusBadge({ status }: { status: InvoiceStatus }) {
  const { t } = useTranslation()
  return <span className={ui.badge(status === 'draft' ? 'default' : 'muted')}>{t(`invoices.status.${status}`)}</span>
}

function UploadForm() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const current = useCurrentSite()
  const upload = useUploadInvoice()
  const [siteId, setSiteId] = useState('')
  const [file, setFile] = useState<File | null>(null)
  const fileInput = useRef<HTMLInputElement>(null)
  const site = siteId || current.siteId || ''

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!site || !file) return
    upload.mutate(
      { file, siteId: site },
      {
        onSuccess: (inv) => navigate(`/invoices/${inv.id}`),
        onError: (error) => {
          // Uploaded before: that invoice is the one to look at.
          const existing = uploadedInvoiceId(error)
          if (existing) navigate(`/invoices/${existing}`)
        },
      },
    )
  }

  return (
    <form className={cx(ui.card, 'mb-6')} onSubmit={submit} aria-label={t('invoices.upload.title')}>
      <h2>{t('invoices.upload.title')}</h2>
      <div className={ui.formRow}>
        <div className={ui.field}>
          <label htmlFor="invoice-file">{t('invoices.upload.file')}</label>
          <input
            id="invoice-file"
            ref={fileInput}
            type="file"
            accept=".zip,.xml,application/zip,application/xml,text/xml"
            onChange={(e) => setFile(e.target.files?.[0] ?? null)}
          />
          <p className={ui.fieldHint}>{t('invoices.upload.fileHint')}</p>
        </div>
        <div className={ui.field}>
          <label htmlFor="invoice-site">{t('invoices.upload.site')}</label>
          <Select
            id="invoice-site"
            value={site}
            onChange={setSiteId}
            options={[{ value: '', label: t('invoices.upload.pickSite') }, ...current.sites.map((s) => ({ value: s.id, label: s.name }))]}
          />
        </div>
      </div>
      {upload.isError && !uploadedInvoiceId(upload.error) && (
        <p className={ui.notice('error')} role="alert">
          {errorMessage(upload.error)}
        </p>
      )}
      <div className={ui.formActions}>
        <button type="submit" className={ui.button('primary')} disabled={!site || !file || upload.isPending}>
          {upload.isPending ? t('invoices.upload.uploading') : t('invoices.upload.submit')}
        </button>
      </div>
    </form>
  )
}
