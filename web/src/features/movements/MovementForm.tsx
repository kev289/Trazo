import { useEffect, useMemo, useRef, useState, type FormEvent, type KeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useRecordMovement, useTransfer, type MovementType } from './api'
import { useSession } from '../auth/api'
import { findByCode, useProduct } from '../products/api'
import { useSites } from '../sites/api'
import { useCurrentSite } from '../sites/currentSite'
import { MinusIcon, PlusIcon } from '../../components/Icons'
import { ApiError, isApiError } from '../../lib/api'
import { errorMessage, fieldErrorMessage } from '../../lib/errors'
import { formatNumber } from '../../lib/format'
import { newIdempotencyKey } from '../../lib/idempotency'
import { cx, ui } from '../../lib/ui'

// The form to record a movement.
//
// It is built so it can be used with only a barcode scanner and a keyboard
// (the kiosk of the specification):
//   1. The code field has focus. The scanner "types" the code and presses Enter.
//   2. The product is looked up and focus jumps to the quantity.
//   3. The person types the quantity and presses Enter: the movement is saved
//      and focus goes back to the code field for the next one.
// The movement type is a group of radio buttons, so the arrow keys change it.
//
// It is drawn in two places: inside the side panel (variant "panel", opened
// from any screen with useMovementPanel) and, for tests and older links, as a
// card. In the panel, onSaved receives the confirmation and the panel closes.

type Props = {
  // When the form opens from a product's page, that product is already chosen.
  initialProductId?: string
  // The type chosen when it opens (the kiosk's Entry and Exit buttons).
  initialType?: MovementType
  // Called with the confirmation text after a movement is saved. Without it,
  // the form shows the confirmation itself and stays open for the next one.
  onSaved?: (text: string) => void
  variant?: 'card' | 'panel'
}

type Notice = { kind: 'ok' | 'error'; text: string }

