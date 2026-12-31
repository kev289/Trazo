import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { AlertsPage } from '@/features/alerts/pages/AlertsPage'
import type { Alert } from '@/features/alerts/api'
import { mockApi, renderWithProviders, screw, SITE_A, SITE_B } from '@tests/utils'

const unseen: Alert = {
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

const seen: Alert = {
  ...unseen,
  id: 'a2',
  site_id: SITE_B,
  site_name: 'Planta norte',
  quantity: 0,
  acknowledged_at: '2026-12-31T15:10:00Z',
  acknowledged_by_name: 'Ana',
}

describe('AlertsPage', () => {
  it('lists the active alerts with their stock and minimum', async () => {
    mockApi({ 'GET /alerts': () => ({ body: { alerts: [unseen, seen], active: 2, unacknowledged: 1 } }) })
    renderWithProviders(<AlertsPage />)

    const row = (await screen.findByText('Bodega central')).closest('tr')!
    expect(within(row).getByRole('link', { name: screw.name })).toHaveAttribute('href', `/products/${screw.id}`)
    expect(within(row).getByText('3 und')).toBeInTheDocument()
    expect(within(row).getByText('5')).toBeInTheDocument()

    const seenRow = screen.getByText('Planta norte').closest('tr')!
    expect(within(seenRow).getByText('Vista por Ana')).toBeInTheDocument()
    expect(within(seenRow).queryByRole('button')).not.toBeInTheDocument()
  })

  it('says when there is nothing below the minimum', async () => {
    mockApi({ 'GET /alerts': () => ({ body: { alerts: [], active: 0, unacknowledged: 0 } }) })
    renderWithProviders(<AlertsPage />)
    expect(await screen.findByText(/No hay alertas/)).toBeInTheDocument()
  })

  it('acknowledges an alert and refreshes the list', async () => {
    let acknowledged = false
    const { calls } = mockApi({
      'GET /alerts': () => ({
        body: {
          alerts: [acknowledged ? { ...unseen, acknowledged_at: '2026-12-31T15:20:00Z', acknowledged_by_name: 'Oscar' } : unseen],
          active: 1,
          unacknowledged: acknowledged ? 0 : 1,
        },
      }),
      'POST /alerts/a1/acknowledge': () => {
        acknowledged = true
        return { body: {} }
      },
    })
    renderWithProviders(<AlertsPage />)

    await userEvent.click(await screen.findByRole('button', { name: `Marcar como vista la alerta de ${screw.name} en Bodega central` }))
    expect(await screen.findByText('Vista por Oscar')).toBeInTheDocument()
    expect(calls.filter((c) => c.method === 'POST')).toHaveLength(1)
  })

  it('explains an alert that closed in the meantime', async () => {
    mockApi({
      'GET /alerts': () => ({ body: { alerts: [unseen], active: 1, unacknowledged: 1 } }),
      'POST /alerts/a1/acknowledge': () => ({ status: 409, body: { code: 'alert_resolved' } }),
    })
    renderWithProviders(<AlertsPage />)

    await userEvent.click(await screen.findByRole('button', { name: /Marcar como vista/ }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Esa alerta ya se cerró')
  })
})
