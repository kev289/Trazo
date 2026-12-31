import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { SitesPage } from '@/features/sites/pages/SitesPage'
import { mockApi, renderWithProviders, SITE_A, SITE_B, sites } from '@tests/utils'

const withInactive = [...sites, { id: 'c3', name: 'Sede vieja', active: false, created_at: '2026-12-01T00:00:00Z' }]

describe('SitesPage', () => {
  it('lists every site, inactive ones included', async () => {
    const { calls } = mockApi({ 'GET /sites': () => ({ body: { sites: withInactive } }) })
    renderWithProviders(<SitesPage />)

    const row = (await screen.findByText('Sede vieja')).closest('tr')!
    expect(within(row).getByText('Inactiva')).toBeInTheDocument()
    expect(within(row).getByRole('button', { name: 'Reactivar Sede vieja' })).toBeInTheDocument()
    expect(calls[0].url.searchParams.get('include_inactive')).toBe('true')
  })

  it('adds a site', async () => {
    const { calls } = mockApi({
      'GET /sites': () => ({ body: { sites } }),
      'POST /sites': ({ body }) => ({ status: 201, body: { id: 'n', name: body.name, active: true, created_at: '' } }),
    })
    renderWithProviders(<SitesPage />)

    await userEvent.type(await screen.findByLabelText('Nueva sede'), 'Planta sur{Enter}')
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ name: 'Planta sur' })
    expect(await screen.findByLabelText('Nueva sede')).toHaveValue('')
  })

  it('explains why a site cannot be deactivated', async () => {
    mockApi({
      'GET /sites': () => ({ body: { sites } }),
      [`POST /sites/${SITE_A}/deactivate`]: () => ({ status: 409, body: { code: 'site_has_users', details: { users: '3' } } }),
      [`POST /sites/${SITE_B}/deactivate`]: () => ({ status: 409, body: { code: 'site_has_stock', details: { quantity: '1500' } } }),
    })
    renderWithProviders(<SitesPage />)

    await userEvent.click(await screen.findByRole('button', { name: 'Desactivar Bodega central' }))
    expect(await screen.findByText(/Hay 3 usuarios activos en esta sede/)).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Desactivar Planta norte' }))
    expect(await screen.findByText(/todavía tiene 1\.500 unidades/)).toBeInTheDocument()
  })

  it('renames a site in its row', async () => {
    const { calls } = mockApi({
      'GET /sites': () => ({ body: { sites } }),
      [`PUT /sites/${SITE_B}`]: ({ body }) => ({ body: { ...sites[1], name: body.name } }),
    })
    renderWithProviders(<SitesPage />)

    await userEvent.click(await screen.findByRole('button', { name: 'Renombrar Planta norte' }))
    const input = screen.getByDisplayValue('Planta norte')
    await userEvent.clear(input)
    await userEvent.type(input, 'Planta 2{Enter}')
    expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ name: 'Planta 2' })
  })
})
