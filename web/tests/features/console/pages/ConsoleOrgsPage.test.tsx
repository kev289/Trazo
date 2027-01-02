import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { ConsoleOrgsPage } from '@/features/console/pages/ConsoleOrgsPage'
import type { ConsoleOrg } from '@/features/console/api'
import { chooseOption, mockApi, renderWithProviders } from '@tests/utils'

const clinic: ConsoleOrg = {
  id: 'o1',
  name: 'Clínica Demo',
  status: 'active',
  plan: 'pilot',
  created_at: '2027-01-01T00:00:00Z',
  suspended_at: null,
  support_access_until: '2027-01-09T00:00:00Z',
  users: 4,
  sites: 2,
  last_used_at: '2027-01-02T15:00:00Z',
}

function render(extra: Parameters<typeof mockApi>[0] = {}) {
  const api = mockApi({
    'GET /console/orgs': () => ({ body: { organizations: [clinic, { ...clinic, id: 'o2', name: 'Taller Demo', status: 'suspended', support_access_until: null, last_used_at: null }] } }),
    'GET /console/events': () => ({ body: { events: [{ id: 'e1', kind: 'org_created', email: 'ana@example.com', detail: null, ip: null, created_at: '2027-01-01T00:00:00Z', admin_name: 'Kevin', org_name: 'Clínica Demo', org_id: 'o1' }] } }),
    ...extra,
  })
  renderWithProviders(<ConsoleOrgsPage />, { route: '/console', path: '/console' })
  return api
}

describe('ConsoleOrgsPage', () => {
  it('lists the companies with their status and use', async () => {
    render()
    expect(await screen.findByRole('link', { name: 'Clínica Demo' })).toBeInTheDocument()
    expect(screen.getByText('Permite soporte')).toBeInTheDocument()
    expect(screen.getByText('Suspendida')).toBeInTheDocument()
    expect(screen.getByText('Nunca ha entrado')).toBeInTheDocument()
    expect(screen.getAllByText('2 sedes')).toHaveLength(2)
    expect(await screen.findByText(/Empresa creada · Clínica Demo · ana@example.com/)).toBeInTheDocument()
  })

  it('creates a company and shows its admin link once', async () => {
    const { calls } = render({
      'POST /console/orgs': () => ({ status: 201, body: { organization: { ...clinic, id: 'o3', name: 'Barbería Demo' }, link: 'https://app.example.com/invite/T' } }),
    })
    await userEvent.type(await screen.findByLabelText('Empresa'), 'Barbería Demo')
    await userEvent.type(screen.getByLabelText('Correo del administrador'), 'dueno@example.com')
    await chooseOption(screen.getByLabelText('Plan'), 'Licencia mensual')
    await userEvent.click(screen.getByRole('button', { name: 'Crear empresa' }))
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ company: 'Barbería Demo', site: '', admin_email: 'dueno@example.com', plan: 'monthly' })
    expect(await screen.findByText('https://app.example.com/invite/T')).toBeInTheDocument()
  })
})
