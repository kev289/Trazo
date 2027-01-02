import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { ConsoleOrgPage } from '@/features/console/pages/ConsoleOrgPage'
import type { ConsoleOrgDetail } from '@/features/console/api'
import { mockApi, renderWithProviders } from '@tests/utils'

const org: ConsoleOrgDetail = {
  id: 'o1',
  name: 'Clínica Demo',
  status: 'active',
  plan: 'pilot',
  created_at: '2027-01-01T00:00:00Z',
  suspended_at: null,
  support_access_until: null,
  users: 4,
  sites: 1,
  last_used_at: null,
  admins: [{ id: 'u1', name: 'Ana', email: 'ana@example.com', active: true, last_sign_in: null }],
  site_list: [{ id: 's1', name: 'Consultorio 1', active: true }],
  invitations: [{ id: 'i1', email: 'luis@example.com', role: 'admin', created_at: '2027-01-02T00:00:00Z', expires_at: '2027-01-09T00:00:00Z' }],
}

function render(extra: Parameters<typeof mockApi>[0] = {}) {
  const api = mockApi({ 'GET /console/orgs/o1': () => ({ body: org }), ...extra })
  renderWithProviders(<ConsoleOrgPage />, { route: '/console/orgs/o1', path: '/console/orgs/:id' })
  return api
}

describe('ConsoleOrgPage', () => {
  it('shows the admins, the pending invitations and the sites, never the inventory', async () => {
    render()
    expect(await screen.findByRole('heading', { name: 'Clínica Demo' })).toBeInTheDocument()
    expect(screen.getByText('ana@example.com')).toBeInTheDocument()
    expect(screen.getByText('luis@example.com')).toBeInTheDocument()
    expect(screen.getByText('Consultorio 1')).toBeInTheDocument()
    expect(screen.getByText(/no muestra productos, stock ni movimientos/)).toBeInTheDocument()
  })

  it('suspends the company after confirming', async () => {
    const { calls } = render({ 'POST /console/orgs/o1/suspend': () => ({ body: { ...org, status: 'suspended' } }) })
    await userEvent.click(await screen.findByRole('button', { name: 'Suspender empresa' }))
    await userEvent.click(screen.getByRole('button', { name: 'Sí, suspender Clínica Demo' }))
    expect(calls.some((c) => c.path === '/console/orgs/o1/suspend')).toBe(true)
  })

  it('invites another admin and shows the link', async () => {
    const { calls } = render({ 'POST /console/orgs/o1/admins': () => ({ status: 201, body: { organization: org, link: 'https://app.example.com/invite/X' } }) })
    await userEvent.type(await screen.findByLabelText('Invitar otro administrador'), 'nuevo@example.com')
    await userEvent.click(screen.getByRole('button', { name: 'Invitar' }))
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ email: 'nuevo@example.com' })
    expect(await screen.findByText('https://app.example.com/invite/X')).toBeInTheDocument()
  })
})
