import { useState } from 'react'
import { Select } from '@/components/ui/Select'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { dayRange, useHistory, type HistoryItem } from '@/features/movements/api'
import { signed } from './MovementForm'
import { useSession } from '@/features/auth/api'
import { useCurrentSite, useOnSiteChange } from '@/features/sites/currentSite'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'
import { currentLanguage } from '@/i18n'
import { cx, ui } from '@/lib/ui'

// The history of movements, newest first, with filters by site and dates.
// The site filter is the current site of the site selector: changing it here
// changes it everywhere, so the screens never disagree on which site is shown.
// With productId it shows only that product (the product's page uses it).

const DATE_LOCALES = { es: 'es-CO', en: 'en-US' } as const

export function MovementHistory({ productId }: { productId?: string }) {
  const { t } = useTranslation()
  const session = useSession()
  const current = useCurrentSite()
  const isAdmin = session.data?.user.role === 'admin'
  // An operator's history is already their site's (the API sees to it).
  const siteId = isAdmin ? (current.siteId ?? '') : ''
  const setSiteId = (id: string) => current.setSite(id || null)
  const [fromDay, setFromDay] = useState('')
  const [toDay, setToDay] = useState('')
  const [page, setPage] = useState(1)
  useOnSiteChange(() => setPage(1))

  // Days come from <input type="date"> as YYYY-MM-DD.
  const range = dayRange(fromDay, toDay)
  const invalidRange = fromDay !== '' && toDay !== '' && toDay < fromDay
  const query = useHistory({ productId, siteId: siteId || undefined, ...(invalidRange ? {} : range), page })

  // Any filter change goes back to the first page.
  function change(set: (v: string) => void) {
    return (v: string) => {
      set(v)
      setPage(1)
    }
  }

  const rows = query.data?.movements ?? []

  return (
    <section className="rounded-lg border border-line bg-surface [&>h2]:mb-3 [&>h2]:px-5 [&>h2]:pt-5" aria-labelledby="history-title">
      <h2 id="history-title">{t('movements.history.title')}</h2>

      <div className="flex flex-wrap gap-x-4 px-5 pt-4 [&>div]:flex-[0_1_220px]">
        {/* An operator only sees their own site, so they get no site filter. */}
        {isAdmin && (
          <div className={ui.field}>
            <label htmlFor="history-site">{t('movements.history.site')}</label>
            <Select
              id="history-site"
              value={siteId}
              onChange={setSiteId}
              options={[
                { value: '', label: t('movements.history.allSites') },
                ...current.sites.map((s) => ({ value: s.id, label: s.name })),
              ]}
            />
          </div>
        )}
        <div className={ui.field}>
          <label htmlFor="history-from">{t('movements.history.from')}</label>
          <input id="history-from" type="date" value={fromDay} onChange={(e) => change(setFromDay)(e.target.value)} />
        </div>
        <div className={ui.field}>
          <label htmlFor="history-to">{t('movements.history.to')}</label>
          <input
            id="history-to"
            type="date"
            value={toDay}
            onChange={(e) => change(setToDay)(e.target.value)}
            aria-invalid={invalidRange ? true : undefined}
          />
          {invalidRange && <p className={ui.fieldError}>{t('fieldErrors.before_from')}</p>}
        </div>
      </div>

      {query.isPending ? (
        <Loading text={t('movements.history.loading')} />
      ) : query.isError ? (
        <ErrorWithRetry error={query.error} onRetry={() => query.refetch()} />
      ) : rows.length === 0 ? (
        <p className={ui.state}>{page > 1 ? t('movements.history.noMore') : t('movements.history.empty')}</p>
      ) : (
        <>
          <div className="overflow-x-auto">
            <table className={ui.table}>
              <thead>
                <tr>
                  <th>{t('movements.history.date')}</th>
                  <th>{t('movements.history.type')}</th>
                  {!productId && <th>{t('movements.history.product')}</th>}
                  <th>{t('movements.history.site')}</th>
                  <th className={ui.numHead}>{t('movements.history.quantity')}</th>
                  <th className="max-md:hidden">{t('movements.history.user')}</th>
                  <th className="max-md:hidden">{t('movements.history.note')}</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((m) => (
                  <Row key={m.id} m={m} showProduct={!productId} />
                ))}
              </tbody>
            </table>
          </div>

          <nav className="mt-4 flex items-center justify-end gap-4 px-5 pb-5" aria-label={t('movements.history.pages')}>
            <button type="button" className={ui.button()} disabled={page <= 1} onClick={() => setPage(page - 1)}>
              {t('products.previous')}
            </button>
            <span>{t('products.page', { page })}</span>
            <button
              type="button"
              className={ui.button()}
              disabled={!query.data?.has_more}
              onClick={() => setPage(page + 1)}
            >
              {t('products.next')}
            </button>
          </nav>
        </>
      )}
    </section>
  )
}

function Row({ m, showProduct }: { m: HistoryItem; showProduct: boolean }) {
  const { t } = useTranslation()
  const date = new Date(m.created_at).toLocaleString(DATE_LOCALES[currentLanguage()], {
    dateStyle: 'medium',
    timeStyle: 'short',
  })

  // A transfer row says where it went (negative) or where it came from (positive).
  let site = m.site_name
  if (m.type === 'transfer' && m.counterpart_site_name) {
    site += ' ' + t(m.quantity < 0 ? 'movements.history.toSite' : 'movements.history.fromSite', {
      site: m.counterpart_site_name,
    })
  }

  return (
    <tr>
      <td>
        <time dateTime={m.created_at}>{date}</time>
      </td>
      <td>
        <span className={ui.badge(`move-${m.type}`)}>{t(`movements.types.${m.type}`)}</span>
      </td>
      {showProduct && (
        <td>
          <Link to={`/products/${m.product_id}`}>{m.product_name}</Link>{' '}
          <span className="font-mono text-muted">{m.product_sku}</span>
        </td>
      )}
      <td>{site}</td>
      <td className={cx(ui.numCell, ui.quantity, m.quantity < 0 ? 'text-fg' : 'text-accent-text')}>
        {signed(m.quantity)} {m.product_unit}
      </td>
      <td className="max-md:hidden">{m.user_name}</td>
      <td className="max-md:hidden">{m.note ?? t('common.none')}</td>
    </tr>
  )
}
