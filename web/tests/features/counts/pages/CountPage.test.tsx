import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { CountPage } from '@/features/counts/pages/CountPage'
import type { Count, CountLine } from '@/features/counts/api'
import { mockApi, profile, renderWithProviders, screw, sites, SITE_A } from '@tests/utils'

const screws: CountLine = {
  id: 'l1',
  product_id: screw.id,
  sku: screw.sku,
  product_name: screw.name,
  unit: 'und',
  location: 'C0706',
  expected_quantity: 10,
  counted_quantity: null,
  system_quantity: null,
  difference: null,
  current_quantity: 10,
  counted_at: null,
  counted_by_name: null,
  movement_id: null,
}

const nuts: CountLine = { ...screws, id: 'l2', product_id: 'p2', sku: 'TUE-M6', product_name: 'Tuerca M6', location: 'C0801', expected_quantity: 5, current_quantity: 5 }

const open: Count = {
  id: 'c1',
  site_id: SITE_A,
  site_name: 'Bodega central',
  kind: 'full',
  status: 'open',
  category_id: null,
  category_name: null,
  location_prefix: null,
  note: null,
  created_at: '2027-01-02T15:00:00Z',
  created_by_name: 'Ana',
  closed_at: null,
  closed_by_name: null,
  lines: [screws, nuts],
  totals: { lines: 2, counted: 0, with_differences: 0 },
}

const counted = (line: CountLine, n: number): CountLine => ({
  ...line,
  counted_quantity: n,
  system_quantity: line.current_quantity,
  difference: n - line.current_quantity,
  counted_at: '2027-01-02T15:10:00Z',
  counted_by_name: 'Oscar',
})

function render(role: 'admin' | 'operator', extra: Parameters<typeof mockApi>[0] = {}, count: Count = open) {
  const api = mockApi({
    'GET /me': () => ({ body: profile(role) }),
    'GET /sites': () => ({ body: { sites } }),
    'GET /counts/c1': () => ({ body: count }),
    ...extra,
  })
  renderWithProviders(<CountPage />, { route: '/counts/c1', path: '/counts/:id' })
  return api
}

describe('CountPage', () => {
  it('saves a counted quantity and shows the difference', async () => {
    const after: Count = { ...open, lines: [counted(screws, 8), nuts], totals: { lines: 2, counted: 1, with_differences: 1 } }
    const { calls } = render('operator', { 'PUT /counts/c1/lines/l1': () => ({ body: after }) })

    const input = await screen.findByLabelText(`Cantidad contada de ${screw.name}`)
    await userEvent.type(input, '8{Enter}')
    expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ counted: 8 })

    const row = (await screen.findByText('-2')).closest('tr')!
    expect(within(row).getByRole('link', { name: screw.name })).toBeInTheDocument()
    expect(screen.getByText('1 / 2')).toBeInTheDocument()
    // An operator counts but does not confirm.
    expect(screen.queryByRole('button', { name: 'Confirmar conteo' })).not.toBeInTheDocument()
  })

  it('counts by code: the scanner types the code, Enter, then the quantity', async () => {
    const { calls } = render('operator', {
      'POST /counts/c1/lines': () => ({ body: { ...open, lines: [screws, counted(nuts, 5)], totals: { lines: 2, counted: 1, with_differences: 0 } } }),
    })
    await userEvent.type(await screen.findByLabelText('Código'), 'TUE-M6{Enter}')
    expect(screen.getByLabelText('Cantidad contada')).toHaveFocus()
    await userEvent.type(screen.getByLabelText('Cantidad contada'), '5{Enter}')
    expect(calls.find((c) => c.method === 'POST')?.body).toEqual({ code: 'TUE-M6', counted: 5 })
    expect(await screen.findByText('Guardado: TUE-M6 = 5')).toBeInTheDocument()
    expect(screen.getByLabelText('Código')).toHaveFocus()
  })

  it('says when a scanned code is unknown', async () => {
    render('operator', { 'POST /counts/c1/lines': () => ({ status: 404, body: { code: 'product_not_found' } }) })
    await userEvent.type(await screen.findByLabelText('Código'), 'NOPE{Enter}')
    await userEvent.type(screen.getByLabelText('Cantidad contada'), '1{Enter}')
    expect(await screen.findByText('No hay un producto con el código NOPE')).toBeInTheDocument()
  })

  it('filters the lines still to count', async () => {
    render('admin', {}, { ...open, lines: [counted(screws, 10), nuts], totals: { lines: 2, counted: 1, with_differences: 0 } })
    expect(await screen.findByText('Tuerca M6')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('radio', { name: 'Por contar' }))
    expect(screen.queryByRole('link', { name: screw.name })).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('radio', { name: 'Con diferencia' }))
    expect(screen.getByText('Ninguna diferencia por ahora.')).toBeInTheDocument()
  })

  it('confirms with the uncounted lines as zero for a full count', async () => {
    const { calls } = render(
      'admin',
      { 'POST /counts/c1/confirm': () => ({ body: { ...open, status: 'confirmed', closed_at: '2027-01-02T16:00:00Z', closed_by_name: 'Ana' } }) },
      { ...open, lines: [counted(screws, 8), nuts], totals: { lines: 2, counted: 1, with_differences: 1 } },
    )
    await userEvent.click(await screen.findByRole('button', { name: 'Confirmar conteo' }))
    expect(screen.getByText('Se registrará 1 ajuste con la diferencia. ¿Confirmar?')).toBeInTheDocument()
    expect(screen.getByRole('checkbox', { name: 'El producto que no se contó queda en 0' })).toBeChecked()
    await userEvent.click(screen.getByRole('button', { name: 'Sí, confirmar' }))
    expect(calls.find((c) => c.path === '/counts/c1/confirm')?.body).toEqual({ uncounted_as_zero: true })
    expect(await screen.findByText(/las diferencias quedaron registradas/)).toBeInTheDocument()
    expect(screen.getByText('Confirmado')).toBeInTheDocument()
  })
})
