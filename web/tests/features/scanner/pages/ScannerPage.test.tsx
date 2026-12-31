import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ScannerPage } from '@/features/scanner/pages/ScannerPage'
import { mockApi, screw, screwDetail } from '@tests/utils'

// The camera's reader is replaced: jsdom has no camera and no WebAssembly
// reader. The fake one "reads" whatever the test puts in nextRead.
let nextRead = ''
vi.mock('@/features/scanner/detector', () => ({
  createDetector: async () => ({
    detect: async () => (nextRead ? [{ rawValue: nextRead }] : []),
  }),
}))

// Shows where the app went after a scan.
function Location() {
  const location = useLocation()
  return <p data-testid="location">{location.pathname + location.search}</p>
}

function renderScanner() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={['/scan']}>
        <Routes>
          <Route path="/scan" element={<ScannerPage />} />
          <Route path="*" element={<Location />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

beforeEach(() => {
  localStorage.clear()
  nextRead = ''
})

afterEach(() => {
  // mediaDevices is put back by vi.unstubAllGlobals only for globals; this
  // one lives on navigator.
  Object.defineProperty(navigator, 'mediaDevices', { value: undefined, configurable: true })
})

describe('ScannerPage with a USB scanner (keyboard)', () => {
  it('opens the movements form of the scanned SKU', async () => {
    const api = mockApi({ 'GET /products/code/TOR-M6-20': () => ({ body: screw }) })
    const user = userEvent.setup()
    renderScanner()

    const field = screen.getByLabelText('Código')
    expect(field).toHaveFocus() // the scanner types without clicking first
    await user.type(field, 'TOR-M6-20{Enter}')

    expect(await screen.findByTestId('location')).toHaveTextContent(`/movements?product=${screw.id}`)
    expect(api.calls[0].path).toBe('/products/code/TOR-M6-20')
  })

  it('goes to the product page when that is the choice, and remembers it', async () => {
    mockApi({ 'GET /products/code/7701234567890': () => ({ body: screw }) })
    const user = userEvent.setup()
    renderScanner()

    await user.click(screen.getByLabelText('Ver producto'))
    await user.type(screen.getByLabelText('Código'), '7701234567890{Enter}')

    expect(await screen.findByTestId('location')).toHaveTextContent(`/products/${screw.id}`)
    expect(localStorage.getItem('trazo.scan.target')).toBe('product')
  })

  it('reads the QR link typed by a 2D scanner and checks the product exists', async () => {
    const api = mockApi({ [`GET /products/${screw.id}`]: () => ({ body: screwDetail }) })
    const user = userEvent.setup()
    renderScanner()

    await user.type(screen.getByLabelText('Código'), `https://app.trazo.test/q/${screw.id}{Enter}`)

    expect(await screen.findByTestId('location')).toHaveTextContent(`/movements?product=${screw.id}`)
    expect(api.calls.map((c) => c.path)).toEqual([`/products/${screw.id}`])
  })

  it('says so when the code does not exist, and stays ready for the next one', async () => {
    mockApi({})
    const user = userEvent.setup()
    renderScanner()

    const field = screen.getByLabelText('Código')
    await user.type(field, 'NOPE{Enter}')

    expect(await screen.findByText('No hay ningún producto con el código NOPE')).toBeInTheDocument()
    expect(field).toHaveValue('')
    expect(field).toHaveFocus()
  })

  it('does not look up the QR of something else', async () => {
    const api = mockApi({})
    const user = userEvent.setup()
    renderScanner()

    await user.type(screen.getByLabelText('Código'), 'https://example.com/menu{Enter}')

    expect(screen.getByText('Ese código no es una etiqueta de Trazo')).toBeInTheDocument()
    expect(api.calls).toHaveLength(0)
  })
})

describe('ScannerPage with the camera', () => {
  it('explains when the browser has no camera access (http instead of https)', async () => {
    const user = userEvent.setup()
    renderScanner()

    await user.click(screen.getByRole('button', { name: 'Usar cámara' }))

    expect(screen.getByText(/Hace falta una dirección https/)).toBeInTheDocument()
  })

  it('explains when the person denies the permission', async () => {
    Object.defineProperty(navigator, 'mediaDevices', {
      configurable: true,
      value: { getUserMedia: vi.fn().mockRejectedValue(new DOMException('no', 'NotAllowedError')) },
    })
    const user = userEvent.setup()
    renderScanner()

    await user.click(screen.getByRole('button', { name: 'Usar cámara' }))

    expect(await screen.findByText(/No hay permiso para usar la cámara/)).toBeInTheDocument()
  })

  it('reads a code from the video, goes to the product and turns the camera off', async () => {
    const stop = vi.fn()
    Object.defineProperty(navigator, 'mediaDevices', {
      configurable: true,
      value: { getUserMedia: vi.fn().mockResolvedValue({ getTracks: () => [{ stop }] }) },
    })
    // jsdom does not play video: play() resolves and there is "a frame".
    vi.spyOn(HTMLMediaElement.prototype, 'play').mockResolvedValue(undefined)
    vi.spyOn(HTMLMediaElement.prototype, 'readyState', 'get').mockReturnValue(4)
    mockApi({ 'GET /products/code/TOR-M6-20': () => ({ body: screw }) })
    const user = userEvent.setup()
    renderScanner()

    await user.click(screen.getByRole('button', { name: 'Usar cámara' }))
    nextRead = 'TOR-M6-20'

    expect(await screen.findByTestId('location')).toHaveTextContent(`/movements?product=${screw.id}`)
    // Leaving the page stops the camera (its light goes off).
    await waitFor(() => expect(stop).toHaveBeenCalled())
  })
})
