import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { KioskPage } from '@/features/kiosk/pages/KioskPage'
import { mockApi, profile, renderWithProviders, screw, screwDetail, sites, SITE_A } from '@tests/utils'

// jsdom has no WebSocket server: the live sign just stays "connecting".
const movement = (over: object) => ({
  id: 'm1',
  product_id: screw.id,
  product_sku: screw.sku,
  product_name: screw.name,
  product_unit: 'und',
  site_id: SITE_A,
  site_name: 'Bodega central',
  user_id: 'u1',
  user_name: 'Marta',
  type: 'out',
  quantity: -4,
  note: null,
  transfer_id: null,
  counterpart_site_name: null,
  created_at: new Date().toISOString(),
  ...over,
})

function apiFor(role: 'admin' | 'operator', today: () => object[] = () => []) {
  return mockApi({
    'GET /movements': () => ({ body: { movements: today(), page: 1, limit: 50, has_more: false } }),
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
    await userEvent.click(await screen.findByRole('button', { name: 'Opciones del kiosco' }))
    await userEvent.click(screen.getByRole('menuitem', { name: 'Salir del kiosco' }))
    expect(await screen.findByText('home page')).toBeInTheDocument()
  })

  it("lists today's movements at the kiosk site", async () => {
    const { calls } = apiFor('operator', () => [movement({})])
    renderKiosk()

    const list = await screen.findByRole('region', { name: 'Movimientos de hoy' })
    const row = await within(list).findByRole('listitem')
    expect(row).toHaveTextContent('Tornillo M6 x 20')
    expect(row).toHaveTextContent('-4 und')
    expect(row).toHaveTextContent('Salida')
    expect(row).toHaveTextContent('Marta')
    expect(row.querySelector('time')).toHaveTextContent(/\d{1,2}:\d{2}/)

    // Only this site, from midnight to midnight on this device.
    const { searchParams } = calls.find((c) => c.path === '/movements')!.url
    expect(searchParams.get('site_id')).toBe(SITE_A)
    const from = new Date(searchParams.get('from')!)
    const to = new Date(searchParams.get('to')!)
    expect([from.getHours(), from.getMinutes(), from.toDateString()]).toEqual([0, 0, new Date().toDateString()])
    expect(to.getTime()).toBeGreaterThan(Date.now())
    expect(to.getHours()).toBe(0)
  })

  it('says so when nothing has moved today', async () => {
    apiFor('operator')
    renderKiosk()
    expect(await screen.findByText('Todavía no hay movimientos hoy.')).toBeInTheDocument()
  })

  it('adds a movement made elsewhere when the live connection says so', async () => {
    const sockets: { onmessage?: (m: { data: string }) => void }[] = []
    vi.stubGlobal(
      'WebSocket',
      class {
        onmessage?: (m: { data: string }) => void
        constructor() {
          sockets.push(this)
        }
        close() {}
      },
    )
    let rows: object[] = []
    apiFor('operator', () => rows)
    renderKiosk()
    await screen.findByText('Todavía no hay movimientos hoy.')

    rows = [movement({ user_name: 'Pedro' })]
    sockets[0].onmessage!({ data: JSON.stringify({ type: 'stock.changed', data: { product_id: screw.id } }) })

    expect(await screen.findByText(/Pedro/)).toBeInTheDocument()
  })

  it('keeps only the site selector in sight: the rest is in the three-dot menu', async () => {
    apiFor('operator')
    renderKiosk()
    await screen.findByRole('heading', { level: 1, name: 'Kiosco · Bodega central' })

    expect(screen.queryByRole('button', { name: /modo oscuro/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Salir del kiosco' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Opciones del kiosco' })).toHaveAttribute('aria-expanded', 'false')
  })

  describe('the menu, with the keyboard', () => {
    afterEach(() => {
      delete document.documentElement.dataset.theme
      localStorage.removeItem('trazo.theme')
    })

    async function openMenu(key: string) {
      apiFor('operator')
      renderKiosk()
      await screen.findByRole('heading', { level: 1, name: 'Kiosco · Bodega central' })
      const button = screen.getByRole('button', { name: 'Opciones del kiosco' })
      button.focus()
      await userEvent.keyboard(key)
      return button
    }

    const item = (name: string) => screen.getByRole('menuitem', { name })

    it('moves with the arrows, Home and End, and closes with Escape', async () => {
      const button = await openMenu('{Enter}')
      expect(item('Cambiar a modo oscuro')).toHaveFocus()
      await userEvent.keyboard('{ArrowDown}')
      expect(item('Salir del kiosco')).toHaveFocus() // jsdom has no full screen
      await userEvent.keyboard('{ArrowDown}')
      expect(item('Cambiar a modo oscuro')).toHaveFocus()
      await userEvent.keyboard('{End}')
      expect(item('Salir del kiosco')).toHaveFocus()
      await userEvent.keyboard('{Home}')
      expect(item('Cambiar a modo oscuro')).toHaveFocus()

      await userEvent.keyboard('{Escape}')
      expect(screen.queryByRole('menu')).not.toBeInTheDocument()
      expect(button).toHaveFocus()
    })

    it('opens on the last item with the up arrow and closes with Tab', async () => {
      await openMenu('{ArrowUp}')
      expect(item('Salir del kiosco')).toHaveFocus()
      await userEvent.tab()
      expect(screen.queryByRole('menu')).not.toBeInTheDocument()
    })

    it('changes the theme and gives the focus back to the scan field', async () => {
      await openMenu('{Enter}')
      await userEvent.keyboard('{Enter}')

      expect(document.documentElement.dataset.theme).toBe('dark')
      await waitFor(() => expect(screen.getByLabelText('Escanea un código de barras')).toHaveFocus())
    })
  })
})
