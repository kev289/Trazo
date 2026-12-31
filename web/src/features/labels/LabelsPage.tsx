import { useEffect, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import { LAYOUTS, useGenerateLabels, type LayoutId } from './api'
import { useObjectUrl } from './useObjectUrl'
import { useProduct, useProducts, type Product } from '../products/api'
import { useSites } from '../sites/api'
import { errorMessage } from '../../lib/errors'
import { useDebounce } from '../../lib/useDebounce'
import { cx, ui } from '../../lib/ui'

// /labels: choose what to print and get the PDF.
//   - By products: search and tick them. /labels?product=<id> starts with
//     that one ticked (the button on a product's page comes here).
//   - By site: every product with stock there, with its location on the label.
// Printing by category is ready in the API (?category_id=); its picker comes
// with the categories screen.

type Mode = 'products' | 'site'
type Picked = Pick<Product, 'id' | 'sku' | 'name'>

export function LabelsPage() {
  const { t } = useTranslation()
  const [params] = useSearchParams()
  const initialId = params.get('product') ?? ''

  const [mode, setMode] = useState<Mode>('products')
  const [picked, setPicked] = useState<Picked[]>([])
  const [siteId, setSiteId] = useState('')
  const [layout, setLayout] = useState<LayoutId>('letter-2x5')
  const [start, setStart] = useState('1')
  const [problem, setProblem] = useState('')
  const generate = useGenerateLabels()
  const pdfUrl = useObjectUrl(generate.data?.blob)

  // The product of ?product= is added once it arrives.
  const initial = useProduct(initialId)
  const initialProduct = initial.data
  useEffect(() => {
    if (!initialProduct) return
    setPicked((list) => (list.some((p) => p.id === initialProduct.id) ? list : [initialProduct, ...list]))
  }, [initialProduct?.id])

  const perPage = LAYOUTS.find((l) => l.id === layout)!.perPage

  function toggle(product: Picked) {
    generate.reset()
    setPicked((list) => (list.some((p) => p.id === product.id) ? list.filter((p) => p.id !== product.id) : [...list, product]))
  }

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    const first = Number(start)
    if (mode === 'products' && picked.length === 0) return setProblem(t('labels.missingProducts'))
    if (mode === 'site' && !siteId) return setProblem(t('labels.missingSite'))
    if (!Number.isInteger(first) || first < 1 || first > perPage) {
      return setProblem(t('labels.startRange', { max: perPage }))
    }
    setProblem('')
    generate.mutate({
      layout,
      start: first,
      productIds: mode === 'products' ? picked.map((p) => p.id) : undefined,
      siteId: mode === 'site' ? siteId : undefined,
    })
  }

  return (
    <>
      <header className={ui.pageHeader}>
        <h1>{t('labels.title')}</h1>
      </header>

      <form className={ui.stack} onSubmit={onSubmit} noValidate aria-label={t('labels.title')}>
        <section className={ui.card}>
          <fieldset className={ui.segmented}>
            <legend className="sr-only">{t('labels.mode')}</legend>
            {(['products', 'site'] as Mode[]).map((option) => (
              <label key={option} className={ui.segmentedOption}>
                <input
                  type="radio"
                  name="labels-mode"
                  value={option}
                  checked={mode === option}
                  onChange={() => {
                    setMode(option)
                    setProblem('')
                    generate.reset()
                  }}
                />
                <span>{t(`labels.modes.${option}`)}</span>
              </label>
            ))}
          </fieldset>

          {mode === 'products' ? <ProductPicker picked={picked} onToggle={toggle} /> : <SitePicker
              value={siteId}
              onChange={(id) => {
                setSiteId(id)
                generate.reset()
              }}
            />}
        </section>

        <section className={cx(ui.card, ui.form)}>
          <h2>{t('labels.sheet')}</h2>
          <div className={ui.formRow}>
            <div className={ui.field}>
              <label htmlFor="labels-layout">{t('labels.layout')}</label>
              <select
                id="labels-layout"
                value={layout}
                onChange={(e) => {
                  setLayout(e.target.value as LayoutId)
                  generate.reset()
                }}
              >
                {LAYOUTS.map((l) => (
                  <option key={l.id} value={l.id}>
                    {t(`labels.layouts.${l.id}`)}
                  </option>
                ))}
              </select>
            </div>
            <div className={ui.field}>
              <label htmlFor="labels-start">{t('labels.start')}</label>
              <input
                id="labels-start"
                inputMode="numeric"
                value={start}
                onChange={(e) => setStart(e.target.value)}
                aria-describedby="labels-start-hint"
              />
              <p id="labels-start-hint" className={ui.fieldHint}>
                {t('labels.startHint', { max: perPage })}
              </p>
            </div>
          </div>

          {problem && (
            <p className={ui.notice('error')} role="alert">
              {problem}
            </p>
          )}
          {generate.isError && (
            <p className={ui.notice('error')} role="alert">
              {errorMessage(generate.error)}
            </p>
          )}

          <div className={ui.formActions}>
            <button type="submit" className={ui.button('primary')} disabled={generate.isPending}>
              {generate.isPending ? t('labels.generating') : t('labels.generate')}
            </button>
            {pdfUrl && generate.data && (
              <a href={pdfUrl} target="_blank" rel="noopener" className={ui.button()}>
                {t('labels.open', { count: generate.data.count })}
              </a>
            )}
          </div>
          {pdfUrl && <p className={ui.fieldHint}>{t('labels.printHint')}</p>}
        </section>
      </form>
    </>
  )
}

