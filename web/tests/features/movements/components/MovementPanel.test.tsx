import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { useMovementPanel } from '@/features/movements/components/MovementPanel'
import { stockAfter, step } from '@/features/movements/components/MovementForm'
import { mockApi, profile, renderWithProviders, screw, screwDetail, SITE_B, sites } from '@tests/utils'

// A screen with one button that opens the panel, like the real ones.
function Opener({ productId }: { productId?: string }) {
  const panel = useMovementPanel()
  return (
    <button type="button" onClick={() => panel.open({ productId, type: 'in' })}>
      Abrir
    </button>
  )
}

function apiFor(role: 'admin' | 'operator') {
  return mockApi({
    'GET /me': () => ({ body: profile(role) }),
    'GET /sites': () => ({ body: { sites } }),
    [`GET /products/${screw.id}`]: () => ({ body: screwDetail }),
    'POST /movements': ({ body }) => ({
      status: 201,
      body: { movement: { ...body, id: 'm1' }, stock: 15, replayed: false },
    }),
  })
}

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/

describe('MovementPanel', () => {
  it('records a movement from the side panel, then closes and confirms it', async () => {
    const { calls } = apiFor('operator')
    renderWithProviders(<Opener productId={screw.id} />)

    await userEvent.click(screen.getByRole('button', { name: 'Abrir' }))
    const dialog = screen.getByRole('dialog', { name: 'Registrar movimiento' })
    // The type comes from the button that opened it.
    expect(within(dialog).getByRole('radio', { name: 'Entrada' })).toBeChecked()
    expect(await within(dialog).findByText('Tornillo M6 x 20')).toBeInTheDocument()
    // With the product chosen, the quantity is the first thing to type.
    expect(within(dialog).getByLabelText('Cantidad')).toHaveFocus()

    await userEvent.keyboard('3')
    // What will be left: 12 + 3.
    expect(within(dialog).getByText('15 und')).toBeInTheDocument()
    await userEvent.keyboard('{Enter}')

    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(screen.getByRole('status')).toHaveTextContent('Entrada registrada')
    const post = calls.find((c) => c.method === 'POST')!
    expect(post.body).toMatchObject({ product_id: screw.id, type: 'in', quantity: 3 })
    expect(post.body.idempotency_key).toMatch(UUID)
    // Focus goes back to the button that opened it.
    expect(screen.getByRole('button', { name: 'Abrir' })).toHaveFocus()
  })

  it('records at the site chosen in the site selector', async () => {
    localStorage.setItem('trazo.site', SITE_B)
    const { calls } = apiFor('admin')
    renderWithProviders(<Opener productId={screw.id} />)

    await userEvent.click(screen.getByRole('button', { name: 'Abrir' }))
    const dialog = screen.getByRole('dialog')
    await waitFor(() => expect(within(dialog).getByLabelText('Sede')).toHaveTextContent('Planta norte'))
    await userEvent.click(within(dialog).getByRole('button', { name: 'Sumar uno' }))
    await userEvent.click(within(dialog).getByRole('button', { name: 'Registrar Entrada' }))

    await waitFor(() => expect(calls.some((c) => c.method === 'POST')).toBe(true))
    expect(calls.find((c) => c.method === 'POST')!.body).toMatchObject({ site_id: SITE_B, quantity: 1 })
  })

  it('keeps the panel open when Escape closes a list inside it', async () => {
    apiFor('admin')
    renderWithProviders(<Opener />)
    await userEvent.click(screen.getByRole('button', { name: 'Abrir' }))
    const dialog = screen.getByRole('dialog')

    await userEvent.click(await within(dialog).findByRole('combobox', { name: 'Sede' }))
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument()
    expect(dialog).toBeInTheDocument()

    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('closes with Escape or the close button without saving', async () => {
    const { calls } = apiFor('operator')
    renderWithProviders(<Opener />)

    await userEvent.click(screen.getByRole('button', { name: 'Abrir' }))
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Abrir' }))
    await userEvent.click(screen.getByRole('button', { name: 'Cerrar' }))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(calls.some((c) => c.method === 'POST')).toBe(false)
  })
})

describe('stockAfter and step', () => {
  it('works out what will be left at the origin', () => {
    expect(stockAfter('in', 12, '3')).toBe(15)
    expect(stockAfter('out', 12, '2,5')).toBe(9.5)
    expect(stockAfter('transfer', 12, '12')).toBe(0)
    expect(stockAfter('adjustment', 12, '-2')).toBe(10)
    expect(stockAfter('out', 12, '')).toBeNull()
    expect(stockAfter('out', 12, 'abc')).toBeNull()
  })

  it('never goes below 1, except for an adjustment', () => {
    expect(step('', 1, 'in')).toBe('1')
    expect(step('1', -1, 'out')).toBe('1')
    expect(step('4', -1, 'out')).toBe('3')
    expect(step('0', -1, 'adjustment')).toBe('-1')
  })
})
