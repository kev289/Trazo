import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes } from 'react-router'
import { describe, expect, it } from 'vitest'
import { PurchaseListsPage } from '@/features/purchases/pages/PurchaseListsPage'
import { chooseOption, mockApi, profile, renderWithProviders, sites, SITE_A } from '@tests/utils'

function Page() {
  return (
    <Routes>
      <Route path="/purchases" element={<PurchaseListsPage />} />
      <Route path="/purchases/:id" element={<p>list page</p>} />
    </Routes>
  )
}

describe('PurchaseListsPage', () => {
  it('creates the list of the chosen site and opens it', async () => {
    const { calls } = mockApi({
      'GET /me': () => ({ body: profile('admin') }),
      'GET /sites': () => ({ body: { sites } }),
      'GET /purchase-lists': () => ({ body: { lists: [] } }),
      'POST /purchase-lists': () => ({ status: 201, body: { id: 'new', items: [] } }),
    })
    renderWithProviders(<Page />, { route: '/purchases' })

    expect(await screen.findByText('Todavía no hay listas de compras.')).toBeInTheDocument()
    await chooseOption(screen.getByLabelText('Sede'), 'Bodega central')
    await userEvent.click(screen.getByRole('button', { name: 'Crear lista desde las alertas' }))

    expect(await screen.findByText('list page')).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ site_id: SITE_A })
  })

  it('goes to the open list when the site already has one', async () => {
    mockApi({
      'GET /me': () => ({ body: profile('admin') }),
      'GET /sites': () => ({ body: { sites } }),
      'GET /purchase-lists': () => ({
        body: {
          lists: [
            {
              id: 'l1',
              site_id: SITE_A,
              site_name: 'Bodega central',
              status: 'open',
              created_at: '2027-01-02T15:00:00Z',
              created_by_name: 'Ana',
              closed_at: null,
              item_count: 2,
            },
          ],
        },
      }),
      'POST /purchase-lists': () => ({ status: 409, body: { code: 'purchase_list_open', details: { list_id: 'l1' } } }),
    })
    renderWithProviders(<Page />, { route: '/purchases' })

    expect(await screen.findByText('Abierta')).toBeInTheDocument()
    await chooseOption(screen.getByLabelText('Sede'), 'Bodega central')
    await userEvent.click(screen.getByRole('button', { name: 'Crear lista desde las alertas' }))
    expect(await screen.findByText('list page')).toBeInTheDocument()
  })
})
