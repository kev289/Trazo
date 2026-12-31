import { useTranslation } from 'react-i18next'
import { TODAY_LIMIT, useTodayMovements } from '@/features/kiosk/hooks/useTodayMovements'
import { signed } from '@/features/movements/components/MovementForm'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'
import { formatTime } from '@/lib/format'
import { ui } from '@/lib/ui'

// TodayMovements is the kiosk's second column: what has been recorded today at
// this site, so the next person sees what the last ones did. No teal here: it
// stays for the Entry button.
export function TodayMovements({ siteId }: { siteId: string }) {
  const { t } = useTranslation()
  const today = useTodayMovements(siteId)

  return (
    <section className="rounded-lg border border-line bg-surface p-5" aria-labelledby="kiosk-today">
      <h2 id="kiosk-today" className="m-0 border-b border-line-strong pb-3 text-xl">
        {t('kiosk.today')}
      </h2>

      {today.pending && !today.error ? (
        <Loading text={t('kiosk.todayLoading')} />
      ) : today.error ? (
        <ErrorWithRetry error={today.error} onRetry={today.retry} />
      ) : today.movements.length === 0 ? (
        <p className="m-0 py-10 text-center text-lg text-muted">{t('kiosk.todayEmpty')}</p>
      ) : (
        <ul className="m-0 list-none p-0">
          {today.movements.map((m) => (
            <li key={m.id} className="grid grid-cols-[minmax(0,1fr)_auto] gap-x-4 gap-y-1 border-b border-line py-4 last:border-b-0">
              <span className="text-lg font-semibold break-words">{m.product_name}</span>
              <span className="text-right font-display text-xl font-semibold whitespace-nowrap tabular-nums">
                {signed(m.quantity)} {m.product_unit}
              </span>
              <span className="text-muted">
                <time dateTime={m.created_at}>{formatTime(m.created_at)}</time>
                {' · '}
                {m.user_name}
              </span>
              <span className="justify-self-end">
                <span className={ui.badge()}>{t(`movements.types.${m.type}`)}</span>
              </span>
              {m.type === 'transfer' && m.counterpart_site_name && (
                <span className="text-muted">
                  {t(m.quantity < 0 ? 'movements.history.toSite' : 'movements.history.fromSite', {
                    site: m.counterpart_site_name,
                  })}
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
      {today.hasMore && <p className="m-0 pt-3 text-muted">{t('kiosk.todayMore', { count: TODAY_LIMIT })}</p>}
    </section>
  )
}
