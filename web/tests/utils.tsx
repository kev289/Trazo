// Helpers shared by the frontend tests.
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactElement } from 'react'
import { MemoryRouter, Route, Routes } from 'react-router'
import { vi } from 'vitest'
import type { Profile } from '@/features/auth/api'
import { MovementPanelProvider } from '@/features/movements/components/MovementPanel'

// renderWithProviders draws a component the way the app does: with a
// TanStack Query client, a router and the movement side panel. Each test gets a new QueryClient, so
// no cache leaks from one test to the next.
export function renderWithProviders(ui: ReactElement, { route = '/', path = '*' } = {}) {
  const queryClient = new QueryClient({
    // retry: false so a failing request fails at once instead of retrying 3 times.
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[route]}>
        <MovementPanelProvider>
          <Routes>
            <Route path={path} element={ui} />
            <Route path="/products/:id" element={<p>product page</p>} />
            <Route path="/home" element={<p>home page</p>} />
          </Routes>
        </MovementPanelProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

// chooseOption opens one of the app's selects and picks an option by its text.
// It waits for the option, which may still be loading.
export async function chooseOption(select: HTMLElement, option: string) {
  await userEvent.click(select)
  await userEvent.click(await screen.findByRole('option', { name: option }))
}

// A fake API. Each handler answers one "METHOD /path" (the path without
// /api and without the query string). A handler can return { status, body }
// or throw to simulate "no connection".
type Reply = { status?: number; body?: unknown }
type Handler = (request: { url: URL; body: any }) => Reply | Promise<Reply>

export type ApiCall = { method: string; path: string; url: URL; body: any }

export function mockApi(handlers: Record<string, Handler>) {
  const calls: ApiCall[] = []
  const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), 'http://localhost')
    const method = init?.method ?? 'GET'
    const path = url.pathname.replace(/^\/api/, '')
    // A file upload sends FormData: the handler gets it as is.
    const body = init?.body instanceof FormData ? init.body : init?.body ? JSON.parse(String(init.body)) : undefined
    calls.push({ method, path, url, body })

    const handler = handlers[`${method} ${path}`]
    if (!handler) {
      return new Response(JSON.stringify({ code: 'not_found' }), { status: 404 })
    }
    const reply = await handler({ url, body })
    // A 204 (DELETE, logout) cannot carry a body.
    if (reply.status === 204) return new Response(null, { status: 204 })
    return new Response(JSON.stringify(reply.body ?? {}), {
      status: reply.status ?? 200,
      headers: { 'Content-Type': 'application/json' },
    })
  })
  vi.stubGlobal('fetch', fetchMock)
  return { calls, fetchMock }
}

// Test data: an organization with two sites.
export const SITE_A = '11111111-1111-4111-8111-111111111111'
export const SITE_B = '22222222-2222-4222-8222-222222222222'

export const sites = [
  { id: SITE_A, name: 'Bodega central', active: true, created_at: '2026-12-01T00:00:00Z' },
  { id: SITE_B, name: 'Planta norte', active: true, created_at: '2026-12-01T00:00:00Z' },
]

export function profile(role: 'admin' | 'operator'): Profile {
  return {
    user: { id: 'u1', name: 'Oscar', email: null, role, site_id: role === 'operator' ? SITE_A : null },
    organization: { id: 'o1', name: 'Test org' },
    site: role === 'operator' ? { id: SITE_A, name: 'Bodega central' } : null,
  }
}

export const screw = {
  id: '33333333-3333-4333-8333-333333333333',
  category_id: null,
  sku: 'TOR-M6-20',
  name: 'Tornillo M6 x 20',
  unit: 'und',
  attributes: {},
  min_stock: 5,
  target_stock: null,
  supplier: null,
  barcode: '7701234567890',
  created_at: '2026-12-01T00:00:00Z',
}

// The same product as a row of GET /products, with its stock.
export const screwItem = {
  ...screw,
  stock: 12,
  stock_state: 'ok' as const,
  stock_by_site: [{ site_id: SITE_A, site_name: 'Bodega central', quantity: 12 }],
}

export const screwDetail = {
  ...screw,
  stock_levels: [
    {
      site_id: SITE_A,
      site_name: 'Bodega central',
      quantity: 12,
      location: 'C0706',
      updated_at: '2026-12-30T00:00:00Z',
      site_min_stock: null,
      min_stock: 5,
    },
  ],
}

// A category with a template, for the category and product forms.
export const fasteners = {
  id: '44444444-4444-4444-8444-444444444444',
  name: 'Tornillería',
  attribute_schema: [
    { key: 'diameter_mm', label: 'Diámetro', type: 'number' as const, unit: 'mm', required: true },
    { key: 'head', label: 'Cabeza', type: 'option' as const, options: ['hex', 'allen'], required: false },
  ],
  product_count: 2,
  created_at: '2026-12-01T00:00:00Z',
}
