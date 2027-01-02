import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { InvitePage } from '@/features/people/pages/InvitePage'
import { mockApi, profile, renderWithProviders } from '@tests/utils'

function render(extra: Parameters<typeof mockApi>[0] = {}) {
  const api = mockApi({
    'GET /me': () => ({ status: 401, body: { code: 'no_session' } }),
    'GET /auth/invitations/TOKEN': () => ({ body: { company: 'Clínica Demo', email: 'lu@example.com', role: 'operator', site_name: 'Consultorio 1' } }),
    ...extra,
  })
  renderWithProviders(<InvitePage />, { route: '/invite/TOKEN', path: '/invite/:token' })
  return api
}

describe('InvitePage', () => {
  it('shows who invites and creates the account', async () => {
    const { calls } = render({ 'POST /auth/invitations/TOKEN/accept': () => ({ status: 201, body: profile('operator') }) })
    expect(await screen.findByText('Clínica Demo te invita como operario de Consultorio 1.')).toBeInTheDocument()
    expect(screen.getByText('Entrarás con el correo lu@example.com.')).toBeInTheDocument()
    await userEvent.type(screen.getByLabelText('Tu nombre'), 'Lucía')
    await userEvent.type(screen.getByLabelText('Contraseña'), 'safe-password-1')
    await userEvent.type(screen.getByLabelText('Repite la contraseña'), 'safe-password-1')
    await userEvent.click(screen.getByRole('button', { name: 'Crear mi cuenta' }))
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ name: 'Lucía', password: 'safe-password-1' })
    expect(await screen.findByText('home page')).toBeInTheDocument()
  })

  it('says when the link is no good', async () => {
    render({ 'GET /auth/invitations/TOKEN': () => ({ status: 404, body: { code: 'invitation_unusable' } }) })
    expect(await screen.findByRole('alert')).toHaveTextContent('Este enlace ya no sirve')
  })

  it('does not use the link when someone is already signed in', async () => {
    render({ 'GET /me': () => ({ body: profile('admin') }) })
    expect(await screen.findByText(/Ya hay una sesión abierta con Oscar/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Crear mi cuenta' })).not.toBeInTheDocument()
  })
})
