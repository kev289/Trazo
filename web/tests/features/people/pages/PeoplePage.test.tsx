import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { PeoplePage } from '@/features/people/pages/PeoplePage'
import type { Invitation, User } from '@/features/people/api'
import { chooseOption, mockApi, profile, renderWithProviders, sites, SITE_A } from '@tests/utils'

const me: User = { id: 'u1', site_id: null, name: 'Oscar', badge: null, role: 'admin', email: 'oscar@example.com', active: true, created_at: '2027-01-01T00:00:00Z' }
const pedro: User = { id: 'u2', site_id: SITE_A, name: 'Pedro', badge: 'B-7', role: 'operator', email: null, active: true, created_at: '2027-01-01T00:00:00Z' }
const pending: Invitation = {
  id: 'i1',
  email: 'lu@example.com',
  role: 'operator',
  site_id: SITE_A,
  site_name: 'Bodega central',
  created_at: '2027-01-02T15:00:00Z',
  expires_at: '2027-01-09T15:00:00Z',
  created_by_name: 'Oscar',
}

function render(extra: Parameters<typeof mockApi>[0] = {}) {
  const api = mockApi({
    'GET /me': () => ({ body: profile('admin') }),
    'GET /sites': () => ({ body: { sites } }),
    'GET /users': () => ({ body: { users: [me, pedro] } }),
    'GET /invitations': () => ({ body: { invitations: [pending] } }),
    ...extra,
  })
  renderWithProviders(<PeoplePage />, { route: '/settings/people', path: '/settings/people' })
  return api
}

describe('PeoplePage', () => {
  it('lists the users and the pending invitations', async () => {
    render()
    expect(await screen.findByText('Pedro')).toBeInTheDocument()
    expect(screen.getByText('Carnet B-7')).toBeInTheDocument()
    expect(screen.getByText('lu@example.com')).toBeInTheDocument()
    // Nobody deactivates their own user.
    expect(await screen.findByRole('button', { name: 'Desactivar a Pedro' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Desactivar a Oscar' })).not.toBeInTheDocument()
  })

  it('invites an operator of a site and shows the link once', async () => {
    const { calls } = render({
      'POST /invitations': () => ({ status: 201, body: { invitation: { ...pending, id: 'i2', email: 'new@example.com' }, link: 'https://app.example.com/invite/TOKEN' } }),
    })
    await userEvent.type(await screen.findByLabelText('Correo'), 'new@example.com')
    expect(screen.getByRole('button', { name: 'Crear invitación' })).toBeDisabled()
    await chooseOption(screen.getByLabelText('Sede'), 'Bodega central')
    await userEvent.click(screen.getByRole('button', { name: 'Crear invitación' }))
    expect(calls.find((c) => c.path === '/invitations' && c.method === 'POST')?.body).toEqual({ email: 'new@example.com', role: 'operator', site_id: SITE_A })
    expect(await screen.findByText('https://app.example.com/invite/TOKEN')).toBeInTheDocument()
    expect(screen.getByText(/Solo se muestra esta vez/)).toBeInTheDocument()
  })

  it('invites an admin without a site', async () => {
    const { calls } = render({ 'POST /invitations': () => ({ status: 201, body: { invitation: pending, link: 'x' } }) })
    await userEvent.type(await screen.findByLabelText('Correo'), 'boss@example.com')
    await userEvent.click(screen.getByRole('radio', { name: 'Administrador' }))
    expect(screen.queryByLabelText('Sede')).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Crear invitación' }))
    expect(calls.find((c) => c.path === '/invitations' && c.method === 'POST')?.body).toEqual({ email: 'boss@example.com', role: 'admin', site_id: null })
  })

  it('says when the email already has an account', async () => {
    render({ 'POST /invitations': () => ({ status: 409, body: { code: 'email_in_use' } }) })
    await userEvent.type(await screen.findByLabelText('Correo'), 'taken@example.com')
    await userEvent.click(screen.getByRole('radio', { name: 'Administrador' }))
    await userEvent.click(screen.getByRole('button', { name: 'Crear invitación' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Ese correo ya tiene una cuenta en Trazo')
  })

  it('cancels a pending invitation', async () => {
    const { calls } = render({ 'DELETE /invitations/i1': () => ({ status: 204 }) })
    await userEvent.click(await screen.findByRole('button', { name: 'Cancelar la invitación de lu@example.com' }))
    expect(calls.some((c) => c.method === 'DELETE' && c.path === '/invitations/i1')).toBe(true)
  })

  it('adds an operator with a badge', async () => {
    const { calls } = render({ 'POST /users': () => ({ status: 201, body: { ...pedro, id: 'u3', name: 'Rosa' } }) })
    await userEvent.type(await screen.findByLabelText('Nombre'), 'Rosa')
    await userEvent.type(screen.getByLabelText('Carnet'), 'B-9')
    await chooseOption(screen.getByLabelText('Sede del operario'), 'Bodega central')
    await userEvent.click(screen.getByRole('button', { name: 'Agregar operario' }))
    expect(calls.find((c) => c.path === '/users' && c.method === 'POST')?.body).toEqual({ name: 'Rosa', badge: 'B-9', site_id: SITE_A, role: 'operator' })
    expect(await screen.findByText(/Rosa ya puede usar su carnet/)).toBeInTheDocument()
  })

  it('deactivates a user after confirming', async () => {
    const { calls } = render({ 'POST /users/u2/deactivate': () => ({ body: { ...pedro, active: false } }) })
    await userEvent.click(await screen.findByRole('button', { name: 'Desactivar a Pedro' }))
    await userEvent.click(screen.getByRole('button', { name: 'Sí, desactivar' }))
    expect(calls.some((c) => c.path === '/users/u2/deactivate')).toBe(true)
  })
})
