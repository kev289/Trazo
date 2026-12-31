import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import { MovementForm } from './MovementForm'
import { MovementHistory } from './MovementHistory'

// /movements: record a movement on top and see the history below.
// /movements?product=<id> opens the form with that product already chosen
// (the "Record movement" button on a product's page goes here).
export function MovementsPage() {
  const { t } = useTranslation()
  const [params] = useSearchParams()
  const productId = params.get('product') ?? undefined

  return (
    <>
      <header className="page-header">
        <h1>{t('movements.title')}</h1>
      </header>
      <div className="stack">
        {/* key: if the product in the URL changes, the form starts over. */}
        <MovementForm key={productId ?? 'any'} initialProductId={productId} />
        <MovementHistory productId={productId} />
      </div>
    </>
  )
}
