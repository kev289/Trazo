import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { TopBar } from '@/components/layout/TopBar'
import { setLanguage } from '@/i18n'
import { renderWithProviders } from '@tests/utils'

afterEach(() => {
  delete document.documentElement.dataset.theme
  localStorage.removeItem('trazo.theme')
  setLanguage('es')
})

describe('TopBar', () => {
  it('switches to dark mode and remembers it', async () => {
    renderWithProviders(<TopBar live="live" />)

    await userEvent.click(screen.getByRole('button', { name: 'Cambiar a modo oscuro' }))
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(localStorage.getItem('trazo.theme')).toBe('dark')
    expect(screen.getByRole('button', { name: 'Cambiar a modo claro' })).toBeInTheDocument()
  })

  it('switches the language', async () => {
    renderWithProviders(<TopBar live="live" />)

    await userEvent.click(screen.getByRole('button', { name: 'Cambiar a English' }))
    expect(await screen.findByRole('button', { name: 'Switch to Español' })).toHaveTextContent('EN')
  })
})
