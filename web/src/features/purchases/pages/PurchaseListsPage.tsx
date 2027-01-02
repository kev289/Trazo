import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import { Select } from '@/components/ui/Select'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'
import { openListId, useCreatePurchaseList, usePurchaseLists, type PurchaseStatus } from '@/features/purchases/api'
import { useCurrentSite } from '@/features/sites/currentSite'
import { errorMessage } from '@/lib/errors'
import { formatDateTime } from '@/lib/format'
import { ui } from '@/lib/ui'

// The purchase lists: one open list per site, made from its stock alerts.
export function PurchaseListsPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const lists = usePurchaseLists()
  const create = useCreatePurchaseList()
  const current = useCurrentSite()
  const [siteId, setSiteId] = useState(current.siteId ?? '')
  const chosen = siteId || current.siteId || ''

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!chosen) return
    create.mutate(chosen, {
      onSuccess: (list) => navigate(`/purchases/${list.id}`),
      onError: (error) => {
        // The site already has an open list: that is the one to work on.
        const open = openListId(error)
        if (open) navigate(`/purchases/${open}`)
      },
    })
  }

  return (
    <>
      <header className={ui.pageHeader}>
        <div>
          <h1>{t('purchases.title')}</h1>
          <p className={ui.pageHeaderSub}>{t('purchases.subtitle')}</p>
        </div>
        {/* Once bought, the supplier's electronic invoice is entered from here. */}
        <div className={ui.pageHeaderActions}>
          <Link to="/invoices" className={ui.button()}>
            {t('purchases.invoices')}
          </Link>
        </div>
      </header>

      <form className={ui.card + ' mb-6'} onSubmit={submit} aria-label={t('purchases.create')}>
        <div className="flex flex-wrap items-end gap-4 [&>div]:mb-0">
          <div className={ui.field + ' min-w-[220px] flex-1'}>
            <label htmlFor="purchase-site">{t('purchases.site')}</label>
            <Select
              id="purchase-site"
              value={chosen}
              onChange={setSiteId}
              options={[
                { value: '', label: t('purchases.pickSite') },
                ...current.sites.map((s) => ({ value: s.id, label: s.name })),
              ]}
            />
          </div>
          <button type="submit" className={ui.button('primary')} disabled={!chosen || create.isPending}>
            {create.isPending ? t('purchases.creating') : t('purchases.create')}
          </button>
        </div>
        <p className={ui.fieldHint + ' mt-3'}>{t('purchases.createHint')}</p>
        {create.isError && !openListId(create.error) && (
          <p className={ui.notice('error') + ' mt-3 mb-0'} role="alert">
            {errorMessage(create.error)}
          </p>
        )}
      </form>

      {lists.isPending ? (
        <Loading text={t('purchases.loading')} />
      ) : lists.isError ? (
        <ErrorWithRetry error={lists.error} onRetry={() => lists.refetch()} />
      ) : lists.data.length === 0 ? (
        <p className={ui.state}>{t('purchases.empty')}</p>
      ) : (
        <section className={ui.cardTable}>
          <table className={ui.table}>
            <thead>
              <tr>
                <th>{t('purchases.columns.site')}</th>
                <th>{t('purchases.columns.status')}</th>
                <th className={ui.numHead}>{t('purchases.columns.items')}</th>
                <th className="max-md:hidden">{t('purchases.columns.created')}</th>
              </tr>
            </thead>
            <tbody>
              {lists.data.map((list) => (
                <tr key={list.id} className={ui.rowLink} onClick={() => navigate(`/purchases/${list.id}`)}>
                  <td>
                    <Link to={`/purchases/${list.id}`} onClick={(e) => e.stopPropagation()}>
                      {list.site_name}
                    </Link>
                  </td>
                  <td>
                    <StatusBadge status={list.status} />
                  </td>
                  <td className={ui.numCell}>{list.item_count}</td>
                  <td className="max-md:hidden">
                    {formatDateTime(list.created_at)} · {list.created_by_name}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}
    </>
  )
}

export function StatusBadge({ status }: { status: PurchaseStatus }) {
  const { t } = useTranslation()
  return <span className={ui.badge(status === 'open' ? 'default' : 'muted')}>{t(`purchases.status.${status}`)}</span>
}
