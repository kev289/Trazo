import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { useLocation } from 'react-router'
import App from './App'
import { mockApi, profile, renderWithProviders, sites } from './test/utils'

function Where() {
  const location = useLocation()
  return <p data-testid="where">{JSON.stringify({ path: location.pathname, state: location.state })}</p>
}

describe('signing out from the user menu', () => {
  it('ends on a clean login, which does not remember the page left behind', async () => {
    mockApi({
      'GET /me': () => ({ body: profile('admin') }),
      'GET /sites': () => ({ body: { sites } }),
      'GET /categories': () => ({ body: { categories: [] } }),
      'GET /products': () => ({ body: { products: [] } }),
      'GET /alerts': () => ({ body: { alerts: [], unacknowledged: 0 } }),
      'POST /auth/logout': () => ({ status: 204 }),
    })
    renderWithProviders(
      <>
        <App />
        <Where />
      </>,
      { route: '/labels' },
    )

    await userEvent.click(await screen.findByRole('button', { name: /Tu cuenta/ }))
    await userEvent.click(screen.getByRole('button', { name: 'Cerrar sesión' }))

    expect(await screen.findByRole('button', { name: 'Entrar' })).toBeInTheDocument()
    expect(screen.getByTestId('where')).toHaveTextContent('{"path":"/login","state":null}')
  })
})
