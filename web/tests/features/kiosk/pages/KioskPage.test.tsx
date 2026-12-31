import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { KioskPage } from '@/features/kiosk/pages/KioskPage'
import { mockApi, profile, renderWithProviders, screw, screwDetail, sites } from '@tests/utils'

// jsdom has no WebSocket server: the live sign just stays "connecting".
function apiFor(role: 'admin' | 'operator') {
  return mockApi({
    'GET /me': () => ({ body: profile(role) }),
    'GET /sites': () => ({ body: { sites } }),
    'GET /categories': () => ({ body: { categories: [] } }),
    [`GET /products/code/${screw.barcode}`]: () => ({ body: screw }),
    [`GET /products/${screw.id}`]: () => ({ body: screwDetail }),
  })
}

function renderKiosk() {
  return renderWithProviders(<KioskPage />, { route: '/kiosk', path: '/kiosk' })
}

describe('KioskPage', () => {
  it('shows the scanned product with its stock at the kiosk site, in big numbers', async () => {
    apiFor('operator')
    renderKiosk()

    expect(await screen.findByRole('heading', { level: 1, name: 'Kiosco · Bodega central' })).toBeInTheDocument()
    const field = screen.getByLabelText('Escanea un código de barras')
    expect(field).toHaveFocus()

    // The USB scanner types the code and presses Enter.
    await userEvent.type(field, `${screw.barcode}{Enter}`)
    const product = await screen.findByRole('region', { name: 'Tornillo M6 x 20' })
    expect(within(product).getByText('12')).toBeInTheDocument()
    expect(within(product).getByText('und disponibles')).toBeInTheDocument()
    // The field is empty again for the next scan.
    expect(field).toHaveValue('')
  })

  it('opens the movement panel with Entry or Exit already chosen', async () => {
    apiFor('operator')
    renderKiosk()
    await userEvent.type(await screen.findByLabelText('Escanea un código de barras'), `${screw.barcode}{Enter}`)

    await userEvent.click(await screen.findByRole('button', { name: 'Salida' }))
    const dialog = screen.getByRole('dialog', { name: 'Registrar movimiento' })
    expect(within(dialog).getByRole('radio', { name: 'Salida' })).toBeChecked()

    // Closing it gives the focus back to the scan field.
    await userEvent.keyboard('{Escape}')
    expect(screen.getByLabelText('Escanea un código de barras')).toHaveFocus()
  })

  it('says so when a code is unknown', async () => {
    apiFor('operator')
    renderKiosk()
    await userEvent.type(await screen.findByLabelText('Escanea un código de barras'), 'NADA-123{Enter}')
    expect(await screen.findByText(/No encontramos «NADA-123»/)).toBeInTheDocument()
  })

  it('asks an admin on "all sites" to pick the kiosk site first', async () => {
    apiFor('admin')
    renderKiosk()
    expect(await screen.findByRole('heading', { name: 'Elige la sede de este kiosco' })).toBeInTheDocument()
    expect(screen.queryByLabelText('Escanea un código de barras')).not.toBeInTheDocument()
  })

  it('goes back to the app with "Exit kiosk"', async () => {
    apiFor('operator')
    renderKiosk()
    await userEvent.click(await screen.findByRole('button', { name: 'Salir del kiosco' }))
    expect(await screen.findByText('home page')).toBeInTheDocument()
  })
})
