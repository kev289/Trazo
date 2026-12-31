import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { SiteSelector } from '@/features/sites/components/SiteSelector'
import { mockApi, profile, renderWithProviders, SITE_A, SITE_B, sites } from '@tests/utils'

function apiFor(role: 'admin' | 'operator') {
  mockApi({
    'GET /me': () => ({ body: profile(role) }),
    'GET /sites': () => ({ body: { sites } }),
  })
}

describe('SiteSelector', () => {
  it('lets an admin pick a site, and remembers it', async () => {
    apiFor('admin')
    renderWithProviders(<SiteSelector />)

    const button = await screen.findByRole('button', { name: /Todas las sedes/ })
    await userEvent.click(button)
    const menu = screen.getByRole('menu')
    expect(within(menu).getByRole('menuitemradio', { name: 'Todas las sedes' })).toHaveAttribute('aria-checked', 'true')

    await userEvent.click(within(menu).getByRole('menuitemradio', { name: 'Planta norte' }))
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Planta norte/ })).toHaveFocus()
    expect(localStorage.getItem('trazo.site')).toBe(SITE_B)
  })

  it('starts on the site saved earlier', async () => {
    localStorage.setItem('trazo.site', SITE_A)
    apiFor('admin')
    renderWithProviders(<SiteSelector />)
    expect(await screen.findByRole('button', { name: /Bodega central/ })).toBeInTheDocument()
  })

  it('closes with Escape without changing the site', async () => {
    apiFor('admin')
    renderWithProviders(<SiteSelector />)
    await userEvent.click(await screen.findByRole('button', { name: /Todas las sedes/ }))
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
    expect(localStorage.getItem('trazo.site')).toBeNull()
  })

  it('offers no "all sites" in the kiosk', async () => {
    localStorage.setItem('trazo.site', SITE_A)
    apiFor('admin')
    renderWithProviders(<SiteSelector allowAll={false} />)
    await userEvent.click(await screen.findByRole('button', { name: /Bodega central/ }))
    expect(screen.getAllByRole('menuitemradio')).toHaveLength(2)
  })

  it('shows an operator their own site, with nothing to change', async () => {
    localStorage.setItem('trazo.site', SITE_B) // ignored for an operator
    apiFor('operator')
    renderWithProviders(<SiteSelector />)
    expect(await screen.findByText('Bodega central')).toBeInTheDocument()
    expect(screen.queryByRole('button')).not.toBeInTheDocument()
  })

  it('works with the keyboard: opens on the chosen site and moves with the arrows', async () => {
    localStorage.setItem('trazo.site', SITE_B)
    apiFor('admin')
    renderWithProviders(<SiteSelector />)
    const button = await screen.findByRole('button', { name: /Planta norte/ })
    const item = (name: string) => screen.getByRole('menuitemradio', { name })

    button.focus()
    await userEvent.keyboard('{Enter}')
    expect(item('Planta norte')).toHaveFocus()
    await userEvent.keyboard('{ArrowDown}')
    expect(item('Todas las sedes')).toHaveFocus()
    await userEvent.keyboard('{ArrowDown}')
    expect(item('Bodega central')).toHaveFocus()
    await userEvent.keyboard('{End}')
    expect(item('Todas las sedes')).toHaveFocus()
    await userEvent.keyboard('{Home}{Enter}')

    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
    expect(localStorage.getItem('trazo.site')).toBe(SITE_A)
    expect(screen.getByRole('button', { name: /Bodega central/ })).toHaveFocus()
  })

  it('closes when the focus moves on with Tab', async () => {
    apiFor('admin')
    renderWithProviders(
      <>
        <SiteSelector />
        <button type="button">siguiente</button>
      </>,
    )
    await userEvent.click(await screen.findByRole('button', { name: /Todas las sedes/ }))
    await userEvent.tab()
    expect(screen.queryByRole('menu')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'siguiente' })).toHaveFocus()
  })
})

