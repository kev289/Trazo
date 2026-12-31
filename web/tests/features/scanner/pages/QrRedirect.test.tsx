import { render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { beforeEach, describe, expect, it } from 'vitest'
import { QrRedirect } from '@/features/scanner/pages/QrRedirect'

const ID = '33333333-3333-4333-8333-333333333333'

function Location() {
  const location = useLocation()
  return <p data-testid="location">{location.pathname + location.search}</p>
}

function open(path: string) {
  render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="/q/:id" element={<QrRedirect />} />
        <Route path="*" element={<Location />} />
      </Routes>
    </MemoryRouter>,
  )
}

describe('QrRedirect (the link of a printed label)', () => {
  beforeEach(() => localStorage.clear())

  it('goes to the movements form by default', () => {
    open(`/q/${ID}`)
    expect(screen.getByTestId('location')).toHaveTextContent(`/movements?product=${ID}`)
  })

  it('follows the choice made on the scanner screen', () => {
    localStorage.setItem('trazo.scan.target', 'product')
    open(`/q/${ID}`)
    expect(screen.getByTestId('location')).toHaveTextContent(`/products/${ID}`)
  })
})
