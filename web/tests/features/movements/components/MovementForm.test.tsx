import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { MovementForm } from '@/features/movements/components/MovementForm'
import { chooseOption, mockApi, profile, renderWithProviders, screw, screwDetail, SITE_A, SITE_B, sites } from '@tests/utils'

// The movements form is tested the way a person at the kiosk uses it: only
// with the keyboard (the scanner types the code and presses Enter).

// apiFor builds a fake API for the given role. postMovement decides what
// POST /movements answers.
function apiFor(role: 'admin' | 'operator', postMovement?: Parameters<typeof mockApi>[0][string]) {
  return mockApi({
    'GET /me': () => ({ body: profile(role) }),
    'GET /sites': () => ({ body: { sites } }),
    [`GET /products/code/${screw.barcode}`]: () => ({ body: screw }),
    [`GET /products/${screw.id}`]: () => ({ body: screwDetail }),
    'POST /movements':
      postMovement ??
      (({ body }) => ({
        status: 201,
        body: { movement: { ...body, id: 'm1', quantity: -body.quantity }, stock: 10, replayed: false },
      })),
    'POST /transfers': () => ({
      status: 201,
      body: { transfer_id: 't1', out: {}, in: {}, from_stock: 8, to_stock: 4, replayed: false },
    }),
  })
}

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/

async function scan(code: string) {
  // The scanner types the code and Enter, like a keyboard.
  await userEvent.type(await screen.findByLabelText('Producto'), `${code}{Enter}`)
}

