import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { SiteMinStockForm } from './SiteMinStockForm'
import { stockStatus } from './api'
import { mockApi, renderWithProviders, screwDetail, SITE_A, SITE_B, sites } from '../../test/utils'

describe('SiteMinStockForm', () => {
  it('sets a minimum for a site', async () => {
    const { calls } = mockApi({
      'GET /sites': () => ({ body: { sites } }),
      [`PUT /products/${screwDetail.id}/sites/${SITE_B}/min-stock`]: () => ({ body: screwDetail }),
    })
    renderWithProviders(<SiteMinStockForm product={screwDetail} />)

    await screen.findByRole('option', { name: 'Planta norte' })
    await userEvent.selectOptions(screen.getByLabelText('Sede'), SITE_B)
    await userEvent.type(screen.getByLabelText('Mínimo en esta sede'), '8')
    await userEvent.click(screen.getByRole('button', { name: 'Guardar mínimo' }))

    expect(await screen.findByText('Mínimo guardado.')).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ min_stock: 8 })
  })

  it('goes back to the product minimum', async () => {
    const withOwn = {
      ...screwDetail,
      stock_levels: [{ ...screwDetail.stock_levels[0], site_min_stock: 3, min_stock: 3 }],
    }
    const { calls } = mockApi({
      'GET /sites': () => ({ body: { sites } }),
      [`PUT /products/${screwDetail.id}/sites/${SITE_A}/min-stock`]: () => ({ body: screwDetail }),
    })
    renderWithProviders(<SiteMinStockForm product={withOwn} />)

    await screen.findByRole('option', { name: 'Bodega central' })
    await userEvent.selectOptions(screen.getByLabelText('Sede'), SITE_A)
    // Picking the site shows the minimum it has now.
    expect(screen.getByLabelText('Mínimo en esta sede')).toHaveValue(3)
    await userEvent.click(screen.getByRole('button', { name: 'Usar el del producto' }))

    expect(await screen.findByText('Mínimo guardado.')).toBeInTheDocument()
    expect(calls.find((c) => c.method === 'PUT')?.body).toEqual({ min_stock: null })
  })

  it('checks the fields before sending', async () => {
    const { calls } = mockApi({ 'GET /sites': () => ({ body: { sites } }) })
    renderWithProviders(<SiteMinStockForm product={screwDetail} />)

    await screen.findByRole('option', { name: 'Planta norte' })
    await userEvent.click(screen.getByRole('button', { name: 'Guardar mínimo' }))
    expect(screen.getAllByText('Elige una sede')[1]).toBeInTheDocument()
    expect(screen.getByText('Escribe un número')).toBeInTheDocument()
    expect(calls.some((c) => c.method === 'PUT')).toBe(false)
  })
})

describe('stockStatus', () => {
  it('uses the same rule as the alerts: at the minimum or below is low', () => {
    expect(stockStatus(5, 5)).toBe('low')
    expect(stockStatus(4, 5)).toBe('low')
    expect(stockStatus(6, 5)).toBe('ok')
    expect(stockStatus(3, 0)).toBe('ok') // 0 = no minimum
    expect(stockStatus(0, 5)).toBe('out')
  })
})
