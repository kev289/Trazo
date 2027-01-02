import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Select } from '@/components/ui/Select'
import { FIELDS, REQUIRED_FIELDS, exportUrl, type Field } from '@/features/sheets/api'
import { useImportWizard } from '@/features/sheets/hooks/useImportWizard'
import { useCurrentSite } from '@/features/sites/currentSite'
import { errorMessage, fieldErrorMessage } from '@/lib/errors'
import { cx, ui } from '@/lib/ui'

// Import and export: bring a spreadsheet in (products with their opening
// stock) and take the products, the stock and the history out to Excel or CSV.
export function DataPage() {
  const { t } = useTranslation()
  const current = useCurrentSite()

  return (
    <>
      <Link to="/settings" className={ui.backLink}>
        {t('settings.backToSettings')}
      </Link>
      <header className={ui.pageHeader}>
        <div>
          <h1>{t('sheets.title')}</h1>
          <p className={ui.pageHeaderSub}>{t('sheets.subtitle')}</p>
        </div>
      </header>

      <div className={ui.stack}>
        <ImportWizard defaultSiteId={current.siteId} />

        <section className={cx(ui.card, ui.form)} aria-labelledby="export-title">
          <h2 id="export-title">{t('sheets.export.title')}</h2>
          <p className="text-muted">
            {current.site ? t('sheets.export.oneSite', { site: current.site.name }) : t('sheets.export.allSites')}
          </p>
          <ExportRow label={t('sheets.export.products')} hint={t('sheets.export.productsHint')} kind="products" siteId={current.siteId} />
          <ExportRow label={t('sheets.export.movements')} hint={t('sheets.export.movementsHint')} kind="movements" siteId={current.siteId} />
        </section>
      </div>
    </>
  )
}

function ExportRow({ label, hint, kind, siteId }: { label: string; hint: string; kind: 'products' | 'movements'; siteId: string | null }) {
  const { t } = useTranslation()
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 border-t border-line py-4">
      <div>
        <b>{label}</b>
        <p className="m-0 text-sm text-muted">{hint}</p>
      </div>
      <div className="flex gap-2">
        <a className={ui.button('default', 'small')} href={exportUrl(kind, 'xlsx', siteId)} download aria-label={`${label}: Excel`}>
          {t('sheets.export.xlsx')}
        </a>
        <a className={ui.button('default', 'small')} href={exportUrl(kind, 'csv', siteId)} download aria-label={`${label}: CSV`}>
          {t('sheets.export.csv')}
        </a>
      </div>
    </div>
  )
}

