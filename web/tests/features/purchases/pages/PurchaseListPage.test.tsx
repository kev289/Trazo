import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { PurchaseListPage } from '@/features/purchases/pages/PurchaseListPage'
import type { PurchaseItem, PurchaseList } from '@/features/purchases/api'
import { mockApi, profile, renderWithProviders, screw, sites, SITE_A } from '@tests/utils'

const screws: PurchaseItem = {
  id: 'i1',
  product_id: screw.id,
  sku: screw.sku,
  product_name: screw.name,
  unit: 'und',
  supplier: 'Ferretería Norte',
  quantity: 18,
  received_quantity: null,
  movement_id: null,
  stock: 2,
  min_stock: 5,
  target_stock: 20,
}

const cable: PurchaseItem = {
  ...screws,
  id: 'i2',
  product_id: 'p2',
  sku: 'CAB-12',
  product_name: 'Cable 12 AWG',
  unit: 'm',
  supplier: null,
  quantity: 7,
  stock: 1,
  min_stock: 4,
  target_stock: 8,
}

const openList: PurchaseList = {
  id: 'l1',
  site_id: SITE_A,
  site_name: 'Bodega central',
  status: 'open',
  created_at: '2027-01-02T15:00:00Z',
  created_by_name: 'Ana',
  closed_at: null,
  closed_by_name: null,
  items: [screws, cable],
}

function render(list: PurchaseList, extra: Parameters<typeof mockApi>[0] = {}) {
  const api = mockApi({
    'GET /me': () => ({ body: profile('admin') }),
    'GET /sites': () => ({ body: { sites } }),
    'GET /purchase-lists/l1': () => ({ body: list }),
    ...extra,
  })
  renderWithProviders(<PurchaseListPage />, { route: '/purchases/l1', path: '/purchases/:id' })
  return api
}

describe('PurchaseListPage', () => {
  it('shows the items grouped by supplier, with what the site has', async () => {
    render(openList)
    const norte = await screen.findByRole('region', { name: 'Ferretería Norte' })
    expect(within(norte).getByRole('link', { name: screw.name })).toBeInTheDocument()
    expect(within(norte).getByText('mín. 5 · objetivo 20')).toBeInTheDocument()
    expect(within(norte).getByLabelText(`Cantidad a comprar de ${screw.name}`)).toHaveValue('18')

    const none = screen.getByRole('region', { name: 'Sin proveedor' })
    expect(within(none).getByText('Cable 12 AWG')).toBeInTheDocument()
    expect(within(none).getByRole('link', { name: 'PDF de este proveedor' }).getAttribute('href')).toContain('supplier=')
    expect(screen.getByRole('link', { name: 'Excel' }).getAttribute('href')).toContain('format=xlsx')
  })

  it('saves a changed quantity when leaving the field', async () => {
    const { calls } = render(openList, {
      'PUT /purchase-lists/l1/items/i1': ({ body }) => ({ body: { ...openList, items: [{ ...screws, quantity: body.quantity }, cable] } }),
    })
    const input = await screen.findByLabelText(`Cantidad a comprar de ${screw.name}`)
    await userEvent.clear(input)
    await userEvent.type(input, '25{Enter}')
    expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ quantity: 25, supplier: 'Ferretería Norte' })
  })

  it('does not save when nothing changed', async () => {
    const { calls } = render(openList)
    const input = await screen.findByLabelText(`Cantidad a comprar de ${screw.name}`)
    await userEvent.click(input)
    await userEvent.tab()
    expect(calls.some((c) => c.method === 'PUT')).toBe(false)
  })

  it('receives the list with what arrived', async () => {
    const received: PurchaseList = {
      ...openList,
      status: 'received',
      closed_at: '2027-01-02T16:00:00Z',
      closed_by_name: 'Ana',
      items: [
        { ...screws, received_quantity: 18, movement_id: 'm1' },
        { ...cable, received_quantity: 3, movement_id: 'm2' },
      ],
    }
    const { calls } = render(openList, { 'POST /purchase-lists/l1/receive': () => ({ body: received }) })

    await userEvent.click(await screen.findByRole('button', { name: 'Marcar recibida' }))
    const arrived = screen.getByLabelText('Cantidad que llegó de Cable 12 AWG')
    expect(arrived).toHaveValue('7')
    await userEvent.clear(arrived)
    await userEvent.type(arrived, '3')
    await userEvent.click(screen.getByRole('button', { name: 'Confirmar recepción' }))

    expect(await screen.findByText(/las entradas quedaron registradas/)).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
      items: [
        { item_id: 'i1', quantity: 18 },
        { item_id: 'i2', quantity: 3 },
      ],
    })
    expect(screen.getByText('Recibida')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Marcar recibida' })).not.toBeInTheDocument()
  })

  it('will not receive with an empty quantity', async () => {
    render(openList)
    await userEvent.click(await screen.findByRole('button', { name: 'Marcar recibida' }))
    await userEvent.clear(screen.getByLabelText('Cantidad que llegó de Cable 12 AWG'))
    expect(screen.getByRole('button', { name: 'Confirmar recepción' })).toBeDisabled()
  })

  it('asks before cancelling the list', async () => {
    const { calls } = render(openList, {
      'POST /purchase-lists/l1/cancel': () => ({ body: { ...openList, status: 'cancelled', closed_at: '2027-01-02T16:00:00Z', closed_by_name: 'Ana' } }),
    })
    await userEvent.click(await screen.findByRole('button', { name: 'Cancelar lista' }))
    expect(calls.some((c) => c.path.endsWith('/cancel'))).toBe(false)
    await userEvent.click(screen.getByRole('button', { name: 'Sí, cancelar' }))
    expect(await screen.findByText('Cancelada')).toBeInTheDocument()
  })
})
