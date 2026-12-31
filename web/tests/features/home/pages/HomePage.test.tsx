import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { HomePage } from '@/features/home/pages/HomePage'
import type { Alert } from '@/features/alerts/api'
import type { HistoryItem } from '@/features/movements/api'
import { mockApi, profile, renderWithProviders, screw, SITE_A } from '@tests/utils'

const alert: Alert = {
  id: 'a1',
  product_id: screw.id,
  sku: screw.sku,
  product_name: screw.name,
  unit: 'und',
  site_id: SITE_A,
  site_name: 'Bodega central',
  quantity: 3,
  min_stock: 5,
  opened_at: '2026-12-31T15:00:00Z',
  updated_at: '2026-12-31T15:00:00Z',
  acknowledged_at: null,
  acknowledged_by_name: null,
}

const movement: HistoryItem = {
  id: 'm1',
  product_id: screw.id,
  site_id: SITE_A,
  user_id: 'u1',
  type: 'out',
  quantity: -4,
  note: null,
  transfer_id: null,
  created_at: '2026-12-31T15:30:00Z',
  product_sku: screw.sku,
  product_name: screw.name,
  product_unit: 'und',
  site_name: 'Bodega central',
  user_name: 'Oscar',
  counterpart_site_name: null,
}

function api(alerts: Alert[] = [alert], movements: HistoryItem[] = [movement]) {
  return mockApi({
    'GET /me': () => ({ body: profile('operator') }),
    'GET /alerts': () => ({ body: { alerts, active: alerts.length, unacknowledged: alerts.length } }),
    'GET /movements': () => ({ body: { movements, page: 1, limit: 20, has_more: false } }),
    [`GET /products/code/${screw.sku}`]: () => ({ body: screw }),
  })
}

describe('HomePage', () => {
  it('titles the page with the site and how much is pending', async () => {
    api()
    renderWithProviders(<HomePage />)

    expect(await screen.findByRole('heading', { level: 1, name: 'Bodega central' })).toBeInTheDocument()
    expect(await screen.findByText('1 cosa para revisar')).toBeInTheDocument()
  })

  it('lists what is below the minimum and the latest movements', async () => {
    api()
    renderWithProviders(<HomePage />)

    const review = await screen.findByRole('region', { name: 'Para revisar' })
    const link = await within(review).findByRole('link', { name: /Tornillo M6 x 20/ })
    expect(link).toHaveAttribute('href', `/products/${screw.id}`)
    expect(link).toHaveTextContent('Quedan 3, mínimo 5')

    const recent = screen.getByRole('region', { name: 'Últimos movimientos' })
    expect(await within(recent).findByText('−4')).toBeInTheDocument()
  })

  it('says so when nothing needs attention', async () => {
    api([], [])
    renderWithProviders(<HomePage />)

    expect(await screen.findByText('Todo está por encima del mínimo')).toBeInTheDocument()
    expect(screen.getByText('Nada por revisar.')).toBeInTheDocument()
    expect(await screen.findByText('Todavía no hay movimientos.')).toBeInTheDocument()
  })

  it('opens the product when the search is an exact code', async () => {
    api()
    renderWithProviders(<HomePage />)

    await userEvent.type(screen.getByRole('searchbox', { name: /Buscar/ }), `${screw.sku}{Enter}`)
    expect(await screen.findByText('product page')).toBeInTheDocument()
  })
})
