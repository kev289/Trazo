import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { Route, Routes } from 'react-router'
import { CategoryFormPage } from '@/features/categories/pages/CategoryFormPage'
import { chooseOption, fasteners, mockApi, renderWithProviders } from '@tests/utils'

// The form lives at two routes; both are drawn here, plus the list it goes
// back to after saving.
function Screen() {
  return (
    <Routes>
      <Route path="/settings/categories/new" element={<CategoryFormPage />} />
      <Route path="/settings/categories/:id" element={<CategoryFormPage />} />
      <Route path="/settings/categories" element={<p>categories list</p>} />
    </Routes>
  )
}

describe('CategoryFormPage', () => {
  it('creates a category with a template; the key follows the label', async () => {
    const { calls } = mockApi({
      'POST /categories': ({ body }) => ({ status: 201, body: { ...fasteners, ...body, id: 'new' } }),
    })
    renderWithProviders(<Screen />, { route: '/settings/categories/new' })

    await userEvent.type(screen.getByLabelText('Nombre'), 'Tornillería')
    await userEvent.click(screen.getByRole('button', { name: 'Agregar atributo' }))
    const first = screen.getByRole('group', { name: 'Atributo 1' })
    await userEvent.type(within(first).getByLabelText('Etiqueta'), 'Diámetro de rosca')
    expect(within(first).getByLabelText('Clave')).toHaveValue('diametro_de_rosca')
    await userEvent.type(within(first).getByLabelText('Unidad'), 'mm')
    await userEvent.click(within(first).getByLabelText('Obligatorio'))

    await userEvent.click(screen.getByRole('button', { name: 'Agregar atributo' }))
    const second = screen.getByRole('group', { name: 'Atributo 2' })
    await userEvent.type(within(second).getByLabelText('Etiqueta'), 'Cabeza')
    await chooseOption(within(second).getByLabelText('Tipo'), 'Lista de opciones')
    await userEvent.type(within(second).getByLabelText('Opciones'), 'hex{Enter}allen')

    await userEvent.click(screen.getByRole('button', { name: 'Crear categoría' }))
    expect(await screen.findByText('categories list')).toBeInTheDocument()

    const post = calls.find((c) => c.method === 'POST')
    expect(post?.body).toEqual({
      name: 'Tornillería',
      attribute_schema: [
        { key: 'diametro_de_rosca', label: 'Diámetro de rosca', type: 'number', unit: 'mm', required: true },
        { key: 'cabeza', label: 'Cabeza', type: 'option', options: ['hex', 'allen'], required: false },
      ],
    })
  })

  it('shows each API problem on its own row', async () => {
    mockApi({
      'POST /categories': () => ({
        status: 400,
        body: { code: 'invalid_input', details: { 'attribute_schema.0.options': 'options_required' } },
      }),
    })
    renderWithProviders(<Screen />, { route: '/settings/categories/new' })

    await userEvent.type(screen.getByLabelText('Nombre'), 'Aseo')
    await userEvent.click(screen.getByRole('button', { name: 'Agregar atributo' }))
    const row = screen.getByRole('group', { name: 'Atributo 1' })
    await userEvent.type(within(row).getByLabelText('Etiqueta'), 'Aroma')
    await chooseOption(within(row).getByLabelText('Tipo'), 'Lista de opciones')
    await userEvent.click(screen.getByRole('button', { name: 'Crear categoría' }))

    expect(await within(row).findByText('Escribe al menos una opción')).toBeInTheDocument()
  })

  it('keeps the key of a saved field and explains why a change was refused', async () => {
    mockApi({
      [`GET /categories/${fasteners.id}`]: () => ({ body: fasteners }),
      [`PUT /categories/${fasteners.id}`]: () => ({
        status: 409,
        body: { code: 'schema_breaks_products', details: { products: '2', 'attributes.head': 'invalid_option' } },
      }),
    })
    renderWithProviders(<Screen />, { route: `/settings/categories/${fasteners.id}` })

    const row = await screen.findByRole('group', { name: 'Atributo 2' })
    const key = within(row).getByLabelText('Clave')
    expect(key).toHaveAttribute('readonly')
    await userEvent.type(key, 'x')
    expect(key).toHaveValue('head')

    // Remove "hex" from the options and save
    const options = within(row).getByLabelText('Opciones')
    await userEvent.clear(options)
    await userEvent.type(options, 'allen')
    await userEvent.click(screen.getByRole('button', { name: 'Guardar cambios' }))

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'No se guardó: 2 productos no cumplen la nueva plantilla (Cabeza: No es una de las opciones permitidas)',
    )
  })

  it('offers to delete only a category without products, asking twice', async () => {
    const empty = { ...fasteners, product_count: 0 }
    const { calls } = mockApi({
      [`GET /categories/${empty.id}`]: () => ({ body: empty }),
      [`DELETE /categories/${empty.id}`]: () => ({ status: 204 }),
    })
    renderWithProviders(<Screen />, { route: `/settings/categories/${empty.id}` })

    await userEvent.click(await screen.findByRole('button', { name: 'Eliminar…' }))
    expect(calls.some((c) => c.method === 'DELETE')).toBe(false)
    await userEvent.click(screen.getByRole('button', { name: 'Sí, eliminar la categoría' }))
    expect(await screen.findByText('categories list')).toBeInTheDocument()
    expect(calls.some((c) => c.method === 'DELETE')).toBe(true)
  })
})
