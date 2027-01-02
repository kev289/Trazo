import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { SecurityPage } from '@/features/security/pages/SecurityPage'
import { deviceName, type AuthEvent } from '@/features/security/api'
import { mockApi, profile, renderWithProviders } from '@tests/utils'

const withEmail = (role: 'admin' | 'operator') => {
  const p = profile(role)
  return { ...p, user: { ...p.user, email: 'ana@example.com' } }
}

const failed: AuthEvent = {
  id: 'e1',
  kind: 'login_failed',
  email: 'ana@example.com',
  ip: '198.51.100.7',
  user_agent: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36',
  created_at: '2027-01-02T15:00:00Z',
  user_id: 'u1',
  user_name: 'Ana',
}

function render(role: 'admin' | 'operator', extra: Parameters<typeof mockApi>[0] = {}) {
  const api = mockApi({
    'GET /me': () => ({ body: withEmail(role) }),
    'GET /security/events': () => ({ body: { events: [failed] } }),
    'GET /organization/support': () => ({ body: { until: null } }),
    ...extra,
  })
  renderWithProviders(<SecurityPage />, { route: '/settings/security', path: '/settings/security' })
  return api
}

describe('SecurityPage', () => {
  it('changes the password once the new one is typed twice', async () => {
    const { calls } = render('operator', { 'POST /me/password': () => ({ status: 204 }) })
    await userEvent.type(await screen.findByLabelText('Contraseña actual'), 'old-password')
    await userEvent.type(screen.getByLabelText('Contraseña nueva'), 'new-password-1')
    await userEvent.type(screen.getByLabelText('Repite la contraseña nueva'), 'new-password-2')
    expect(screen.getByText('No es igual a la contraseña nueva')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Cambiar contraseña' })).toBeDisabled()

    await userEvent.clear(screen.getByLabelText('Repite la contraseña nueva'))
    await userEvent.type(screen.getByLabelText('Repite la contraseña nueva'), 'new-password-1')
    await userEvent.click(screen.getByRole('button', { name: 'Cambiar contraseña' }))
    expect(calls.find((c) => c.path === '/me/password')?.body).toEqual({ current_password: 'old-password', new_password: 'new-password-1' })
    expect(await screen.findByText(/tus otras sesiones se cerraron/)).toBeInTheDocument()
    expect(screen.getByLabelText('Contraseña actual')).toHaveValue('')
  })

  it('says when the current password is wrong', async () => {
    render('operator', {
      'POST /me/password': () => ({ status: 400, body: { code: 'invalid_input', details: { current_password: 'wrong_password' } } }),
    })
    await userEvent.type(await screen.findByLabelText('Contraseña actual'), 'nope-nope')
    await userEvent.type(screen.getByLabelText('Contraseña nueva'), 'new-password-1')
    await userEvent.type(screen.getByLabelText('Repite la contraseña nueva'), 'new-password-1')
    await userEvent.click(screen.getByRole('button', { name: 'Cambiar contraseña' }))
    expect(await screen.findByText('No es tu contraseña actual')).toBeInTheDocument()
  })

  it('signs out on every device after confirming', async () => {
    const { calls } = render('operator', { 'POST /auth/logout-all': () => ({ status: 204 }) })
    await userEvent.click(await screen.findByRole('button', { name: 'Cerrar todas las sesiones' }))
    await userEvent.click(screen.getByRole('button', { name: 'Sí, cerrar todas' }))
    expect(calls.some((c) => c.path === '/auth/logout-all')).toBe(true)
  })

  it('shows the sign-in log to admins only', async () => {
    render('admin')
    expect(await screen.findByText('Contraseña incorrecta')).toBeInTheDocument()
    expect(screen.getByText('198.51.100.7')).toBeInTheDocument()
    expect(screen.getByText('Chrome · Windows')).toBeInTheDocument()
  })

  it('hides the log from operators', async () => {
    const { calls } = render('operator')
    expect(await screen.findByLabelText('Contraseña actual')).toBeInTheDocument()
    expect(screen.queryByText('Inicios de sesión de la empresa')).not.toBeInTheDocument()
    expect(calls.some((c) => c.path === '/security/events')).toBe(false)
  })
})

describe('SecurityPage support access', () => {
  it('lets an admin allow the support for 7 days and take it back', async () => {
    const { calls } = render('admin', { 'PUT /organization/support': ({ body }) => ({ body: { until: body.days ? '2027-01-09T16:00:00Z' : null } }) })
    expect(await screen.findByText('Ahora el soporte de Trazo no tiene acceso.')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Permitir por 7 días' }))
    expect(calls.find((c) => c.path === '/organization/support' && c.method === 'PUT')?.body).toEqual({ days: 7 })
    await userEvent.click(await screen.findByRole('button', { name: 'Quitar el acceso' }))
    expect(calls.filter((c) => c.method === 'PUT').at(-1)?.body).toEqual({ days: 0 })
  })
})

describe('deviceName', () => {
  it('reads the browser and the system', () => {
    expect(deviceName('Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Version/17.0 Mobile/15E148 Safari/604.1')).toBe('Safari · iOS')
    expect(deviceName('Mozilla/5.0 (X11; Linux x86_64; rv:121.0) Gecko/20100101 Firefox/121.0')).toBe('Firefox · Linux')
    expect(deviceName('curl/8.0')).toBeNull()
    expect(deviceName(null)).toBeNull()
  })
})
