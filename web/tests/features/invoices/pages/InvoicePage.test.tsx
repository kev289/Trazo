import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { InvoicePage } from '@/features/invoices/pages/InvoicePage'
import type { Invoice, InvoiceLine } from '@/features/invoices/api'
import { mockApi, profile, renderWithProviders, screw, sites, SITE_A } from '@tests/utils'

const screws: InvoiceLine = {
  id: 'l1',
  line_number: 1,
  description: 'Tornillo hexagonal M6',
  seller_code: 'TH-M6-20',
  standard_code: '7700000000017',
  quantity: 10,
  unit_code: '94',
  unit_price: 1500,
  line_total: 15000,
  tax_amount: 2850,
  tax_percent: 19,
  product_id: screw.id,
  product_sku: screw.sku,
  product_name: screw.name,
  product_unit: 'und',
  entry_quantity: 10,
  unit_cost: 1500,
  unit_tax: 285,
  movement_id: null,
}

const freight: InvoiceLine = {
  ...screws,
  id: 'l2',
  line_number: 2,
  description: 'Flete',
  seller_code: 'FLETE',
  standard_code: null,
  quantity: 1,
  unit_price: 8000,
  line_total: 8000,
  tax_amount: 0,
  tax_percent: 0,
  product_id: null,
  product_sku: null,
  product_name: null,
  product_unit: null,
  entry_quantity: 1,
  unit_cost: null,
  unit_tax: null,
}

const draft: Invoice = {
  id: 'i1',
  site_id: SITE_A,
  site_name: 'Bodega central',
  number: 'FE-1001',
  cufe: 'cufe-test',
  issue_date: '2026-12-15T00:00:00Z',
  currency: 'COP',
  supplier_nit: '900123456',
  supplier_name: 'Ferretería Demo',
  buyer_nit: null,
  subtotal: 23000,
  tax_total: 2850,
  total: 25850,
  file_name: 'ad.zip',
  status: 'draft',
  created_at: '2027-01-02T15:00:00Z',
  created_by_name: 'Ana',
  received_at: null,
  received_by_name: null,
  lines: [screws, freight],
}

function render(extra: Parameters<typeof mockApi>[0] = {}, invoice: Invoice = draft) {
  const api = mockApi({
    'GET /me': () => ({ body: profile('admin') }),
    'GET /sites': () => ({ body: { sites } }),
    'GET /invoices/i1': () => ({ body: invoice }),
    'GET /products': () => ({ body: { products: [screw], total: 1, page: 1 } }),
    ...extra,
  })
  renderWithProviders(<InvoicePage />, { route: '/invoices/i1', path: '/invoices/:id' })
  return api
}

describe('InvoicePage', () => {
  it('shows the totals, the lines and the original file', async () => {
    render()
    expect(await screen.findByRole('heading', { name: 'Ferretería Demo' })).toBeInTheDocument()
    expect(screen.getByText(/NIT 900123456/)).toBeInTheDocument()
    const totals = screen.getByRole('region', { name: 'Totales de la factura' })
    expect(within(totals).getByText(/25\.850/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Descargar original' })).toHaveAttribute('href', '/api/invoices/i1/file')
    expect(screen.getByRole('link', { name: screw.name })).toBeInTheDocument()
    expect(screen.getByText(/1\.500 c\/u sin IVA/)).toBeInTheDocument()
    expect(screen.getByText('Sin producto')).toBeInTheDocument()
  })

  it('changes how many units of a line enter', async () => {
    const { calls } = render({ 'PUT /invoices/i1/lines/l1': () => ({ body: { ...draft, lines: [{ ...screws, entry_quantity: 100, unit_cost: 150 }, freight] } }) })
    const input = await screen.findByLabelText(`Unidades de ${screw.name} que entran`)
    await userEvent.clear(input)
    await userEvent.type(input, '100{Enter}')
    expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ product_id: screw.id, entry_quantity: 100 })
    expect(await screen.findByText(/150 c\/u sin IVA/)).toBeInTheDocument()
  })

  it('chooses the product of a line without one', async () => {
    const { calls } = render({ 'PUT /invoices/i1/lines/l2': () => ({ body: draft }) })
    await userEvent.click(await screen.findByRole('button', { name: 'Elegir el producto de Flete' }))
    await userEvent.clear(screen.getByLabelText('Buscar el producto de Flete'))
    await userEvent.type(screen.getByLabelText('Buscar el producto de Flete'), 'tornillo')
    await userEvent.click(await screen.findByRole('button', { name: new RegExp(screw.name) }))
    expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ product_id: screw.id, entry_quantity: 1 })
  })

  it('receives the invoice after saying how many entries it records', async () => {
    const received: Invoice = { ...draft, status: 'received', received_at: '2027-01-02T16:00:00Z', received_by_name: 'Ana', lines: [{ ...screws, movement_id: 'm1' }, freight] }
    const { calls } = render({ 'POST /invoices/i1/receive': () => ({ body: received }) })
    await userEvent.click(await screen.findByRole('button', { name: 'Recibir factura' }))
    expect(screen.getByText('Se registrará 1 entrada en Bodega central. ¿Recibir la factura?')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Sí, recibir' }))
    expect(calls.some((c) => c.path === '/invoices/i1/receive')).toBe(true)
    expect(await screen.findByText(/las entradas quedaron registradas/)).toBeInTheDocument()
    // A received invoice no longer changes.
    expect(screen.queryByLabelText(`Unidades de ${screw.name} que entran`)).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Borrar factura' })).not.toBeInTheDocument()
  })

  it('cannot be received without a line to enter', async () => {
    render({}, { ...draft, lines: [freight] })
    expect(await screen.findByRole('button', { name: 'Recibir factura' })).toBeDisabled()
    expect(screen.getByText(/al menos una línea necesita producto y cantidad/)).toBeInTheDocument()
  })
})
