import { useTranslation } from 'react-i18next'
import type { LiveStatus as Status } from '@/features/live/hooks/useLiveUpdates'
import { cx } from '@/lib/ui'

// A small sign of whether the stock on screen is updating by itself. It stays
// in the bottom right corner of the screen, also while the page scrolls (on a
// phone, above the dock when there is one: aboveDock).
export function LiveStatus({ status, aboveDock = false }: { status: Status; aboveDock?: boolean }) {
  const { t } = useTranslation()
  return (
    <p
      className={cx(
        'fixed bottom-[18px] right-[18px] z-30 m-0 flex items-center gap-2 whitespace-nowrap rounded-full border border-line bg-surface px-3.5 py-1.5 text-sm font-semibold shadow-float max-md:right-2',
        aboveDock && 'max-md:bottom-[calc(82px+env(safe-area-inset-bottom,0px))]',
        status === 'live' ? 'text-fg' : 'text-muted',
      )}
      role="status"
    >
      {/* The dot is teal only while live; otherwise an empty ring. */}
      <span
        className={cx(
          'size-[9px] rounded-full border-2',
          status === 'live' ? 'border-accent bg-accent shadow-[0_0_0_4px_var(--accent-soft)]' : 'border-muted',
        )}
        aria-hidden="true"
      />
      {t(`live.${status}`)}
    </p>
  )
}
