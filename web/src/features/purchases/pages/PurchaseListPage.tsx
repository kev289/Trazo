import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'
import { AddPurchaseItem } from '@/features/purchases/components/AddPurchaseItem'
import { PurchaseItemRow } from '@/features/purchases/components/PurchaseItemRow'
import { useReceiveForm } from '@/features/purchases/hooks/useReceiveForm'
import { StatusBadge } from '@/features/purchases/pages/PurchaseListsPage'
import {
  exportUrl,
  groupBySupplier,
  useAddPurchaseItem,
  useCancelPurchaseList,
  useDeletePurchaseItem,
  usePurchaseList,
  useReceivePurchaseList,
  useUpdatePurchaseItem,
  type PurchaseList,
} from '@/features/purchases/api'
import { errorMessage } from '@/lib/errors'
import { formatDateTime } from '@/lib/format'
import { ui } from '@/lib/ui'

export function PurchaseListPage() {
  const { t } = useTranslation()
  const { id = '' } = useParams()
  const query = usePurchaseList(id)

  return (
    <>
      <Link to="/purchases" className={ui.backLink}>
        ← {t('purchases.back')}
      </Link>
      {query.isPending ? (
        <Loading text={t('purchases.loading')} />
      ) : query.isError ? (
        <ErrorWithRetry error={query.error} onRetry={() => query.refetch()} />
      ) : (
        <PurchaseListView list={query.data} />
      )}
    </>
  )
}

function PurchaseListView({ list }: { list: PurchaseList }) {
  const { t } = useTranslation()
  const update = useUpdatePurchaseItem(list.id)
  const remove = useDeletePurchaseItem(list.id)
  const add = useAddPurchaseItem(list.id)
  const receive = useReceivePurchaseList(list.id)
  const cancel = useCancelPurchaseList(list.id)
  const form = useReceiveForm(list.items)
  const [confirmCancel, setConfirmCancel] = useState(false)
  const [received, setReceived] = useState(false)

  const open = list.status === 'open'
  const busy = update.isPending || remove.isPending || add.isPending
  const mode = !open ? 'closed' : form.active ? 'receive' : 'edit'
  const failed = [update, remove, add, receive, cancel].find((m) => m.isError)?.error

  function confirmReceipt() {
    if (!form.valid) return
    receive.mutate(form.payload, {
      onSuccess: () => {
        form.stop()
        setReceived(true)
      },
    })
  }

  return (
    <>
      <header className={ui.pageHeader}>
        <div>
          <h1>{t('purchases.detailTitle', { site: list.site_name })}</h1>
          <p className={ui.pageHeaderSub}>
            <StatusBadge status={list.status} />{' '}
            {t('purchases.createdBy', { name: list.created_by_name, date: formatDateTime(list.created_at) })}
            {list.closed_at &&
              ' · ' +
                t(list.status === 'received' ? 'purchases.receivedBy' : 'purchases.cancelledBy', {
                  name: list.closed_by_name ?? t('common.none'),
                  date: formatDateTime(list.closed_at),
                })}
          </p>
        </div>
        <div className={ui.pageHeaderActions}>
          {list.items.length > 0 && (
            <>
              <a className={ui.button()} href={exportUrl(list.id, 'xlsx')} download>
                {t('purchases.export.xlsx')}
              </a>
              <a className={ui.button()} href={exportUrl(list.id, 'csv')} download>
                {t('purchases.export.csv')}
              </a>
              <a className={ui.button()} href={exportUrl(list.id, 'pdf')} download>
                {t('purchases.export.pdf')}
              </a>
            </>
          )}
          {open && !form.active && list.items.length > 0 && (
            <button type="button" className={ui.button('primary')} onClick={form.start}>
              {t('purchases.receive.start')}
            </button>
          )}
        </div>
      </header>

      {received && (
        <p className={ui.notice('ok')} role="status">
          {t('purchases.receive.done')}
        </p>
      )}
      {failed && (
        <p className={ui.notice('error')} role="alert">
          {errorMessage(failed)}
        </p>
      )}
      {form.active && (
        <p className={ui.notice('info')}>{t('purchases.receive.hint')}</p>
      )}

      {list.items.length === 0 ? (
        <p className={ui.state}>{open ? t('purchases.emptyList') : t('purchases.emptyClosed')}</p>
      ) : (
        groupBySupplier(list.items).map((group) => (
          <section key={group.supplier ?? ''} className={ui.cardTable + ' mb-5'} aria-label={group.supplier ?? t('purchases.noSupplier')}>
            <div className="flex items-baseline justify-between gap-3 px-5 pt-5">
              <h2 className="m-0 text-lg">{group.supplier ?? t('purchases.noSupplier')}</h2>
              <a className="text-sm" href={exportUrl(list.id, 'pdf', group.supplier ?? '')} download>
                {t('purchases.export.supplierPdf')}
              </a>
            </div>
            <table className={ui.table}>
              <thead>
                <tr>
                  <th>{t('purchases.columns.product')}</th>
                  <th className={ui.numHead + ' max-md:hidden'}>{t('purchases.columns.stock')}</th>
                  <th className={ui.numHead}>{t('purchases.columns.quantity')}</th>
                  <th className={mode === 'edit' ? '' : ui.numHead}>
                    {mode === 'edit' ? t('purchases.columns.supplier') : t('purchases.columns.arrived')}
                  </th>
                </tr>
              </thead>
              <tbody>
                {group.items.map((item) =>
                  mode === 'edit' ? (
                    <PurchaseItemRow
                      key={`${item.id}-${item.quantity}-${item.supplier}`}
                      mode="edit"
                      item={item}
                      busy={busy}
                      onSave={(v) => update.mutate(v)}
                      onRemove={() => remove.mutate(item.id)}
                    />
                  ) : mode === 'receive' ? (
                    <PurchaseItemRow
                      key={item.id}
                      mode="receive"
                      item={item}
                      value={form.values[item.id] ?? ''}
                      invalid={form.invalid.has(item.id)}
                      onChange={(v) => form.set(item.id, v)}
                    />
                  ) : (
                    <PurchaseItemRow key={item.id} mode="closed" item={item} />
                  ),
                )}
              </tbody>
            </table>
          </section>
        ))
      )}

      {form.active && (
        <div className={ui.formActions}>
          <button type="button" className={ui.button()} onClick={form.stop} disabled={receive.isPending}>
            {t('common.cancel')}
          </button>
          <button type="button" className={ui.button('primary')} onClick={confirmReceipt} disabled={!form.valid || receive.isPending}>
            {receive.isPending ? t('purchases.receive.saving') : t('purchases.receive.confirm')}
          </button>
        </div>
      )}

      {mode === 'edit' && (
        <>
          <AddPurchaseItem items={list.items} busy={busy} onAdd={(productId) => add.mutate({ product_id: productId, quantity: 1 })} />
          <div className="mt-8 flex flex-wrap items-center gap-3 border-t border-line pt-5">
            {confirmCancel ? (
              <>
                <span>{t('purchases.cancel.question')}</span>
                <button type="button" className={ui.button('danger', 'small')} disabled={cancel.isPending} onClick={() => cancel.mutate()}>
                  {t('purchases.cancel.confirm')}
                </button>
                <button type="button" className={ui.button('default', 'small')} onClick={() => setConfirmCancel(false)}>
                  {t('purchases.cancel.keep')}
                </button>
              </>
            ) : (
              <button type="button" className={ui.button('default', 'small')} onClick={() => setConfirmCancel(true)}>
                {t('purchases.cancel.start')}
              </button>
            )}
          </div>
        </>
      )}
    </>
  )
}
