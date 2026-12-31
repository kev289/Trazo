import { useTranslation } from 'react-i18next'
import type { LiveStatus as Status } from '@/features/live/hooks/useLiveUpdates'
import { cx } from '@/lib/ui'

// A small sign of whether the stock on screen is updating by itself.
// Plain on purpose: the final design comes later.
export function LiveStatus({ status }: { status: Status }) {
  const { t } = useTranslation()
  return (
    <p
      className={cx(
        'mr-2 flex items-center gap-2 whitespace-nowrap text-sm font-semibold',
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