describe('MovementForm', () => {
  it('records a stock out with only the scanner and the keyboard', async () => {
    const { calls } = apiFor('operator')
    renderWithProviders(<MovementForm />)

    await scan(screw.barcode)
    // The product shows up with its stock at the operator's site...
    expect(await screen.findByText('Tornillo M6 x 20')).toBeInTheDocument()
    expect(screen.getByText(/Hay 12 und en esta sede/)).toBeInTheDocument()
    // ...and the focus jumps to the quantity.
    expect(screen.getByLabelText('Cantidad')).toHaveFocus()

    await userEvent.keyboard('2{Enter}')

    const post = await waitFor(() => {
      const call = calls.find((c) => c.method === 'POST')
      expect(call).toBeDefined()
      return call!
    })
    expect(post.path).toBe('/movements')
    expect(post.body).toMatchObject({
      product_id: screw.id,
      site_id: SITE_A, // the operator's site, without choosing it
      type: 'out',
      quantity: 2, // positive: the API puts the sign
      note: null,
    })
    expect(post.body.idempotency_key).toMatch(UUID)

    expect(await screen.findByRole('status')).toHaveTextContent('Salida registrada: -2 und. Ahora hay 10 en Bodega central.')
    // Ready for the next scan: empty code field with the focus on it.
    expect(screen.getByLabelText('Producto')).toHaveValue('')
    expect(screen.getByLabelText('Producto')).toHaveFocus()
  })

  it('sends a retry with the same idempotency key, and the next movement with a new one', async () => {
    let attempt = 0
    const { calls } = apiFor('operator', ({ body }) => {
      attempt++
      if (attempt === 1) throw new Error('network down') // fetch fails: "no connection"
      return { status: 201, body: { movement: { ...body, quantity: -body.quantity }, stock: 10, replayed: false } }
    })
    renderWithProviders(<MovementForm />)

    await scan(screw.barcode)
    await screen.findByText('Tornillo M6 x 20')
    await userEvent.keyboard('2{Enter}')
    expect(await screen.findByText('No hay conexión con el servidor')).toBeInTheDocument()

    // Same movement again (Enter in the quantity field): same key.
    await userEvent.type(screen.getByLabelText('Cantidad'), '{Enter}')
    await screen.findByText(/Salida registrada/)

    // A new movement after the success: a different key.
    await scan(screw.barcode)
    await screen.findByText('Tornillo M6 x 20')
    await userEvent.keyboard('2{Enter}')
    await waitFor(() => expect(calls.filter((c) => c.method === 'POST')).toHaveLength(3))

    const keys = calls.filter((c) => c.method === 'POST').map((c) => c.body.idempotency_key)
    expect(keys[1]).toBe(keys[0])
    expect(keys[2]).not.toBe(keys[1])
  })

  it('shows how much there is when the stock does not reach', async () => {
    apiFor('operator', () => ({
      status: 409,
      body: { code: 'insufficient_stock', message: 'not enough', details: { available: '3' } },
    }))
    renderWithProviders(<MovementForm />)

    await scan(screw.barcode)
    await screen.findByText('Tornillo M6 x 20')
    await userEvent.keyboard('5{Enter}')

    expect(await screen.findByText('No alcanza: solo hay 3 und en esta sede.')).toBeInTheDocument()
    expect(screen.getByLabelText('Cantidad')).toHaveValue('5') // kept, to fix it
  })

  it('says so when no product has the scanned code', async () => {
    apiFor('operator')
    renderWithProviders(<MovementForm />)

    await scan('NO-EXISTE')
    expect(await screen.findByText('Ningún producto tiene el código «NO-EXISTE».')).toBeInTheDocument()
  })

  it('accepts a comma as the decimal point', async () => {
    const { calls } = apiFor('operator')
    renderWithProviders(<MovementForm />)

    await scan(screw.barcode)
    await screen.findByText('Tornillo M6 x 20')
    await userEvent.keyboard('2,5{Enter}')

    await waitFor(() => expect(calls.find((c) => c.method === 'POST')?.body.quantity).toBe(2.5))
  })

  it('only offers adjustments to an admin, and asks for the reason', async () => {
    apiFor('operator')
    const { unmount } = renderWithProviders(<MovementForm />)
    // Wait until the session has arrived (the site field shows the operator's site).
    await waitFor(() => expect(screen.getByLabelText('Sede')).toHaveValue('Bodega central'))
    expect(screen.queryByRole('radio', { name: 'Ajuste' })).not.toBeInTheDocument()
    unmount()

    const { calls } = apiFor('admin')
    renderWithProviders(<MovementForm />)
    await userEvent.click(await screen.findByRole('radio', { name: 'Ajuste' }))
    await scan(screw.barcode)
    await screen.findByText('Tornillo M6 x 20')
    await chooseOption(screen.getByLabelText('Sede'), 'Bodega central')
    await userEvent.type(screen.getByLabelText('Diferencia'), '-3{Enter}')

    expect(await screen.findByText('Escribe por qué se ajusta')).toBeInTheDocument()
    expect(calls.some((c) => c.method === 'POST')).toBe(false) // nothing was sent
  })

  it('records a transfer to another site', async () => {
    const { calls } = apiFor('operator')
    renderWithProviders(<MovementForm />)

    await userEvent.click(await screen.findByRole('radio', { name: 'Transferencia' }))
    await scan(screw.barcode)
    await screen.findByText('Tornillo M6 x 20')

    // The destination list does not offer the origin.
    const to = screen.getByLabelText('Hacia')
    await userEvent.click(to)
    expect(await screen.findByRole('option', { name: 'Planta norte' })).toBeInTheDocument()
    expect(screen.queryByRole('option', { name: 'Bodega central' })).not.toBeInTheDocument()

    await userEvent.click(screen.getByRole('option', { name: 'Planta norte' }))
    await userEvent.type(screen.getByLabelText('Cantidad'), '4{Enter}')

    const post = await waitFor(() => {
      const call = calls.find((c) => c.method === 'POST')
      expect(call?.path).toBe('/transfers')
      return call!
    })
    expect(post.body).toMatchObject({ product_id: screw.id, from_site_id: SITE_A, to_site_id: SITE_B, quantity: 4 })
    expect(await screen.findByRole('status')).toHaveTextContent('Bodega central: 8 · Planta norte: 4')
  })
})
