import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { ProductsPage } from './ProductsPage'
import { mockApi, renderWithProviders, screw, screwItem } from '../../test/utils'

describe('ProductsPage', () => {
  it('searches with what is typed, tolerating typos on the API side', async () => {
    const { calls } = mockApi({
      'GET /products': ({ url }) => ({
        body: { products: url.searchParams.get('q') ? [screwItem] : [], page: 1, limit: 25 },
      }),
    })
    renderWithProviders(<ProductsPage />, { route: '/products', path: '/products' })

    await userEvent.type(screen.getByLabelText('Buscar productos'), 'tornilo m6')
    expect(await screen.findByText('Tornillo M6 x 20')).toBeInTheDocument()
    await waitFor(() => expect(calls.some((c) => c.url.searchParams.get('q') === 'tornilo m6')).toBe(true))
  })

  it('opens the product when Enter is pressed with its exact code (a scanner)', async () => {
    mockApi({
      'GET /products': () => ({ body: { products: [], page: 1, limit: 25 } }),
      [`GET /products/code/${screw.barcode}`]: () => ({ body: screw }),
    })
    renderWithProviders(<ProductsPage />, { route: '/products', path: '/products' })

    await userEvent.type(screen.getByLabelText('Buscar productos'), `${screw.barcode}{Enter}`)
    expect(await screen.findByText('product page')).toBeInTheDocument()
  })
})