function ProductPicker({ picked, onToggle }: { picked: Picked[]; onToggle: (p: Picked) => void }) {
  const { t } = useTranslation()
  const [q, setQ] = useState('')
  const search = useDebounce(q.trim())
  const results = useProducts(search, 1)
  const isPicked = (id: string) => picked.some((p) => p.id === id)

  return (
    <div className="mt-4 grid gap-3">
      <div className={ui.field}>
        <label htmlFor="labels-search">{t('labels.search')}</label>
        <input id="labels-search" value={q} onChange={(e) => setQ(e.target.value)} autoComplete="off" />
      </div>

      <ul className="m-0 grid max-h-72 list-none gap-1 overflow-y-auto p-0" aria-label={t('labels.results')}>
        {results.data?.products.map((p) => (
          <li key={p.id}>
            <label>
              <input type="checkbox" checked={isPicked(p.id)} onChange={() => onToggle(p)} />{' '}
              <span className="font-mono text-muted">{p.sku}</span> {p.name}
            </label>
          </li>
        ))}
      </ul>

      <p className={ui.fieldHint} aria-live="polite">
        {t('labels.picked', { count: picked.length })}
      </p>
      {picked.length > 0 && (
        <ul className="m-0 grid list-none gap-1 p-0 [&_li]:flex [&_li]:items-center [&_li]:gap-2" aria-label={t('labels.pickedList')}>
          {picked.map((p) => (
            <li key={p.id}>
              <span className="font-mono">{p.sku}</span> {p.name}{' '}
              <button type="button" className={ui.button('default', 'small')} onClick={() => onToggle(p)} aria-label={t('labels.remove', { name: p.name })}>
                ×
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

function SitePicker({ value, onChange }: { value: string; onChange: (id: string) => void }) {
  const { t } = useTranslation()
  const sites = useSites()
  return (
    <div className={ui.field}>
      <label htmlFor="labels-site">{t('labels.site')}</label>
      <select id="labels-site" value={value} onChange={(e) => onChange(e.target.value)} aria-describedby="labels-site-hint">
        <option value="">{t('labels.chooseSite')}</option>
        {sites.data?.map((s) => (
          <option key={s.id} value={s.id}>
            {s.name}
          </option>
        ))}
      </select>
      <p id="labels-site-hint" className={ui.fieldHint}>
        {t('labels.siteHint')}
      </p>
    </div>
  )
}
