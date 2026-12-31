import { useTranslation } from 'react-i18next'
import type { LiveStatus as Status } from './useLiveUpdates'

// A small sign of whether the stock on screen is updating by itself.
// Plain on purpose: the final design comes later.
export function LiveStatus({ status }: { status: Status }) {
  const { t } = useTranslation()
  return (
    <p className={`live-status live-status--${status}`} role="status">
      <span className="live-status__dot" aria-hidden="true" />
      {t(`live.${status}`)}
    </p>
  )
}
