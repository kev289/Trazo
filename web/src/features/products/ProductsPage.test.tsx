import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { ProductsPage } from './ProductsPage'
import { fasteners, mockApi, profile, renderWithProviders, screw, screwItem, SITE_B, sites, type ApiCall } from '../../test/utils'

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

describe('ProductsPage filters', () => {
  function api() {
    return mockApi({
      'GET /me': () => ({ body: profile('admin') }),
      'GET /sites': () => ({ body: { sites } }),
      'GET /categories': () => ({ body: { categories: [fasteners] } }),
      'GET /products': ({ url }) => ({
        body: { products: url.searchParams.get('stock') === 'out' ? [] : [screwItem], page: 1, limit: 25 },
      }),
    })
  }
  const lastList = (calls: ApiCall[]) => calls.filter((c) => c.path === '/products').at(-1)!.url.searchParams

  it('shows the total stock, the stock by site and the state of each product', async () => {
    api()
    renderWithProviders(<ProductsPage />, { route: '/products', path: '/products' })
    const row = (await screen.findByText('Tornillo M6 x 20')).closest('tr')!
    expect(row).toHaveTextContent('12 und')
    expect(row).toHaveTextContent('Bodega central · 12')
    expect(row).toHaveTextContent('OK')
    expect(screen.getByRole('columnheader', { name: 'Stock total' })).toBeInTheDocument()
  })

  it('sends the stock state, the category and the current site to the API', async () => {
    localStorage.setItem('trazo.site', SITE_B)
    const { calls } = api()
    renderWithProviders(<ProductsPage />, { route: '/products', path: '/products' })
    await screen.findByText('Tornillo M6 x 20')
    expect(lastList(calls).get('site_id')).toBe(SITE_B)
    // With one site there is no "By site" column.
    expect(screen.queryByRole('columnheader', { name: 'Por sede' })).not.toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Bajo el mínimo' }))
    expect(screen.getByRole('button', { name: 'Bajo el mínimo' })).toHaveAttribute('aria-pressed', 'true')
    await waitFor(() => expect(lastList(calls).get('stock')).toBe('low'))

    await screen.findByRole('option', { name: 'Tornillería' })
    await userEvent.selectOptions(screen.getByLabelText('Categoría'), fasteners.id)
    await waitFor(() => expect(lastList(calls).get('category_id')).toBe(fasteners.id))
    // A new filter keeps the others.
    expect(lastList(calls).get('stock')).toBe('low')
  })

  it('offers to clear the filters when nothing matches', async () => {
    api()
    renderWithProviders(<ProductsPage />, { route: '/products?stock=out', path: '/products' })
    expect(await screen.findByText('Ningún producto cumple estos filtros.')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Quitar filtros' }))
    expect(await screen.findByText('Tornillo M6 x 20')).toBeInTheDocument()
  })
})
