import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { UserMenu } from '@/components/layout/UserMenu'
import { setLanguage } from '@/i18n'
import { mockApi, profile, renderWithProviders } from '@tests/utils'

afterEach(() => {
  setLanguage('es')
})

function apiFor(role: 'admin' | 'operator') {
  return mockApi({
    'GET /me': () => ({ body: profile(role) }),
    'POST /auth/logout': () => ({ status: 204 }),
  })
}

function renderMenu() {
  return renderWithProviders(<UserMenu />, { route: '/', path: '/' })
}

describe('UserMenu', () => {
  it('shows the name and the role, in the active language', async () => {
    apiFor('admin')
    renderMenu()
    const button = await screen.findByRole('button', { name: 'Tu cuenta: Oscar · Administrador' })
    expect(button).toHaveTextContent('Oscar · Administrador')

    setLanguage('en')
    expect(await screen.findByRole('button', { name: 'Your account: Oscar · Admin' })).toBeInTheDocument()
  })

  it('closes with Escape and gives the focus back to its button', async () => {
    apiFor('operator')
    renderMenu()
    const button = await screen.findByRole('button', { name: /Oscar · Operario/ })

    await userEvent.click(button)
    expect(button).toHaveAttribute('aria-expanded', 'true')
    await userEvent.keyboard('{Escape}')

    expect(screen.queryByRole('button', { name: 'Cerrar sesión' })).not.toBeInTheDocument()
    expect(button).toHaveFocus()
  })

  it('signs out with POST /auth/logout', async () => {
    const { calls } = apiFor('admin')
    renderWithProviders(<UserMenu />, { route: '/products', path: '/products' })

    await userEvent.click(await screen.findByRole('button', { name: /Oscar/ }))
    await userEvent.click(screen.getByRole('button', { name: 'Cerrar sesión' }))

    await waitFor(() => expect(calls.some((c) => c.method === 'POST' && c.path === '/auth/logout')).toBe(true))
    // The session is gone from the cache, so there is nobody to show.
    await waitFor(() => expect(screen.queryByRole('button', { name: /Oscar/ })).not.toBeInTheDocument())
  })

  it('closes when the focus moves past it', async () => {
    apiFor('admin')
    renderWithProviders(
      <>
        <UserMenu />
        <button type="button">siguiente</button>
      </>,
    )
    await userEvent.click(await screen.findByRole('button', { name: /Oscar/ }))
    await userEvent.tab()
    expect(screen.getByRole('button', { name: 'Cerrar sesión' })).toHaveFocus() // still inside
    await userEvent.tab()

    expect(screen.queryByRole('button', { name: 'Cerrar sesión' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'siguiente' })).toHaveFocus()
  })
})

