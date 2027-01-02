import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes } from 'react-router'
import { describe, expect, it } from 'vitest'
import { CountsPage } from '@/features/counts/pages/CountsPage'
import { chooseOption, fasteners, mockApi, profile, renderWithProviders, sites, SITE_A } from '@tests/utils'

function Page() {
  return (
    <Routes>
      <Route path="/counts" element={<CountsPage />} />
      <Route path="/counts/:id" element={<p>count page</p>} />
    </Routes>
  )
}

function render(role: 'admin' | 'operator', post?: () => { status: number; body: unknown }) {
  return mockApi({
    'GET /me': () => ({ body: profile(role) }),
    'GET /sites': () => ({ body: { sites } }),
    'GET /categories': () => ({ body: { categories: [fasteners] } }),
    'GET /counts': () => ({ body: { counts: [] } }),
    ...(post ? { 'POST /counts': post } : {}),
  })
}

describe('CountsPage', () => {
  it('opens a cycle count of one shelf', async () => {
    const { calls } = render('admin', () => ({ status: 201, body: { id: 'c9' } }))
    renderWithProviders(<Page />, { route: '/counts' })

    await chooseOption(await screen.findByLabelText('Sede'), 'Bodega central')
    await userEvent.click(screen.getByRole('radio', { name: 'Cíclico' }))
    expect(screen.getByRole('button', { name: 'Abrir conteo' })).toBeDisabled()
    await userEvent.type(screen.getByLabelText('Estante o ubicación'), 'C07')
    await userEvent.click(screen.getByRole('button', { name: 'Abrir conteo' }))

    expect(await screen.findByText('count page')).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({
      site_id: SITE_A,
      kind: 'cycle',
      category_id: null,
      location_prefix: 'C07',
      note: null,
    })
  })

  it('goes to the open count when the site has one', async () => {
    render('admin', () => ({ status: 409, body: { code: 'count_open', details: { count_id: 'c1' } } }))
    renderWithProviders(<Page />, { route: '/counts' })
    await chooseOption(await screen.findByLabelText('Sede'), 'Bodega central')
    await userEvent.click(screen.getByRole('button', { name: 'Abrir conteo' }))
    expect(await screen.findByText('count page')).toBeInTheDocument()
  })

  it('does not offer operators to open a count', async () => {
    render('operator')
    renderWithProviders(<Page />, { route: '/counts' })
    expect(await screen.findByText('Todavía no hay conteos.')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Abrir conteo' })).not.toBeInTheDocument()
  })
})