function ImportWizard({ defaultSiteId }: { defaultSiteId: string | null }) {
  const { t } = useTranslation()
  const w = useImportWizard(defaultSiteId)
  const current = useCurrentSite()

  return (
    <section className={ui.card} aria-labelledby="import-title">
      <h2 id="import-title">{t('sheets.import.title')}</h2>

      {w.error && (
        <p className={ui.notice('error')} role="alert">
          {errorMessage(w.error)}
        </p>
      )}

      {w.step === 'file' && (
        <div className={ui.field}>
          <label htmlFor="import-file">{t('sheets.import.file')}</label>
          <input
            id="import-file"
            type="file"
            accept=".xlsx,.csv"
            disabled={w.reading}
            onChange={(e) => {
              const f = e.target.files?.[0]
              if (f) w.choose(f)
            }}
          />
          <p className={ui.fieldHint}>{w.reading ? t('sheets.import.reading') : t('sheets.import.fileHint')}</p>
        </div>
      )}

      {w.step === 'mapping' && w.info && (
        <>
          <p className="text-muted">{t('sheets.import.mappingHint', { name: w.file?.name, count: w.info.row_count })}</p>
          <div className="grid gap-x-4 md:grid-cols-2">
            {FIELDS.map((field) => (
              <MappingField key={field} field={field} headers={w.info!.headers} column={w.mapping[field]} onChange={(c) => w.mapField(field, c)} />
            ))}
          </div>
          <div className={ui.formRow}>
            <div className={ui.field}>
              <label htmlFor="import-site">{t('sheets.import.defaultSite')}</label>
              <Select
                id="import-site"
                value={w.siteId}
                onChange={w.setSiteId}
                options={[{ value: '', label: t('sheets.import.noDefaultSite') }, ...current.sites.map((s) => ({ value: s.id, label: s.name }))]}
              />
              <p className={ui.fieldHint}>{t('sheets.import.defaultSiteHint')}</p>
            </div>
            <div className={ui.field}>
              <label htmlFor="import-unit">{t('sheets.import.defaultUnit')}</label>
              <input id="import-unit" value={w.unit} maxLength={200} onChange={(e) => w.setUnit(e.target.value)} />
              <p className={ui.fieldHint}>{t('sheets.import.defaultUnitHint')}</p>
            </div>
          </div>
          <Sample headers={w.info.headers} rows={w.info.sample} />
          {w.missing.length > 0 && (
            <p className={ui.notice('warning')}>
              {t('sheets.import.missing', { fields: w.missing.map((f) => t(`sheets.fields.${f}`)).join(', ') })}
            </p>
          )}
          <div className={ui.formActions}>
            <button type="button" className={ui.button()} onClick={w.restart}>
              {t('sheets.import.otherFile')}
            </button>
            <button type="button" className={ui.button('primary')} onClick={w.runCheck} disabled={w.missing.length > 0 || w.running}>
              {w.running ? t('sheets.import.checking') : t('sheets.import.check')}
            </button>
          </div>
        </>
      )}

      {w.step === 'check' && w.check && (
        <>
          <p className={ui.notice(w.check.problem_count > 0 ? 'warning' : 'ok')} role="status">
            {t('sheets.import.summary', { products: w.check.products, entries: w.check.entries })}
            {w.check.categories_created.length > 0 &&
              ' ' + t('sheets.import.newCategories', { names: w.check.categories_created.join(', ') })}
            {w.check.problem_count > 0 && ' ' + t('sheets.import.problems', { count: w.check.problem_count })}
          </p>
          {w.check.problems.length > 0 && <Problems problems={w.check.problems} />}
          <div className={ui.formActions}>
            <button type="button" className={ui.button()} onClick={() => w.setStep('mapping')} disabled={w.running}>
              {t('sheets.import.backToMapping')}
            </button>
            <button type="button" className={ui.button('primary')} onClick={w.runImport} disabled={w.check.products === 0 || w.running}>
              {w.running ? t('sheets.import.importing') : t('sheets.import.run', { count: w.check.products })}
            </button>
          </div>
        </>
      )}

      {w.step === 'done' && w.done && (
        <>
          <p className={ui.notice('ok')} role="status">
            {t('sheets.import.done', { products: w.done.products, entries: w.done.entries })}
          </p>
          <div className={ui.formActions}>
            <Link to="/products" className={ui.button()}>
              {t('sheets.import.seeProducts')}
            </Link>
            <button type="button" className={ui.button()} onClick={w.restart}>
              {t('sheets.import.another')}
            </button>
          </div>
        </>
      )}
    </section>
  )
}

function MappingField({ field, headers, column, onChange }: { field: Field; headers: string[]; column?: number; onChange: (c: number | null) => void }) {
  const { t } = useTranslation()
  const id = `map-${field}`
  const required = REQUIRED_FIELDS.includes(field)
  return (
    <div className={ui.field}>
      <label htmlFor={id}>
        {t(`sheets.fields.${field}`)}
        {!required && <span className="text-muted"> ({t('sheets.import.optional')})</span>}
      </label>
      <Select
        id={id}
        value={column === undefined ? '' : String(column)}
        onChange={(v) => onChange(v === '' ? null : Number(v))}
        options={[{ value: '', label: t('sheets.import.notInFile') }, ...headers.map((h, i) => ({ value: String(i), label: h || t('sheets.import.column', { n: i + 1 }) }))]}
      />
    </div>
  )
}

function Sample({ headers, rows }: { headers: string[]; rows: string[][] }) {
  const { t } = useTranslation()
  if (rows.length === 0) return null
  return (
    <div className="mb-4 overflow-x-auto rounded-md border border-line">
      <table className={ui.table} aria-label={t('sheets.import.sample')}>
        <thead>
          <tr>
            {headers.map((h, i) => (
              <th key={i}>{h}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, i) => (
            <tr key={i}>
              {row.map((c, j) => (
                <td key={j}>{c}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function Problems({ problems }: { problems: { line: number; sku: string; name: string; problems: Record<string, string> }[] }) {
  const { t } = useTranslation()
  return (
    <div className="mb-4 max-h-96 overflow-auto rounded-md border border-line">
      <table className={ui.table} aria-label={t('sheets.import.problemRows')}>
        <thead>
          <tr>
            <th className={ui.numHead}>{t('sheets.import.line')}</th>
            <th>{t('sheets.fields.sku')}</th>
            <th>{t('sheets.import.whatFails')}</th>
          </tr>
        </thead>
        <tbody>
          {problems.map((p) => (
            <tr key={p.line}>
              <td className={ui.numCell}>{p.line}</td>
              <td className="font-mono">{p.sku || '—'}</td>
              <td>
                {Object.entries(p.problems)
                  .map(([field, code]) => `${isField(field) ? t(`sheets.fields.${field}`) : field}: ${fieldErrorMessage(code)}`)
                  .join(' · ')}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function isField(field: string): field is Field {
  return (FIELDS as readonly string[]).includes(field)
}
