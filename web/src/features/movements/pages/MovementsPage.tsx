import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { MovementHistory } from '@/features/movements/components/MovementHistory'
import { useMovementPanel } from '@/features/movements/components/MovementPanel'
import { PlusIcon } from '@/components/ui/Icons'
import { ui } from '@/lib/ui'

// /movements: the history, and a button that opens the side panel to record
// a movement.
// /movements?product=<id> opens the panel with that product already chosen
// (a scan with the "movement" target and the label's QR come here) and shows
// only that product's history.
export function MovementsPage() {
  const { t } = useTranslation()
  const [params] = useSearchParams()
  const productId = params.get('product') ?? undefined
  const panel = useMovementPanel()

  useEffect(() => {
    if (productId) panel.open({ productId })
    // Only when the product in the URL changes, not on every render.
  }, [productId])

  return (
    <>
      <header className={ui.pageHeader}>
        <h1>{t('movements.title')}</h1>
        <div className={ui.pageHeaderActions}>
          {/* A count also changes the stock, with adjustments: it lives next to the history. */}
          <Link to="/counts" className={ui.button()}>
            {t('movements.counts')}
          </Link>
          <button type="button" className={ui.button('primary')} onClick={() => panel.open({ productId })}>
            <PlusIcon />
            {t('movements.form.title')}
          </button>
        </div>
      </header>
      <MovementHistory productId={productId} />
    </>
  )
}
