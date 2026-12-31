import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { Link, useLocation, useNavigate } from 'react-router'
import { SiteSelector } from '@/features/sites/components/SiteSelector'
import { ProductsPage } from '@/features/products/pages/ProductsPage'
import { chooseOption, fasteners, mockApi, profile, renderWithProviders, screw, screwItem, SITE_B, sites, type ApiCall } from '@tests/utils'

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

    await chooseOption(screen.getByLabelText('Categoría'), 'Tornillería')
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

// The page with what surrounds it: the dock's link, the browser's back button,
// the site selector, and the address on screen.
function Surroundings() {
  const navigate = useNavigate()
  const location = useLocation()
  return (
    <>
      <Link to="/products">dock: Productos</Link>
      <button type="button" onClick={() => navigate(-1)}>
        atrás
      </button>
      <SiteSelector />
      <p data-testid="address">{location.search}</p>
      <ProductsPage />
    </>
  )
}

function renderWithSurroundings(route = '/products') {
  const fake = mockApi({
    'GET /me': () => ({ body: profile('admin') }),
    'GET /sites': () => ({ body: { sites } }),
    'GET /categories': () => ({ body: { categories: [] } }),
    'GET /products': () => ({ body: { products: [screwItem], page: 1, limit: 25 } }),
  })
  renderWithProviders(<Surroundings />, { route, path: '/products' })
  return fake
}

const searchBox = () => screen.getByLabelText('Buscar productos')
const address = () => screen.getByTestId('address')

describe('ProductsPage search box', () => {
  it('is emptied by Products in the dock, and back brings the search again', async () => {
    renderWithSurroundings()
    await userEvent.type(searchBox(), 'tornillo')
    await waitFor(() => expect(address()).toHaveTextContent('?q=tornillo'))

    await userEvent.click(screen.getByRole('link', { name: 'dock: Productos' }))
    expect(searchBox()).toHaveValue('')
    expect(address()).toHaveTextContent('')

    await userEvent.click(screen.getByRole('button', { name: 'atrás' }))
    expect(searchBox()).toHaveValue('tornillo')
  })

  it('is emptied even before the typed text reached the address', async () => {
    renderWithSurroundings()
    await userEvent.type(searchBox(), 'torn')
    await userEvent.click(screen.getByRole('link', { name: 'dock: Productos' }))

    expect(searchBox()).toHaveValue('')
    await new Promise((r) => setTimeout(r, 400)) // longer than the typing delay
    expect(address()).toHaveTextContent('')
  })

  it('keeps what is being typed when a filter changes', async () => {
    renderWithSurroundings()
    await userEvent.type(searchBox(), 'torn')
    await userEvent.click(screen.getByRole('button', { name: 'Bajo el mínimo' }))
    expect(searchBox()).toHaveValue('torn')
    await waitFor(() => expect(address()).toHaveTextContent('q=torn'))
  })
})

describe('ProductsPage page and site', () => {
  it('keeps the page of a link while the session and the sites load', async () => {
    const { calls } = renderWithSurroundings('/products?page=3')
    await screen.findByRole('button', { name: /Todas las sedes/ })
    await screen.findByText('Tornillo M6 x 20')
    expect(address()).toHaveTextContent('?page=3')
    expect(calls.filter((c) => c.path === '/products').at(-1)!.url.searchParams.get('page')).toBe('3')
  })

  it('goes back to page 1 when another site is chosen', async () => {
    const { calls } = renderWithSurroundings('/products?page=3&stock=low')
    await userEvent.click(await screen.findByRole('button', { name: /Todas las sedes/ }))
    await userEvent.click(screen.getByRole('menuitemradio', { name: 'Planta norte' }))

    await waitFor(() => expect(address()).toHaveTextContent('?stock=low'))
    expect(address()).not.toHaveTextContent('page')
    await waitFor(() => {
      const last = calls.filter((c) => c.path === '/products').at(-1)!.url.searchParams
      expect([last.get('site_id'), last.get('page')]).toEqual([SITE_B, '1'])
    })
  })
})
