import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { InvoicesPage } from '@/features/invoices/pages/InvoicesPage'
import type { InvoiceSummary } from '@/features/invoices/api'
import { chooseOption, mockApi, profile, renderWithProviders, sites, SITE_A } from '@tests/utils'

const summary: InvoiceSummary = {
  id: 'i1',
  site_id: SITE_A,
  site_name: 'Bodega central',
  number: 'FE-1001',
  supplier_nit: '900123456',
  supplier_name: 'Ferretería Demo',
  issue_date: '2026-12-15T00:00:00Z',
  total: 23800,
  currency: 'COP',
  status: 'draft',
  created_at: '2027-01-02T15:00:00Z',
  line_count: 3,
  matched_count: 2,
}

function render(extra: Parameters<typeof mockApi>[0] = {}) {
  const api = mockApi({
    'GET /me': () => ({ body: profile('admin') }),
    'GET /sites': () => ({ body: { sites } }),
    'GET /invoices': () => ({ body: { invoices: [summary] } }),
    ...extra,
  })
  renderWithProviders(<InvoicesPage />, { route: '/invoices', path: '/invoices' })
  return api
}

const file = () => new File(['<Invoice/>'], 'ad0900123456.zip', { type: 'application/zip' })

describe('InvoicesPage', () => {
  it('lists the uploaded invoices', async () => {
    render()
    expect(await screen.findByRole('link', { name: 'Ferretería Demo' })).toBeInTheDocument()
    expect(screen.getByText(/FE-1001 · 15.*2026/)).toBeInTheDocument()
    expect(screen.getByText('2 / 3')).toBeInTheDocument()
    expect(screen.getByText('Por recibir')).toBeInTheDocument()
  })

  it('uploads the file with its site and opens the invoice', async () => {
    const { calls } = render({ 'POST /invoices': () => ({ status: 201, body: { id: 'i2' } }) })
    await userEvent.upload(screen.getByLabelText('Archivo de la factura'), file())
    await chooseOption(screen.getByLabelText('Sede donde entra la mercancía'), 'Bodega central')
    await userEvent.click(screen.getByRole('button', { name: 'Subir factura' }))
    const form = calls.find((c) => c.method === 'POST')?.body as FormData
    expect((form.get('file') as File).name).toBe('ad0900123456.zip')
    expect(form.get('site_id')).toBe(SITE_A)
  })

  it('says what is wrong with a file that is not an invoice', async () => {
    render({ 'POST /invoices': () => ({ status: 400, body: { code: 'not_an_invoice' } }) })
    await userEvent.upload(screen.getByLabelText('Archivo de la factura'), file())
    await chooseOption(screen.getByLabelText('Sede donde entra la mercancía'), 'Bodega central')
    await userEvent.click(screen.getByRole('button', { name: 'Subir factura' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('El archivo no trae una factura electrónica')
  })
})
