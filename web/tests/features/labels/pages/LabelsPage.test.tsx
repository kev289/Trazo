import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { labelsQuery } from '@/features/labels/api'
import { LabelsPage } from '@/features/labels/pages/LabelsPage'
import { chooseOption, SITE_B, screw, screwDetail, sites } from '@tests/utils'

const glove = { ...screw, id: '44444444-4444-4444-8444-444444444444', sku: 'GLV-L', name: 'Guante talla L' }

// A fake API that answers JSON for products and sites, and a "PDF" for labels.
function fakeApi(labels: () => Response = () => pdfResponse(1)) {
  const calls: URL[] = []
  const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
    const url = new URL(String(input), 'http://localhost')
    calls.push(url)
    const json = (body: unknown, status = 200) =>
      new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
    switch (url.pathname) {
      case '/api/labels':
        return labels()
      case `/api/products/${screw.id}`:
        return json(screwDetail)
      case '/api/products':
        return json({ products: [screw, glove], page: 1, limit: 25 })
      case '/api/sites':
        return json({ sites })
      default:
        return json({ code: 'not_found' }, 404)
    }
  })
  vi.stubGlobal('fetch', fetchMock)
  return calls
}

function pdfResponse(count: number) {
  return new Response('%PDF-1.3', {
    status: 200,
    headers: { 'Content-Type': 'application/pdf', 'X-Label-Count': String(count) },
  })
}

function renderLabels(route = '/labels') {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[route]}>
        <Routes>
          <Route path="/labels" element={<LabelsPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

beforeEach(() => {
  // jsdom has no object URLs for files in memory.
  URL.createObjectURL = vi.fn(() => 'blob:trazo-test')
  URL.revokeObjectURL = vi.fn()
})

describe('labelsQuery', () => {
  it('builds the query string of each selection', () => {
    expect(labelsQuery({ productIds: ['a', 'b'], layout: 'letter-2x5', start: 1 })).toBe('layout=letter-2x5&start=1&products=a%2Cb')
    expect(labelsQuery({ siteId: 's', layout: 'letter-3x10', start: 7 })).toBe('layout=letter-3x10&start=7&site_id=s')
  })
})

describe('LabelsPage', () => {
  it('starts with the product of the link and prints it', async () => {
    const calls = fakeApi()
    const user = userEvent.setup()
    renderLabels(`/labels?product=${screw.id}`)

    const picked = await screen.findByRole('list', { name: 'Productos elegidos' })
    expect(within(picked).getByText(screw.name, { exact: false })).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Generar PDF' }))

    expect(await screen.findByRole('link', { name: 'Abrir PDF (1 etiqueta)' })).toHaveAttribute('href', 'blob:trazo-test')
    const request = calls.find((url) => url.pathname === '/api/labels')!
    expect(request.searchParams.get('products')).toBe(screw.id)
    expect(request.searchParams.get('layout')).toBe('letter-2x5')
  })

  it('adds products from the search and removes them', async () => {
    const calls = fakeApi(() => pdfResponse(2))
    const user = userEvent.setup()
    renderLabels()

    const results = await screen.findByRole('list', { name: 'Resultados' })
    await user.click(await within(results).findByRole('checkbox', { name: /Tornillo/ }))
    await user.click(within(results).getByRole('checkbox', { name: /Guante/ }))
    expect(screen.getByText('2 productos elegidos')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: `Quitar ${glove.name}` }))
    expect(screen.getByText('1 producto elegido')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Generar PDF' }))
    await screen.findByRole('link', { name: /Abrir PDF/ })
    expect(calls.find((url) => url.pathname === '/api/labels')!.searchParams.get('products')).toBe(screw.id)
  })

  it('prints a whole site on the small sheet, starting at a free slot', async () => {
    const calls = fakeApi()
    const user = userEvent.setup()
    renderLabels()

    await user.click(screen.getByLabelText('Una sede'))
    await chooseOption(await screen.findByLabelText('Sede'), 'Planta norte')
    await chooseOption(screen.getByLabelText('Tipo de hoja'), 'Carta, 30 por hoja (6,7 × 2,5 cm)')
    await user.clear(screen.getByLabelText('Empezar en la etiqueta'))
    await user.type(screen.getByLabelText('Empezar en la etiqueta'), '25')
    await user.click(screen.getByRole('button', { name: 'Generar PDF' }))

    await screen.findByRole('link', { name: /Abrir PDF/ })
    const params = calls.find((url) => url.pathname === '/api/labels')!.searchParams
    expect(params.get('site_id')).toBe(SITE_B)
    expect(params.get('layout')).toBe('letter-3x10')
    expect(params.get('start')).toBe('25')
    expect(params.get('products')).toBeNull()
  })

  it('checks the selection before asking the API', async () => {
    const calls = fakeApi()
    const user = userEvent.setup()
    renderLabels()

    await user.click(screen.getByRole('button', { name: 'Generar PDF' }))
    expect(screen.getByRole('alert')).toHaveTextContent('Elige al menos un producto')

    await user.click(screen.getByLabelText('Una sede'))
    await user.click(screen.getByRole('button', { name: 'Generar PDF' }))
    expect(screen.getByRole('alert')).toHaveTextContent('Elige una sede')

    expect(calls.some((url) => url.pathname === '/api/labels')).toBe(false)
  })

  it('rejects a start outside the sheet', async () => {
    fakeApi()
    const user = userEvent.setup()
    renderLabels(`/labels?product=${screw.id}`)
    await screen.findByRole('list', { name: 'Productos elegidos' })

    await user.clear(screen.getByLabelText('Empezar en la etiqueta'))
    await user.type(screen.getByLabelText('Empezar en la etiqueta'), '11')
    await user.click(screen.getByRole('button', { name: 'Generar PDF' }))

    expect(screen.getByRole('alert')).toHaveTextContent('Tiene que ser un número del 1 al 10')
  })

  it('shows the API error in the user language', async () => {
    fakeApi(
      () =>
        new Response(JSON.stringify({ code: 'no_products', message: 'no product matches the selection' }), {
          status: 404,
          headers: { 'Content-Type': 'application/json' },
        }),
    )
    const user = userEvent.setup()
    renderLabels()

    await user.click(screen.getByLabelText('Una sede'))
    await chooseOption(await screen.findByLabelText('Sede'), 'Planta norte')
    await user.click(screen.getByRole('button', { name: 'Generar PDF' }))

    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent('No hay productos para imprimir con esa selección'),
    )
  })
})
