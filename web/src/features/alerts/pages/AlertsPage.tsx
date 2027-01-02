import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useAcknowledgeAlert, useAlerts, type Alert } from '@/features/alerts/api'
import { useIsAdmin } from '@/features/auth/components/AdminOnly'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'
import { errorMessage } from '@/lib/errors'
import { formatDateTime, formatNumber } from '@/lib/format'
import { ui } from '@/lib/ui'

// The active minimum stock alerts: the ones nobody has seen first. An alert
// goes away by itself when the stock is back above the minimum; acknowledging
// it only says "I saw it, I am on it".
export function AlertsPage() {
  const { t } = useTranslation()
  const query = useAlerts()
  const acknowledge = useAcknowledgeAlert()
  const isAdmin = useIsAdmin()

  return (
    <>
      <header className={ui.pageHeader}>
        <div>
          <h1>{t('alerts.title')}</h1>
          <p className="text-muted">{t('alerts.subtitle')}</p>
        </div>
        {/* What is low is what to buy: an admin goes from here to the purchase list. */}
        {isAdmin && (
          <div className={ui.pageHeaderActions}>
            <Link to="/purchases" className={ui.button()}>
              {t('alerts.purchaseList')}
            </Link>
          </div>
        )}
      </header>

      {acknowledge.isError && (
        <p className={ui.notice('error')} role="alert">
          {errorMessage(acknowledge.error)}
        </p>
      )}

      {query.isPending ? (
        <Loading text={t('alerts.loading')} />
      ) : query.isError ? (
        <ErrorWithRetry error={query.error} onRetry={() => query.refetch()} />
      ) : query.data.alerts.length === 0 ? (
        <p className={ui.state}>{t('alerts.empty')}</p>
      ) : (
        <section className={ui.cardTable}>
          <table className={ui.table}>
            <thead>
              <tr>
                <th>{t('alerts.columns.product')}</th>
                <th>{t('alerts.columns.site')}</th>
                <th className={ui.numHead}>{t('alerts.columns.quantity')}</th>
                <th className={ui.numHead}>{t('alerts.columns.minimum')}</th>
                <th className="max-md:hidden">{t('alerts.columns.since')}</th>
                <th>{t('alerts.columns.status')}</th>
              </tr>
            </thead>
            <tbody>
              {query.data.alerts.map((alert) => (
                <AlertRow
                  key={alert.id}
                  alert={alert}
                  busy={acknowledge.isPending && acknowledge.variables === alert.id}
                  onAcknowledge={() => acknowledge.mutate(alert.id)}
                />
              ))}
            </tbody>
          </table>
        </section>
      )}
    </>
  )
}

function AlertRow({ alert, busy, onAcknowledge }: { alert: Alert; busy: boolean; onAcknowledge: () => void }) {
  const { t } = useTranslation()
  const out = alert.quantity <= 0
  return (
    <tr>
      <td>
        <Link to={`/products/${alert.product_id}`}>{alert.product_name}</Link>
        <div className="font-mono text-muted">{alert.sku}</div>
      </td>
      <td>{alert.site_name}</td>
      <td className={ui.numCell}>
        <span className={ui.badge(out ? 'out' : 'low')}>
          {formatNumber(alert.quantity)} {alert.unit}
        </span>
      </td>
      <td className={ui.numCell}>{formatNumber(alert.min_stock)}</td>
      <td className="max-md:hidden">{formatDateTime(alert.opened_at)}</td>
      <td>
        {alert.acknowledged_at ? (
          <span className="text-muted">
            {t('alerts.acknowledgedBy', { name: alert.acknowledged_by_name ?? t('common.none') })}
          </span>
        ) : (
          <button
            type="button"
            className={ui.button()}
            onClick={onAcknowledge}
            disabled={busy}
            aria-label={t('alerts.acknowledgeLabel', { product: alert.product_name, site: alert.site_name })}
          >
            {busy ? t('alerts.acknowledging') : t('alerts.acknowledge')}
          </button>
        )}
      </td>
    </tr>
  )
}
