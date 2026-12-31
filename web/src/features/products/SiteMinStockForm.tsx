import { useId, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useSetSiteMinStock, type ProductDetail } from './api'
import { useSites } from '../sites/api'
import { Field } from '../../components/Field'
import { errorMessage, fieldErrorMessage } from '../../lib/errors'
import { ApiError } from '../../lib/api'
import { formatNumber } from '../../lib/format'
import i18n from '../../i18n'
import { cx, ui } from '../../lib/ui'

// useSiteMinStockForm holds the form's logic: which site, what minimum, the
// validation and the request. The component below only draws it.
export function useSiteMinStockForm(product: ProductDetail) {
  const [siteId, setSiteId] = useState('')
  const [min, setMin] = useState('')
  const [errors, setErrors] = useState<{ site?: string; min?: string }>({})
  const mutation = useSetSiteMinStock(product.id)

  // Picking a site fills in the minimum it has now, so the admin edits it.
  function pickSite(id: string) {
    setSiteId(id)
    setErrors({})
    mutation.reset()
    const level = product.stock_levels.find((l) => l.site_id === id)
    setMin(level?.site_min_stock != null ? String(level.site_min_stock) : '')
  }

  function save(e: FormEvent) {
    e.preventDefault()
    const found = validate(siteId, min)
    setErrors(found)
    if (Object.keys(found).length > 0) return
    mutation.mutate({ siteId, minStock: Number(min) })
  }

  function clear() {
    if (!siteId) {
      setErrors({ site: i18n.t('products.siteMin.missingSite') })
      return
    }
    setMin('')
    mutation.mutate({ siteId, minStock: null })
  }

  // A field error from the API (min_stock: negative) goes under its field.
  const apiFieldError =
    mutation.error instanceof ApiError && mutation.error.details.min_stock
      ? fieldErrorMessage(mutation.error.details.min_stock)
      : undefined

  return {
    siteId,
    min,
    setMin,
    pickSite,
    save,
    clear,
    errors: { site: errors.site, min: errors.min ?? apiFieldError },
    saving: mutation.isPending,
    saved: mutation.isSuccess,
    error: mutation.isError && !apiFieldError ? errorMessage(mutation.error) : null,
  }
}

function validate(siteId: string, min: string) {
  const errors: { site?: string; min?: string } = {}
  if (!siteId) errors.site = i18n.t('products.siteMin.missingSite')
  const n = Number(min)
  if (min.trim() === '' || Number.isNaN(n)) errors.min = i18n.t('products.form.notANumber')
  else if (n < 0) errors.min = i18n.t('fieldErrors.negative')
  return errors
}

// SiteMinStockForm lets an admin give a site its own minimum for the product
// (it wins over the product's), or take it away.
export function SiteMinStockForm({ product }: { product: ProductDetail }) {
  const { t } = useTranslation()
  const sites = useSites()
  const form = useSiteMinStockForm(product)
  const selectId = useId()

  return (
    <form onSubmit={form.save} noValidate className={cx(ui.card, ui.form)}>
      <h2>{t('products.siteMin.title')}</h2>
      <p className="text-muted">{t('products.siteMin.hint', { min: formatNumber(product.min_stock) })}</p>

      <div className={ui.field}>
        <label htmlFor={selectId}>{t('products.siteMin.site')}</label>
        <select
          id={selectId}
          value={form.siteId}
          onChange={(e) => form.pickSite(e.target.value)}
          aria-invalid={form.errors.site ? true : undefined}
        >
          <option value="">{t('products.siteMin.pickSite')}</option>
          {sites.data?.map((s) => (
            <option key={s.id} value={s.id}>
              {s.name}
            </option>
          ))}
        </select>
        {form.errors.site && <p className={ui.fieldError}>{form.errors.site}</p>}
      </div>

      <Field
        label={t('products.siteMin.min')}
        type="number"
        inputMode="decimal"
        min={0}
        value={form.min}
        onChange={(e) => form.setMin(e.target.value)}
        error={form.errors.min}
      />

      {form.error && (
        <p className={ui.notice('error')} role="alert">
          {form.error}
        </p>
      )}
      {form.saved && (
        <p className={ui.notice('ok')} role="status">
          {t('products.siteMin.saved')}
        </p>
      )}

      <div className={ui.formActions}>
        <button type="submit" className={ui.button('primary')} disabled={form.saving}>
          {form.saving ? t('products.siteMin.saving') : t('products.siteMin.save')}
        </button>
        <button type="button" className={ui.button()} onClick={form.clear} disabled={form.saving}>
          {t('products.siteMin.clear')}
        </button>
      </div>
    </form>
  )
}
