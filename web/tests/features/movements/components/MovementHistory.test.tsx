import { saveSite } from '@/features/sites/currentSite'
import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { MovementHistory } from '@/features/movements/components/MovementHistory'
import { chooseOption, mockApi, profile, renderWithProviders, screw, SITE_A, SITE_B, sites } from '@tests/utils'

const rows = [
  {
    id: 'm2',
    product_id: screw.id,
    site_id: SITE_A,
    user_id: 'u1',
    type: 'transfer',
    quantity: -4,
    note: 'turno de noche',
    transfer_id: 't1',
    created_at: '2026-12-31T15:00:00Z',
    product_sku: screw.sku,
    product_name: screw.name,
    product_unit: 'und',
    site_name: 'Bodega central',
    user_name: 'Oscar',
    counterpart_site_name: 'Planta norte',
  },
  {
    id: 'm1',
    product_id: screw.id,
    site_id: SITE_A,
    user_id: 'u1',
    type: 'in',
    quantity: 10,
    note: null,
    transfer_id: null,
    created_at: '2026-12-30T15:00:00Z',
    product_sku: screw.sku,
    product_name: screw.name,
    product_unit: 'und',
    site_name: 'Bodega central',
    user_name: 'Oscar',
    counterpart_site_name: null,
  },
]

function apiFor(role: 'admin' | 'operator') {
  return mockApi({
    'GET /me': () => ({ body: profile(role) }),
    'GET /sites': () => ({ body: { sites } }),
    'GET /movements': () => ({ body: { movements: rows, page: 1, limit: 20, has_more: false } }),
  })
}

describe('MovementHistory', () => {
  it('shows each movement with its sign and, for a transfer, the other site', async () => {
    apiFor('operator')
    renderWithProviders(<MovementHistory />)

    const table = await screen.findByRole('table')
    const [, transferRow, inRow] = within(table).getAllByRole('row')
    expect(transferRow).toHaveTextContent('Transferencia')
    expect(transferRow).toHaveTextContent('Bodega central → Planta norte')
    expect(transferRow).toHaveTextContent('-4 und')
    expect(inRow).toHaveTextContent('Entrada')
    expect(inRow).toHaveTextContent('+10 und')
  })

  it('hides the site filter from an operator, who only sees their site', async () => {
    apiFor('operator')
    renderWithProviders(<MovementHistory />)
    await screen.findByRole('table')
    expect(screen.queryByLabelText('Sede')).not.toBeInTheDocument()
  })

  it('sends the filters to the API, with the days as times in the local time zone', async () => {
    const { calls } = apiFor('admin')
    renderWithProviders(<MovementHistory productId={screw.id} />)
    await screen.findByRole('table')

    await chooseOption(await screen.findByLabelText('Sede'), 'Planta norte')
    await userEvent.type(screen.getByLabelText('Desde el día'), '2026-12-01')
    await userEvent.type(screen.getByLabelText('Hasta el día'), '2026-12-31')

    await waitFor(() => {
      const url = calls.filter((c) => c.path === '/movements').at(-1)!.url
      expect(url.searchParams.get('product_id')).toBe(screw.id)
      expect(url.searchParams.get('site_id')).toBe(SITE_B)
      expect(url.searchParams.get('from')).toBe(new Date(2026, 11, 1).toISOString())
      // "to" is exclusive: the day after the one picked, at 00:00.
      expect(url.searchParams.get('to')).toBe(new Date(2027, 0, 1).toISOString())
    })
  })

  it('does not ask the API when the end day is before the start day', async () => {
    const { calls } = apiFor('admin')
    renderWithProviders(<MovementHistory />)
    await screen.findByRole('table')

    await userEvent.type(screen.getByLabelText('Desde el día'), '2026-12-31')
    await userEvent.type(screen.getByLabelText('Hasta el día'), '2026-12-01')

    expect(await screen.findByText('Tiene que ser después de la fecha inicial')).toBeInTheDocument()
    const last = calls.filter((c) => c.path === '/movements').at(-1)!.url
    expect(last.searchParams.get('to')).toBeNull()
  })

  it('goes back to page 1 when the site changes in the top bar', async () => {
    const { calls } = mockApi({
      'GET /me': () => ({ body: profile('admin') }),
      'GET /sites': () => ({ body: { sites } }),
      'GET /movements': () => ({ body: { movements: [row], page: 1, limit: 20, has_more: true } }),
    })
    const row = {
      id: 'm1', product_id: screw.id, product_sku: screw.sku, product_name: screw.name, product_unit: 'und',
      site_id: SITE_A, site_name: 'Bodega central', user_id: 'u1', user_name: 'Marta', type: 'in', quantity: 1,
      note: null, transfer_id: null, counterpart_site_name: null, created_at: '2026-12-31T10:00:00Z',
    }
    renderWithProviders(<MovementHistory />)
    const last = () => calls.filter((c) => c.path === '/movements').at(-1)!.url.searchParams

    await userEvent.click(await screen.findByRole('button', { name: 'Siguiente' }))
    await waitFor(() => expect(last().get('page')).toBe('2'))

    act(() => saveSite(SITE_B)) // what the top bar's selector does
    await waitFor(() => expect([last().get('site_id'), last().get('page')]).toEqual([SITE_B, '1']))
  })
})

