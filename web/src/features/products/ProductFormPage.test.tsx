import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { ProductFormPage } from './ProductFormPage'
import { fasteners, mockApi, renderWithProviders, screw } from '../../test/utils'

describe('ProductFormPage with categories', () => {
  it('asks for the attributes of the chosen category and sends them typed', async () => {
    const { calls } = mockApi({
      'GET /categories': () => ({ body: { categories: [fasteners] } }),
      'POST /products': ({ body }) => ({ status: 201, body: { ...screw, ...body } }),
    })
    renderWithProviders(<ProductFormPage />, { route: '/products/new', path: '/products/new' })

    await userEvent.type(screen.getByLabelText('SKU'), 'TOR-M8')
    await userEvent.type(screen.getByLabelText('Nombre'), 'Tornillo M8')
    await screen.findByRole('option', { name: 'Tornillería' })
    await userEvent.selectOptions(screen.getByLabelText('Categoría'), fasteners.id)

    // The template's fields appear, with the unit in the label
    await userEvent.type(screen.getByLabelText('Diámetro (mm)'), '8')
    await userEvent.selectOptions(screen.getByLabelText('Cabeza'), 'allen')
    await userEvent.click(screen.getByRole('button', { name: 'Crear producto' }))

    expect(await screen.findByText('product page')).toBeInTheDocument()
    const post = calls.find((c) => c.method === 'POST')
    expect(post?.body.category_id).toBe(fasteners.id)
    expect(post?.body.attributes).toEqual({ diameter_mm: 8, head: 'allen' })
  })

  it('does not send the form while a required attribute is missing', async () => {
    const { calls } = mockApi({ 'GET /categories': () => ({ body: { categories: [fasteners] } }) })
    renderWithProviders(<ProductFormPage />, { route: '/products/new', path: '/products/new' })

    await userEvent.type(screen.getByLabelText('SKU'), 'TOR-M8')
    await userEvent.type(screen.getByLabelText('Nombre'), 'Tornillo M8')
    await screen.findByRole('option', { name: 'Tornillería' })
    await userEvent.selectOptions(screen.getByLabelText('Categoría'), fasteners.id)
    await userEvent.click(screen.getByRole('button', { name: 'Crear producto' }))

    expect(await screen.findByText('Este campo es obligatorio')).toBeInTheDocument()
    expect(calls.some((c) => c.method === 'POST')).toBe(false)
  })

  it('shows an attribute error from the API under its field', async () => {
    mockApi({
      'GET /categories': () => ({ body: { categories: [fasteners] } }),
      'POST /products': () => ({
        status: 400,
        body: { code: 'invalid_input', details: { 'attributes.diameter_mm': 'must_be_number' } },
      }),
    })
    renderWithProviders(<ProductFormPage />, { route: '/products/new', path: '/products/new' })

    await userEvent.type(screen.getByLabelText('SKU'), 'TOR-M8')
    await userEvent.type(screen.getByLabelText('Nombre'), 'Tornillo M8')
    await screen.findByRole('option', { name: 'Tornillería' })
    await userEvent.selectOptions(screen.getByLabelText('Categoría'), fasteners.id)
    await userEvent.type(screen.getByLabelText('Diámetro (mm)'), '8')
    await userEvent.click(screen.getByRole('button', { name: 'Crear producto' }))

    expect(await screen.findByText('Tiene que ser un número')).toBeInTheDocument()
  })
})