export function MovementForm({ initialProductId = '', initialType = 'out', onSaved, variant = 'card' }: Props) {
  const { t } = useTranslation()
  const session = useSession()
  const sites = useSites()
  const record = useRecordMovement()
  const transfer = useTransfer()
  const current = useCurrentSite()

  const profile = session.data
  const isAdmin = profile?.user.role === 'admin'
  // The movement goes to the current site by default: the operator's own
  // site, or the one an admin picked in the site selector.
  const ownSiteId = current.siteId ?? profile?.user.site_id ?? ''

  const [type, setType] = useState<MovementType>(initialType)
  const [code, setCode] = useState('')
  const [productId, setProductId] = useState(initialProductId)
  const [quantity, setQuantity] = useState('')
  const [siteId, setSiteId] = useState(ownSiteId)
  const [toSiteId, setToSiteId] = useState('')
  const [note, setNote] = useState('')
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [notice, setNotice] = useState<Notice | null>(null)
  const [looking, setLooking] = useState(false)
  // Goes up by one after each saved movement (see the idempotency key below).
  const [round, setRound] = useState(0)

  const codeInput = useRef<HTMLInputElement>(null)
  const quantityInput = useRef<HTMLInputElement>(null)

  // The session arrives after the first render: once it is known, the
  // movement goes to the user's site by default.
  useEffect(() => {
    if (!siteId && ownSiteId) setSiteId(ownSiteId)
  }, [ownSiteId])

  // In the panel with a product already chosen, the quantity is the first
  // thing to type.
  useEffect(() => {
    if (variant === 'panel' && initialProductId) quantityInput.current?.focus()
  }, [])

  const product = useProduct(productId)

  // The idempotency key. A new one is made whenever the movement changes, and
  // after each one that is saved. If the same movement is sent again without
  // changes (a retry after "no connection"), it keeps the same key, and the
  // API recognizes it instead of counting it twice.
  const idempotencyKey = useMemo(
    () => newIdempotencyKey(),
    [type, productId, quantity, siteId, toSiteId, note, round],
  )

  const operatorSite = !isAdmin
  const stockHere = product.data?.stock_levels.find((level) => level.site_id === siteId)?.quantity ?? 0
  const saving = record.isPending || transfer.isPending
  const after = stockAfter(type, stockHere, quantity)

  // Enter in the code field: find the product by its exact SKU or barcode.
  async function lookUp(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key !== 'Enter') return
    e.preventDefault() // do not submit the form yet
    const value = code.trim()
    if (!value) return
    setLooking(true)
    setErrors({})
    setNotice(null)
    try {
      const found = await findByCode(value)
      setProductId(found.id)
      quantityInput.current?.focus()
    } catch (error) {
      setProductId('')
      setErrors({
        product: isApiError(error, 404) ? t('movements.form.codeNotFound', { code: value }) : errorMessage(error),
      })
    } finally {
      setLooking(false)
    }
  }

  // validate checks what can be checked before asking the API. It returns the
  // number already parsed, or null if something is missing.
  function validate(): number | null {
    const found: Record<string, string> = {}
    // People in Colombia type "2,5": the comma is also accepted as decimal point.
    const n = Number(quantity.trim().replace(',', '.'))

    if (!productId) found.product = t('movements.form.missingProduct')
    if (!quantity.trim() || Number.isNaN(n)) {
      found.quantity = t('movements.form.missingQuantity')
    } else if (type === 'adjustment' ? n === 0 : n <= 0) {
      found.quantity = type === 'adjustment' ? t('fieldErrors.must_not_be_zero') : t('fieldErrors.must_be_positive')
    }
    if (!siteId) found.site = t('movements.form.missingSite')
    if (type === 'transfer') {
      if (!toSiteId) found.toSite = t('movements.form.missingDestination')
      else if (toSiteId === siteId) found.toSite = t('fieldErrors.same_site')
    }
    if (type === 'adjustment' && !note.trim()) found.note = t('movements.form.missingNote')

    setErrors(found)
    return Object.keys(found).length === 0 ? n : null
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    setNotice(null)
    const n = validate()
    if (n === null) return
    const cleanNote = note.trim() || null

    try {
      let text: string
      if (type === 'transfer') {
        const res = await transfer.mutateAsync({
          product_id: productId,
          from_site_id: siteId,
          to_site_id: toSiteId,
          quantity: n,
          note: cleanNote,
          idempotency_key: idempotencyKey,
        })
        text = t('movements.form.transferSaved', {
          from: siteName(siteId),
          fromStock: formatNumber(res.from_stock),
          to: siteName(toSiteId),
          toStock: formatNumber(res.to_stock),
        })
        if (res.replayed) text += ' ' + t('movements.form.replayed')
      } else {
        const res = await record.mutateAsync({
          product_id: productId,
          site_id: siteId,
          type,
          quantity: n,
          note: cleanNote,
          idempotency_key: idempotencyKey,
        })
        text = t('movements.form.saved', {
          type: t(`movements.types.${type}`),
          quantity: signed(res.movement.quantity),
          unit: product.data?.unit ?? '',
          site: siteName(siteId),
          stock: formatNumber(res.stock),
        })
        if (res.replayed) text += ' ' + t('movements.form.replayed')
      }

      if (onSaved) {
        onSaved(text)
        return
      }
      setNotice({ kind: 'ok', text })
      setQuantity('')
      setNote('')
      setRound((r) => r + 1) // the next movement gets a new key
      if (initialProductId) {
        quantityInput.current?.focus()
      } else {
        // Ready for the next scan.
        setCode('')
        setProductId('')
        codeInput.current?.focus()
      }
    } catch (error) {
      showApiError(error)
    }
  }

  function showApiError(error: unknown) {
    if (error instanceof ApiError && error.code === 'insufficient_stock') {
      setErrors({
        quantity: t('movements.form.insufficient', {
          available: formatNumber(Number(error.details.available ?? 0)),
          unit: product.data?.unit ?? '',
        }),
      })
      quantityInput.current?.focus()
      return
    }
    if (error instanceof ApiError && error.code === 'invalid_input') {
      // The API names its fields (site_id, to_site_id); the form names them
      // a little differently.
      const names: Record<string, string> = { product_id: 'product', site_id: 'site', from_site_id: 'site', to_site_id: 'toSite' }
      const found: Record<string, string> = {}
      for (const [field, problem] of Object.entries(error.details)) {
        found[names[field] ?? field] = fieldErrorMessage(problem)
      }
      setErrors(found)
      return
    }
    setNotice({ kind: 'error', text: errorMessage(error) })
  }

  function siteName(id: string) {
    return sites.data?.find((s) => s.id === id)?.name ?? ''
  }

  const types: MovementType[] = isAdmin ? ['out', 'in', 'transfer', 'adjustment'] : ['out', 'in', 'transfer']

  return (
    <form
      className={variant === 'panel' ? 'flex flex-1 flex-col' : cx(ui.card, 'max-w-[820px] [&>h2]:mb-3')}
      onSubmit={onSubmit}
      noValidate
      aria-label={t('movements.form.title')}
    >
      {variant === 'card' && <h2>{t('movements.form.title')}</h2>}

      <fieldset className={ui.segmented}>
        <legend className="sr-only">{t('movements.form.type')}</legend>
        {types.map((option) => (
          <label key={option} className={ui.segmentedOption}>
            <input
              type="radio"
              name="type"
              value={option}
              checked={type === option}
              onChange={() => {
                setType(option)
                setErrors({})
              }}
            />
            <span>{t(`movements.types.${option}`)}</span>
          </label>
        ))}
      </fieldset>

      {!initialProductId && (
        <div className={ui.field}>
          <label htmlFor="movement-code">{t('movements.form.code')}</label>
          <input
            id="movement-code"
            ref={codeInput}
            autoFocus
            autoComplete="off"
            placeholder={t('movements.form.codePlaceholder')}
            value={code}
            onChange={(e) => {
              setCode(e.target.value)
              setProductId('')
            }}
            onKeyDown={lookUp}
            aria-invalid={errors.product ? true : undefined}
            aria-describedby="movement-code-message"
          />
          <p id="movement-code-message" className={errors.product ? ui.fieldError : ui.fieldHint}>
            {errors.product ?? (looking ? t('common.loading') : t('movements.form.codeHint'))}
          </p>
        </div>
      )}

      {productId && product.data && (
        <p className="-mt-1 mb-4" aria-live="polite">
          <span className="font-mono text-muted">{product.data.sku}</span> <strong>{product.data.name}</strong>
          {siteId && (
            <span className="text-muted">
              {' · '}
              {t('movements.form.stockHere', { stock: formatNumber(stockHere), unit: product.data.unit })}
            </span>
          )}
        </p>
      )}

      <div className={ui.formRow}>
        <div className={ui.field}>
          <label htmlFor="movement-quantity">
            {type === 'adjustment' ? t('movements.form.adjustmentQuantity') : t('movements.form.quantity')}
          </label>
          <div className="grid grid-cols-[52px_minmax(0,1fr)_52px] gap-2 [&>input]:text-center [&>input]:font-display [&>input]:text-lg [&>input]:font-semibold [&>input]:tabular-nums">
            <button
              type="button"
              className="grid place-items-center rounded-md border border-line-strong bg-surface text-fg hover:bg-hover [&_svg]:size-5"
              aria-label={t('movements.form.minusOne')}
              onClick={() => setQuantity(step(quantity, -1, type))}
            >
              <MinusIcon />
            </button>
            <input
              id="movement-quantity"
              ref={quantityInput}
              inputMode="decimal"
              autoComplete="off"
              value={quantity}
              onChange={(e) => setQuantity(e.target.value)}
              aria-invalid={errors.quantity ? true : undefined}
              aria-describedby="movement-quantity-message"
            />
            <button
              type="button"
              className="grid place-items-center rounded-md border border-line-strong bg-surface text-fg hover:bg-hover [&_svg]:size-5"
              aria-label={t('movements.form.plusOne')}
              onClick={() => setQuantity(step(quantity, 1, type))}
            >
              <PlusIcon />
            </button>
          </div>
          <p id="movement-quantity-message" className={errors.quantity ? ui.fieldError : ui.fieldHint}>
            {errors.quantity ?? (type === 'adjustment' ? t('movements.form.adjustmentHint') : product.data?.unit ?? '')}
          </p>
        </div>

        <div className={ui.field}>
          <label htmlFor="movement-site">{type === 'transfer' ? t('movements.form.fromSite') : t('movements.form.site')}</label>
          {operatorSite ? (
            // An operator always works at their own site: it is shown, not chosen.
            <input id="movement-site" value={profile?.site?.name ?? ''} readOnly />
          ) : (
            <select
              id="movement-site"
              value={siteId}
              onChange={(e) => setSiteId(e.target.value)}
              aria-invalid={errors.site ? true : undefined}
            >
              <option value="">{t('movements.form.pickSite')}</option>
              {sites.data?.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </select>
          )}
          {errors.site && <p className={ui.fieldError}>{errors.site}</p>}
        </div>

        {type === 'transfer' && (
          <div className={ui.field}>
            <label htmlFor="movement-to-site">{t('movements.form.toSite')}</label>
            <select
              id="movement-to-site"
              value={toSiteId}
              onChange={(e) => setToSiteId(e.target.value)}
              aria-invalid={errors.toSite ? true : undefined}
            >
              <option value="">{t('movements.form.pickSite')}</option>
              {sites.data
                ?.filter((s) => s.id !== siteId)
                .map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.name}
                  </option>
                ))}
            </select>
            {errors.toSite && <p className={ui.fieldError}>{errors.toSite}</p>}
          </div>
        )}
      </div>

      <div className={ui.field}>
        <label htmlFor="movement-note">
          {t('movements.form.note')}
          {type !== 'adjustment' && <span className="text-muted"> ({t('movements.form.optional')})</span>}
        </label>
        <input
          id="movement-note"
          autoComplete="off"
          maxLength={500}
          placeholder={type === 'adjustment' ? t('movements.form.adjustmentNotePlaceholder') : ''}
          value={note}
          onChange={(e) => setNote(e.target.value)}
          aria-invalid={errors.note ? true : undefined}
        />
        {errors.note && <p className={ui.fieldError}>{errors.note}</p>}
      </div>

      {notice && (
        <p className={ui.notice(notice.kind === 'ok' ? 'ok' : 'error')} role="status">
          {notice.text}
        </p>
      )}

      {productId && product.data && siteId && after !== null && (
        <p className="mb-4 flex items-baseline justify-between gap-3 border-t border-line pt-4 [&_b]:font-display [&_b]:text-xl [&_b]:tabular-nums">
          <span>{t('movements.form.after')}</span>
          <b>
            {formatNumber(after)} {product.data.unit}
          </b>
        </p>
      )}

      <div className={ui.formActions}>
        <button type="submit" className={ui.button('primary')} disabled={saving}>
          {saving ? t('movements.form.saving') : t('movements.form.submit', { type: t(`movements.types.${type}`) })}
        </button>
      </div>
    </form>
  )
}

// stockAfter is what will be left at the origin site after the movement, or
// null while the quantity is not a number yet.
export function stockAfter(type: MovementType, stock: number, quantity: string): number | null {
  const text = quantity.trim().replace(',', '.')
  if (!text) return null
  const n = Number(text)
  if (Number.isNaN(n)) return null
  if (type === 'in') return stock + n
  if (type === 'adjustment') return stock + n
  return stock - n // out and transfer take from the origin
}

// step adds or takes one from the quantity typed. Only an adjustment can go
// below 1 (it carries its sign).
export function step(quantity: string, by: 1 | -1, type: MovementType): string {
  const n = Number(quantity.trim().replace(',', '.')) || 0
  const next = n + by
  if (type !== 'adjustment' && next < 1) return '1'
  return String(next)
}

// signed shows +5 or -3, in the number format of the active language.
export function signed(n: number) {
  return (n > 0 ? '+' : '') + formatNumber(n)
}
